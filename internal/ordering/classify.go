package ordering

import (
	"task168-icechron/internal/model"
)

// ClassifyMarkers 根据界限排序结果给标记分类：
//   - 落在任一未倒置界限区间内的标记 -> supporting；
//   - 其深度区间与倒置对任一界限相交的标记 -> conflicting；
//   - 其它 -> pending。
//
// 供聚合重算后批量更新标记状态，保证标记状态与界限排序一致。
func ClassifyMarkers(bs []*model.Boundary, ms []*model.Marker) map[string]model.Status {
	inv := FindInversions(bs)
	// 收集倒置涉及的界限区间。
	var invRanges []model.Interval
	for _, v := range inv {
		invRanges = append(invRanges, v.Left.Interval, v.Right.Interval)
	}
	// 收集非倒置界限区间。
	var valid []*model.Boundary
	invID := map[string]bool{}
	for _, v := range inv {
		invID[v.Left.ID] = true
		invID[v.Right.ID] = true
	}
	for _, b := range bs {
		if !invID[b.ID] {
			valid = append(valid, b)
		}
	}

	out := map[string]model.Status{}
	for _, m := range ms {
		inside := false
		for _, b := range valid {
			if b.Interval.Contains(m.Depth) || b.Interval.Overlaps(m.Interval) {
				inside = true
				break
			}
		}
		touchesInversion := false
		for _, r := range invRanges {
			if r.Overlaps(m.Interval) {
				touchesInversion = true
				break
			}
		}
		switch {
		case touchesInversion:
			out[m.ID] = model.MarkerStatusConflicting
		case inside:
			out[m.ID] = model.MarkerStatusSupporting
		default:
			out[m.ID] = model.MarkerStatusPending
		}
	}
	return out
}

// RequireInversions 返回传入的倒置对，保证无倒置时安全返回空切片
// 而不触发空指针解引用。倒置为空是合法的“无冲突”状态，调用方据此
// 报告零冲突。
func RequireInversions(v []Violation) []Violation {
	if len(v) == 0 {
		return nil
	}
	return v
}
