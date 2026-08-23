// Package model 定义冰芯年代层界限协商服务的核心实体与领域错误。
//
// 领域建模围绕四类实体展开：
//   - IceCore     冰芯，持有深度标尺与生命周期状态；
//   - Marker      实验室标记（火山灰、同位素、季节层、气泡等），携带误差区间；
//   - Boundary    候选年代界限，由互相重叠的标记聚合而来；
//   - ChronModel  年代模型，冻结某一时刻的界限排序与协商解释。
//
// 所有实体均以 string 类型作为主键（内部生成随机 ID），避免自增序列在
// 并发领取与分布式场景下的歧义；状态迁移采用显式白名单，非法迁移直接
// 返回领域错误。
package model

import (
	"errors"
	"time"
)

// 通用领域错误。HTTP 层按错误类别映射为 4xx / 5xx 响应。
var (
	// ErrNotFound 表示目标实体不存在。
	ErrNotFound = errors.New("entity not found")
	// ErrInvalidState 表示状态迁移不合法。
	ErrInvalidState = errors.New("invalid state transition")
	// ErrInvalidArgument 表示请求参数违反领域约束。
	ErrInvalidArgument = errors.New("invalid argument")
	// ErrConflict 表示并发冲突，例如协商意见并列且未复核。
	ErrConflict = errors.New("conflicting opinions unresolved")
	// ErrDuplicate 表示内容哈希相同的标记已存在（幂等去重）。
	ErrDuplicate = errors.New("duplicate marker content")
	// ErrCrossCore 表示意见或标记跨越了不同冰芯。
	ErrCrossCore = errors.New("cross-core reference not allowed")
	// ErrDiscontinuous 表示界限排序不连续，存在倒置或跳跃。
	ErrDiscontinuous = errors.New("discontinuous boundary ordering")
	// ErrNotReady 表示前置条件未满足（例如模型发布前必须通过复核）。
	ErrNotReady = errors.New("required precondition not satisfied")
)

// Status 是所有实体共享的状态字符串别名，便于统一校验与序列化。
type Status = string

// 冰芯状态机。
const (
	CoreStatusModeling    Status = "modeling"    // 建模中：可提交标记、可聚合
	CoreStatusNegotiating Status = "negotiating" // 可协商：界限已聚合，等待协商意见
	CoreStatusPublished   Status = "published"   // 已发布：年代模型已冻结
	CoreStatusArchived    Status = "archived"    // 封存：只读，拒绝一切写入
)

// 标记状态机。
const (
	MarkerStatusPending    Status = "pending"    // 待核验
	MarkerStatusSupporting Status = "supporting" // 支持：证据支持候选界限
	MarkerStatusConflicting Status = "conflicting" // 冲突：证据与排序矛盾
	MarkerStatusExcluded   Status = "excluded"   // 已排除：被复核排除
)

// 候选界限状态机。
const (
	BoundaryStatusAggregating Status = "aggregating" // 聚合中：标记持续并入
	BoundaryStatusNegotiating Status = "negotiating" // 待协商
	BoundaryStatusAccepted    Status = "accepted"    // 已接受
	BoundaryStatusRejected    Status = "rejected"    // 已拒绝
	BoundaryStatusSuperseded  Status = "superseded"  // 被替代
)

// 年代模型状态机。
const (
	ModelStatusDraft      Status = "draft"       // 草案
	ModelStatusPeerReview Status = "peer_review" // 同行复核
	ModelStatusPublished  Status = "published"   // 已发布
	ModelStatusRevision   Status = "revision"    // 修订候选
)

// 标记类型：证据种类，聚合时按类型合并。
const (
	MarkerTypeTephra      = "tephra"       // 火山灰层
	MarkerTypeIsotope     = "isotope"      // 同位素突变
	MarkerTypeLayerCount  = "layer_count"  // 季节层计数
	MarkerTypeGasBubble   = "gas_bubble"   // 气泡成分突变
	MarkerTypeMagnetic    = "magnetic"     // 地磁极性事件
)

// MarkerTypeValid 校验标记类型是否受支持。
func MarkerTypeValid(t string) bool {
	switch t {
	case MarkerTypeTephra, MarkerTypeIsotope, MarkerTypeLayerCount,
		MarkerTypeGasBubble, MarkerTypeMagnetic:
		return true
	}
	return false
}

// Interval 表示深度区间 [Min, Max]，语义上 Min <= Max。
// 空区间（Min == Max == 0 且 Zero 为 true）用于表示未设置。
type Interval struct {
	Min  float64 `json:"min"`
	Max  float64 `json:"max"`
	Zero bool    `json:"zero,omitempty"`
}

// NewInterval 构造深度区间，并校验负深度与倒置。
// 返回 ErrInvalidArgument 表示参数非法。
func NewInterval(min, max float64) (Interval, error) {
	if min < 0 || max < 0 {
		return Interval{}, ErrInvalidArgument
	}
	if min > max {
		return Interval{}, ErrInvalidArgument
	}
	return Interval{Min: min, Max: max}, nil
}

// Contains 判断深度 d 是否落在区间内（含端点）。
func (iv Interval) Contains(d float64) bool {
	return d >= iv.Min && d <= iv.Max
}

// Overlaps 判断两个区间是否存在非空交集。
func (iv Interval) Overlaps(o Interval) bool {
	return iv.Min <= o.Max && o.Min <= iv.Max
}

// GapTo 计算当前区间到目标区间的距离；若相邻或重叠返回 0。
func (iv Interval) GapTo(o Interval) float64 {
	if iv.Overlaps(o) {
		return 0
	}
	if iv.Max < o.Min {
		return o.Min - iv.Max
	}
	return iv.Min - o.Max
}

// Length 返回区间长度。
func (iv Interval) Length() float64 { return iv.Max - iv.Min }

// Merge 合并两个区间为覆盖两者的最小区间。
func (iv Interval) Merge(o Interval) Interval {
	minV, maxV := iv.Min, iv.Max
	if o.Min < minV {
		minV = o.Min
	}
	if o.Max > maxV {
		maxV = o.Max
	}
	return Interval{Min: minV, Max: maxV}
}

// Confidence 表示协商置信等级，按数值从低到高。
type Confidence int

const (
	// ConfidenceLow 低置信：证据不足。
	ConfidenceLow Confidence = iota + 1
	// ConfidenceMedium 中置信。
	ConfidenceMedium
	// ConfidenceHigh 高置信：多来源证据一致。
	ConfidenceHigh
	// ConfidenceCertain 确定：无可争议。
	ConfidenceCertain
)

// Valid 判断置信等级是否在合法范围内。
func (c Confidence) Valid() bool { return c >= ConfidenceLow && c <= ConfidenceCertain }

// Label 返回置信等级的可读名称。
func (c Confidence) Label() string {
	switch c {
	case ConfidenceLow:
		return "low"
	case ConfidenceMedium:
		return "medium"
	case ConfidenceHigh:
		return "high"
	case ConfidenceCertain:
		return "certain"
	}
	return "unknown"
}

// TimeNow 可注入的时钟，便于测试与确定性验证。
var TimeNow = time.Now
