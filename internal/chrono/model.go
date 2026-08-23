// Package chrono 负责年代模型的冻结、发布与差异比较。
//
// 发布语义：
//  1. 从「已接受」界限构建模型草稿，冻结当时的界限顺序与标记版本
//     （MarkerEpoch 指纹）；
//  2. 模型必须通过同行复核才能发布；
//  3. 发布后新增标记只产生修订候选（revision），不改变已发布快照；
//  4. 差异接口对比两个模型版本的界限集合与标记指纹，输出新增、
//     移除、顺序变化三类变更。
package chrono

import (
	"context"
	"fmt"

	"task168-icechron/internal/model"
)

// ModelReader 提供模型构建所需的读取能力。
type ModelReader interface {
	ListAccepted(ctx context.Context, coreID string) ([]*model.Boundary, error)
	MarkerEpoch(ctx context.Context, coreID string) (string, error)
	LatestByCore(ctx context.Context, coreID string) (*model.ChronModel, error)
}

// ModelWriter 提供模型的持久化能力。
type ModelWriter interface {
	Create(ctx context.Context, m *model.ChronModel) error
	Update(ctx context.Context, m *model.ChronModel) error
	Get(ctx context.Context, id string) (*model.ChronModel, error)
	ListByCore(ctx context.Context, coreID string) ([]*model.ChronModel, error)
	NextVersion(ctx context.Context, coreID string) (int, error)
}

// Service 是年代模型领域的编排服务。
type Service struct {
	reader ModelReader
	writer ModelWriter
}

// NewService 构造模型服务。
func NewService(r ModelReader, w ModelWriter) *Service {
	return &Service{reader: r, writer: w}
}

// CreateDraft 基于当前已接受界限创建模型草稿。
// 冻结标记指纹与界限顺序；版本号为该冰芯下一版本。
func (s *Service) CreateDraft(ctx context.Context, coreID, name string) (*model.ChronModel, error) {
	bs, err := s.reader.ListAccepted(ctx, coreID)
	if err != nil {
		return nil, err
	}
	if len(bs) == 0 {
		return nil, fmt.Errorf("%w: no accepted boundaries to freeze", model.ErrNotReady)
	}
	epoch, err := s.reader.MarkerEpoch(ctx, coreID)
	if err != nil {
		return nil, err
	}
	version, err := s.writer.NextVersion(ctx, coreID)
	if err != nil {
		return nil, err
	}
	m := &model.ChronModel{
		ID:          fmt.Sprintf("mdl-%s-v%d", coreID, version),
		CoreID:      coreID,
		Name:        name,
		Version:     version,
		Status:      model.ModelStatusDraft,
		MarkerEpoch: epoch,
		CreatedAt:   model.TimeNow(),
		UpdatedAt:   model.TimeNow(),
	}
	for _, b := range bs {
		m.BoundaryIDs = append(m.BoundaryIDs, b.ID)
	}
	if err := s.writer.Create(ctx, m); err != nil {
		return nil, err
	}
	return m, nil
}

// SubmitReview 把草稿提交同行复核。
func (s *Service) SubmitReview(ctx context.Context, modelID string) error {
	m, err := s.writer.Get(ctx, modelID)
	if err != nil {
		return err
	}
	if err := m.Transition(model.ModelStatusPeerReview); err != nil {
		return err
	}
	return s.writer.Update(ctx, m)
}

// Publish 发布模型：要求状态为 peer_review，发布后不可再变更界限。
func (s *Service) Publish(ctx context.Context, modelID, by string) error {
	m, err := s.writer.Get(ctx, modelID)
	if err != nil {
		return err
	}
	if m.Status != model.ModelStatusPeerReview {
		return fmt.Errorf("%w: model %s is %s, expected peer_review",
			model.ErrNotReady, modelID, m.Status)
	}
	if err := m.Transition(model.ModelStatusPublished); err != nil {
		return err
	}
	m.PublishedBy = by
	m.UpdatedAt = model.TimeNow()
	return s.writer.Update(ctx, m)
}

// NewRevision 基于最新发布模型生成修订候选：复制边界列表与名称，
// 版本号自增，状态置为 revision。
func (s *Service) NewRevision(ctx context.Context, coreID string) (*model.ChronModel, error) {
	latest, err := s.reader.LatestByCore(ctx, coreID)
	if err != nil {
		return nil, err
	}
	// 只有已发布模型才能作为修订基线；revision 状态的模型不可再次派生修订，
	// 否则会在未发布新基线前无限链式生成修订候选。
	if latest.Status != model.ModelStatusPublished {
		return nil, fmt.Errorf("%w: latest model %s is %s, expected published",
			model.ErrNotReady, latest.ID, latest.Status)
	}
	epoch, err := s.reader.MarkerEpoch(ctx, coreID)
	if err != nil {
		return nil, err
	}
	version, err := s.writer.NextVersion(ctx, coreID)
	if err != nil {
		return nil, err
	}
	m := &model.ChronModel{
		ID:          fmt.Sprintf("mdl-%s-v%d", coreID, version),
		CoreID:      coreID,
		Name:        latest.Name + " (revision)",
		Version:     version,
		Status:      model.ModelStatusRevision,
		MarkerEpoch: epoch,
		BoundaryIDs: append([]string(nil), latest.BoundaryIDs...),
		CreatedAt:   model.TimeNow(),
		UpdatedAt:   model.TimeNow(),
	}
	if err := s.writer.Create(ctx, m); err != nil {
		return nil, err
	}
	return m, nil
}

// Diff 比较两个模型的界限顺序与标记指纹差异。
type Diff struct {
	LeftID       string   `json:"left_id"`
	RightID      string   `json:"right_id"`
	EpochChanged bool     `json:"epoch_changed"`
	Added        []string `json:"added"`
	Removed      []string `json:"removed"`
	Reordered    bool     `json:"reordered"`
}

// Compare 比较两个模型快照。added/removed 以 ID 集合差集计算，
// reordered 表示两者共享的界限在顺序上不一致。
func Compare(a, b *model.ChronModel) *Diff {
	d := &Diff{
		LeftID:       a.ID,
		RightID:      b.ID,
		EpochChanged: a.MarkerEpoch != b.MarkerEpoch,
	}
	aset := map[string]bool{}
	for _, id := range a.BoundaryIDs {
		aset[id] = true
	}
	bset := map[string]bool{}
	for _, id := range b.BoundaryIDs {
		bset[id] = true
	}
	for _, id := range b.BoundaryIDs {
		if !aset[id] {
			d.Added = append(d.Added, id)
		}
	}
	for _, id := range a.BoundaryIDs {
		if !bset[id] {
			d.Removed = append(d.Removed, id)
		}
	}
	// 顺序比较：取出共有界限，按两者各自索引序列比对。
	common := []string{}
	for _, id := range b.BoundaryIDs {
		if aset[id] {
			common = append(common, id)
		}
	}
	ai := indexMap(a.BoundaryIDs)
	bi := indexMap(b.BoundaryIDs)
	for i := 1; i < len(common); i++ {
		if ai[common[i-1]] > ai[common[i]] {
			d.Reordered = true
			break
		}
		if bi[common[i-1]] > bi[common[i]] {
			d.Reordered = true
			break
		}
	}
	return d
}

// indexMap 构造 id -> 索引 映射。
func indexMap(ids []string) map[string]int {
	m := map[string]int{}
	for i, id := range ids {
		m[id] = i
	}
	return m
}
