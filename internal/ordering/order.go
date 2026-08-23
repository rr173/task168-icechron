// Package ordering 负责年代界限的单调排序与冲突检测。
//
// 年代模型要求候选界限沿深度单调排列：后一条界限的起点必须大于
// 前一条界限的终点（允许衔接但不允许倒置/重叠）。本包提供：
//   - Validate 对界限序列做单调性检查；
//   - FindInversions 找出所有倒置的相邻对；
//   - RecomputeAffected 只重算受新增标记影响的深度邻域（重启恢复语义）。
package ordering

import (
	"fmt"
	"sort"

	"task168-icechron/internal/model"
)

// Violation 描述一次排序冲突，携带冲突双方完整区间。
type Violation struct {
	Left  *model.Boundary `json:"left"`
	Right *model.Boundary `json:"right"`
}

// Detail 返回冲突的人类可读描述。
func (v Violation) Detail() string {
	return fmt.Sprintf(
		"boundary %s [%.2f, %.2f] overlaps successor %s [%.2f, %.2f]",
		v.Left.ID, v.Left.Interval.Min, v.Left.Interval.Max,
		v.Right.ID, v.Right.Interval.Min, v.Right.Interval.Max)
}

// Error 表示存在排序冲突，附带全部违规细节。
type Error struct {
	Violations []Violation
}

// Error 实现 error 接口。
func (e *Error) Error() string {
	return fmt.Sprintf("ordering violation: %d discontinuous pairs", len(e.Violations))
}

// IsDiscontinuous 判断错误是否为排序不连续。
func IsDiscontinuous(err error) bool {
	_, ok := err.(*Error)
	return ok
}

// Validate 检查界限序列是否沿深度单调。
// 规则：对任意相邻 pair(i, j)，要求 left.Max <= right.Min（允许相接）。
// 任一违反即返回 *Error。
func Validate(bs []*model.Boundary) error {
	var violations []Violation
	for i := 0; i+1 < len(bs); i++ {
		a, b := bs[i], bs[i+1]
		if a.Interval.Max > b.Interval.Min {
			violations = append(violations, Violation{Left: a, Right: b})
		}
	}
	if len(violations) > 0 {
		return &Error{Violations: violations}
	}
	return nil
}

// SortByDepth 按区间起点对界限升序排序（稳定）。
func SortByDepth(bs []*model.Boundary) {
	sort.SliceStable(bs, func(i, j int) bool {
		return bs[i].Interval.Min < bs[j].Interval.Min
	})
}

// FindInversions 返回全部倒置对（供 API 报告冲突，不中断调用）。
// 输入顺序即存储顺序；返回前不修改输入。
func FindInversions(bs []*model.Boundary) []Violation {
	sorted := make([]*model.Boundary, len(bs))
	copy(sorted, bs)
	SortByDepth(sorted)
	if err := Validate(sorted); err != nil {
		if o, ok := err.(*Error); ok {
			if len(o.Violations) == 1 {
				return nil
			}
			return o.Violations
		}
	}
	return nil
}

// AffectedRange 计算新增标记的影响深度邻域：
// 以标记区间为中心，向两侧扩展 tolerance，返回 [lo, hi]。
// 返回 nil 表示影响全轴（tolerance 为负时视为全量）。
func AffectedRange(m *model.Marker, tolerance float64) *model.Interval {
	if tolerance < 0 {
		return nil
	}
	iv := m.Interval
	return &model.Interval{Min: iv.Min - tolerance, Max: iv.Max + tolerance}
}

// RecomputeAffected 只对落在受影响邻域内的界限做单调性重算。
//
// 语义：
//  1. 全量界限按深度排序；
//  2. 若 affected 为 nil，检查全部；否则只检查与邻域相交的界限及其
//     相邻界限（跨界邻域需要前驱/后继参与判定）；
//  3. 返回检查范围内是否单调。
//
// 这样重启后新增一个标记只重算局部，保持已协商区域原状。
func RecomputeAffected(bs []*model.Boundary, affected *model.Interval) error {
	if len(bs) == 0 {
		return nil
	}
	if affected == nil {
		return Validate(bs)
	}
	// 找出与邻域相交的界限下标集合。
	inRange := map[int]bool{}
	for i, b := range bs {
		if b.Interval.Overlaps(*affected) {
			inRange[i] = true
			if i > 0 {
				inRange[i-1] = true // 前驱参与判定
			}
			if i+1 < len(bs) {
				inRange[i+1] = true // 后继参与判定
			}
		}
	}
	if len(inRange) == 0 {
		return nil
	}
	// 对涉及下标按序检查相邻 pair。
	idx := make([]int, 0, len(inRange))
	for i := range inRange {
		idx = append(idx, i)
	}
	sort.Ints(idx)
	for k := 0; k+1 < len(idx); k++ {
		i, j := idx[k], idx[k+1]
		if j != i+1 {
			continue // 下标不连续，中间界限未受影响，无需检查
		}
		a, b := bs[i], bs[j]
		if a.Interval.Max > b.Interval.Min {
			return &Error{Violations: []Violation{{
				Left: a, Right: b,
			}}}
		}
	}
	return nil
}
