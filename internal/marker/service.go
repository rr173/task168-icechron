// Package marker 负责实验室标记的验证与幂等键计算。
//
// 标记是年代界限协商的证据单元。本包保证：
//  1. 实验记录在写入前经过领域校验（深度范围、区间形态、类型枚举）；
//  2. 相同来源 + 类型 + 内容哈希的标记幂等去重；
//  3. 内容哈希覆盖实验全部可观测细节，任何字段变化都会产生新哈希。
package marker

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"task168-icechron/internal/model"
)

// Service 是标记验证与幂等计算的领域服务。
type Service struct{}

// NewService 构造标记服务。
func NewService() *Service { return &Service{} }

// Validate 校验标记的核心业务约束：
//   - 类型必须受支持；
//   - 深度必须非负；
//   - 误差区间必须非负且 Min <= Max；
//   - 中心深度应落在误差区间内（允许浮点误差）；
//   - 来源非空。
//
// 任一失败返回 ErrInvalidArgument。
func (s *Service) Validate(m *model.Marker) error {
	if strings.TrimSpace(m.Source) == "" {
		return fmt.Errorf("%w: marker source is empty", model.ErrInvalidArgument)
	}
	if !model.MarkerTypeValid(m.Type) {
		return fmt.Errorf("%w: unsupported marker type %q", model.ErrInvalidArgument, m.Type)
	}
	if m.Depth < 0 {
		return fmt.Errorf("%w: negative depth %.2f", model.ErrInvalidArgument, m.Depth)
	}
	if m.Interval.Min < 0 || m.Interval.Max < 0 {
		return fmt.Errorf("%w: negative interval", model.ErrInvalidArgument)
	}
	if m.Interval.Min > m.Interval.Max {
		return fmt.Errorf("%w: inverted interval [%.2f, %.2f]",
			model.ErrInvalidArgument, m.Interval.Min, m.Interval.Max)
	}
	if m.Depth < m.Interval.Min-1e-6 || m.Depth > m.Interval.Max+1e-6 {
		return fmt.Errorf("%w: center depth %.2f outside interval [%.2f, %.2f]",
			model.ErrInvalidArgument, m.Depth, m.Interval.Min, m.Interval.Max)
	}
	return nil
}

// ContentHash 计算标记的内容哈希。
//
// 参与哈希的字段：来源、类型、中心深度、误差区间、备注与冰芯 ID，
// 以稳定顺序拼接，避免字段序歧义。相同实验记录必然得到相同哈希。
//
// 注意：来源与类型必须参与哈希，否则不同实验室或不同证据类型的
// 相同深度记录会产出同一哈希，被误当作同一标记幂等去重。
func ContentHash(source, typ string, depth float64, iv model.Interval, note, coreID string) string {
	h := sha256.New()
	parts := []string{
		"src=" + source,
		"type=" + typ,
		fmt.Sprintf("depth=%.6f", depth),
		fmt.Sprintf("lo=%.6f", iv.Min),
		fmt.Sprintf("hi=%.6f", iv.Max),
		"note=" + note,
		"core=" + coreID,
	}
	h.Write([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(h.Sum(nil))
}

// Normalize 把请求参数归一化为可落库的标记实体：
// 计算内容哈希、设置初始状态 pending 与时间戳。
func (s *Service) Normalize(m *model.Marker) error {
	m.ContentHash = ContentHash(m.Source, m.Type, m.Depth, m.Interval, m.Note, m.CoreID)
	m.Status = model.MarkerStatusPending
	return nil
}

// Classify 根据聚合结果对标记打标：
//   - 位于至少一个候选界限内的标记 -> supporting；
//   - 与单调排序冲突（倒置）的标记 -> conflicting；
//   - 其它 -> pending。
//
// 供聚合/排序模块在重算后批量调用。
func (s *Service) Classify(m *model.Marker, insideBoundary bool, conflicts bool) model.Status {
	switch {
	case conflicts:
		return model.MarkerStatusConflicting
	case insideBoundary:
		return model.MarkerStatusSupporting
	default:
		return model.MarkerStatusPending
	}
}
