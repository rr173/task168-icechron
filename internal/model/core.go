package model

import "time"

// IceCore 表示一根冰芯及其深度标尺。
//
// DepthScale 记录深度轴总范围（cm 深度），Marker 的深度必须落在
// [MinDepth, MaxDepth] 内。状态机：modeling -> negotiating ->
// published -> archived；published 与 archived 拒绝新增标记。
type IceCore struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Site        string    `json:"site"`
	Latitude    float64   `json:"latitude"`
	Longitude   float64   `json:"longitude"`
	MinDepth    float64   `json:"min_depth"`
	MaxDepth    float64   `json:"max_depth"`
	Status      Status    `json:"status"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// CanAddMarker 判断当前状态是否允许新增标记。
// 仅 modeling / negotiating 允许新增；published 与 archived 拒绝，以保护
// 已发布快照的不可变性——发布后新增证据只能经 NewRevision 产生修订候选。
func (c *IceCore) CanAddMarker() bool {
	return c.Status == CoreStatusModeling || c.Status == CoreStatusNegotiating
}

// CanAggregate 判断当前状态是否允许执行聚合。
func (c *IceCore) CanAggregate() bool {
	return c.Status == CoreStatusModeling || c.Status == CoreStatusNegotiating
}

// CanNegotiate 判断当前状态是否允许提交协商意见。
func (c *IceCore) CanNegotiate() bool { return c.Status == CoreStatusNegotiating }

// CanPublish 判断当前状态是否允许发布模型。
func (c *IceCore) CanPublish() bool { return c.Status == CoreStatusNegotiating }

// DepthInRange 校验深度是否落在冰芯深度标尺内。
func (c *IceCore) DepthInRange(d float64) bool {
	return d >= c.MinDepth && d <= c.MaxDepth
}

// Transitions 是冰芯的合法状态迁移表。
func (c *IceCore) Transitions() map[Status][]Status {
	return map[Status][]Status{
		CoreStatusModeling:    {CoreStatusNegotiating, CoreStatusArchived},
		CoreStatusNegotiating: {CoreStatusPublished, CoreStatusArchived},
		CoreStatusPublished:   {CoreStatusArchived},
		CoreStatusArchived:    {},
	}
}

// Transition 校验并执行状态迁移；非法迁移返回 ErrInvalidState。
func (c *IceCore) Transition(next Status) error {
	for _, s := range c.Transitions()[c.Status] {
		if s == next {
			c.Status = next
			c.UpdatedAt = TimeNow()
			return nil
		}
	}
	return ErrInvalidState
}

// Marker 表示单个实验室提交的年代标记。
//
// Depth 为标记中心深度，Interval 为误差区间；内容哈希 ContentHash 由
// 来源 + 类型 + 深度 + 区间 + 实验细节计算，用于幂等去重。
type Marker struct {
	ID          string    `json:"id"`
	CoreID      string    `json:"core_id"`
	Source      string    `json:"source"` // 实验室/研究组
	Type        string    `json:"type"`
	Depth       float64   `json:"depth"`
	Interval    Interval  `json:"interval"`
	ContentHash string    `json:"content_hash"`
	Note        string    `json:"note"`
	Status      Status    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Key 返回幂等键：来源 + 类型 + 内容哈希。
func (m *Marker) Key() string { return m.Source + ":" + m.Type + ":" + m.ContentHash }

// InRange 校验标记深度与误差区间都在冰芯深度范围内。
func (m *Marker) InRange(c *IceCore) bool {
	if !c.DepthInRange(m.Depth) {
		return false
	}
	return c.DepthInRange(m.Interval.Min) && c.DepthInRange(m.Interval.Max)
}

// Transitions 是标记的合法状态迁移表。
func (m *Marker) Transitions() map[Status][]Status {
	return map[Status][]Status{
		MarkerStatusPending:     {MarkerStatusSupporting, MarkerStatusConflicting, MarkerStatusExcluded},
		MarkerStatusSupporting:  {MarkerStatusConflicting, MarkerStatusExcluded},
		MarkerStatusConflicting: {MarkerStatusSupporting, MarkerStatusExcluded},
		MarkerStatusExcluded:    {},
	}
}

// Transition 校验并执行标记状态迁移。
func (m *Marker) Transition(next Status) error {
	for _, s := range m.Transitions()[m.Status] {
		if s == next {
			m.Status = next
			m.UpdatedAt = TimeNow()
			return nil
		}
	}
	return ErrInvalidState
}
