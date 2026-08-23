package model

import "time"

// Boundary 表示一条候选年代界限。
//
// 由聚合模块把互相重叠的标记组织为候选界限；BoundaryInterval 是全部
// 成员标记误差区间的并集。协商意见收敛后，界限被接受/拒绝/替代。
type Boundary struct {
	ID               string    `json:"id"`
	CoreID           string    `json:"core_id"`
	Name             string    `json:"name"`
	Interval         Interval  `json:"interval"`
	SupportingMarkers []string `json:"supporting_markers"`
	Confidence       Confidence `json:"confidence"`
	Status           Status    `json:"status"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// CanReceiveOpinion 判断界限当前是否可继续接收协商意见。
// 已接受（accepted）的界限被冻结，不再接收新意见；只有聚合中与协商中
// 两个开放状态允许新增意见。拒绝/被替代同样不可再接收意见。
func (b *Boundary) CanReceiveOpinion() bool {
	return b.Status == BoundaryStatusAggregating || b.Status == BoundaryStatusNegotiating
}

// Transitions 是候选界限的合法状态迁移表。
func (b *Boundary) Transitions() map[Status][]Status {
	return map[Status][]Status{
		BoundaryStatusAggregating: {BoundaryStatusNegotiating, BoundaryStatusRejected},
		BoundaryStatusNegotiating: {BoundaryStatusAccepted, BoundaryStatusRejected, BoundaryStatusSuperseded},
		BoundaryStatusAccepted:    {BoundaryStatusSuperseded},
		BoundaryStatusRejected:    {},
		BoundaryStatusSuperseded:  {},
	}
}

// Transition 校验并执行候选界限状态迁移。
func (b *Boundary) Transition(next Status) error {
	for _, s := range b.Transitions()[b.Status] {
		if s == next {
			b.Status = next
			b.UpdatedAt = TimeNow()
			return nil
		}
	}
	return ErrInvalidState
}

// CloseAggregation 结束聚合进入协商阶段。
func (b *Boundary) CloseAggregation() error { return b.Transition(BoundaryStatusNegotiating) }

// Opinion 表示研究者对某条候选界限的一条协商意见。
//
// 两个研究者提交冲突意见时两者并列保留，直到复核显式解决
// （Resolved 为 true 且 ResolvedBy 记录复核者）。
type Opinion struct {
	ID          string    `json:"id"`
	BoundaryID  string    `json:"boundary_id"`
	CoreID      string    `json:"core_id"`
	Researcher  string    `json:"researcher"`
	Position    string    `json:"position"` // support / oppose / abstain
	AdoptFrom   float64   `json:"adopt_from"`
	AdoptTo     float64   `json:"adopt_to"`
	Confidence  Confidence `json:"confidence"`
	Rationale   string    `json:"rationale"`
	Resolved    bool      `json:"resolved"`
	ResolvedBy  string    `json:"resolved_by,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// 意见立场常量。
const (
	PositionSupport = "support"
	PositionOppose  = "oppose"
	PositionAbstain = "abstain"
)

// PositionValid 校验意见立场是否受支持。
func PositionValid(p string) bool {
	return p == PositionSupport || p == PositionOppose || p == PositionAbstain
}

// ChronModel 表示一个年代模型（已发布或待发布的快照）。
//
// 发布时冻结当时的标记版本与界限排序解释；后续新增标记只生成
// 修订候选（Status = revision），不改变已发布模型。
type ChronModel struct {
	ID           string    `json:"id"`
	CoreID       string    `json:"core_id"`
	Name         string    `json:"name"`
	Version      int       `json:"version"`
	Status       Status    `json:"status"`
	BoundaryIDs  []string  `json:"boundary_ids"` // 发布时的界限顺序
	MarkerEpoch  string    `json:"marker_epoch"` // 标记版本指纹
	PublishedBy  string    `json:"published_by,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Transitions 是年代模型的合法状态迁移表。
func (m *ChronModel) Transitions() map[Status][]Status {
	return map[Status][]Status{
		ModelStatusDraft:      {ModelStatusPeerReview, ModelStatusRevision},
		ModelStatusPeerReview: {ModelStatusPublished, ModelStatusRevision, ModelStatusDraft},
		ModelStatusPublished:  {ModelStatusRevision},
		ModelStatusRevision:   {ModelStatusPublished, ModelStatusPeerReview},
	}
}

// Transition 校验并执行模型状态迁移。
func (m *ChronModel) Transition(next Status) error {
	for _, s := range m.Transitions()[m.Status] {
		if s == next {
			m.Status = next
			m.UpdatedAt = TimeNow()
			return nil
		}
	}
	return ErrInvalidState
}
