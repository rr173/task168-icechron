package ordering

import (
	"errors"
	"testing"

	"task168-icechron/internal/model"
)

func mkBoundary(id string, lo, hi float64) *model.Boundary {
	return &model.Boundary{ID: id, Interval: model.Interval{Min: lo, Max: hi}}
}

func TestValidate_Monotonic(t *testing.T) {
	bs := []*model.Boundary{mkBoundary("a", 0, 10), mkBoundary("b", 10, 20), mkBoundary("c", 25, 30)}
	if err := Validate(bs); err != nil {
		t.Fatalf("monotonic sequence should pass: %v", err)
	}
}

func TestValidate_OverlapDetected(t *testing.T) {
	bs := []*model.Boundary{mkBoundary("a", 0, 15), mkBoundary("b", 10, 20)}
	err := Validate(bs)
	if err == nil {
		t.Fatal("overlap should be detected")
	}
	if !IsDiscontinuous(err) {
		t.Fatalf("expected discontinuous error, got %T", err)
	}
	var oe *Error
	if !errors.As(err, &oe) || len(oe.Violations) != 1 {
		t.Fatalf("expected 1 violation, got %+v", err)
	}
}

func TestValidate_UnsortedInput(t *testing.T) {
	bs := []*model.Boundary{mkBoundary("b", 20, 30), mkBoundary("a", 0, 10)}
	// Validate 假设输入已排序，因此这里应检测到倒置。
	err := Validate(bs)
	if err == nil {
		t.Fatal("unsorted input should be flagged")
	}
}

func TestValidate_TrailingInversionDetected(t *testing.T) {
	// 末尾相邻对的倒置必须被报告（防止循环提前结束的回归）。
	bs := []*model.Boundary{mkBoundary("a", 0, 10), mkBoundary("b", 10, 20), mkBoundary("c", 15, 25)}
	err := Validate(bs)
	if err == nil {
		t.Fatal("trailing inversion should be detected")
	}
	var oe *Error
	if !errors.As(err, &oe) || len(oe.Violations) != 1 {
		t.Fatalf("expected 1 violation, got %+v", err)
	}
	if oe.Violations[0].Left.ID != "b" || oe.Violations[0].Right.ID != "c" {
		t.Errorf("trailing inversion pair wrong: %s vs %s",
			oe.Violations[0].Left.ID, oe.Violations[0].Right.ID)
	}
}

func TestValidate_SingleInversionPairDetected(t *testing.T) {
	// 仅一对倒置（len==2）也必须报告，不得静默忽略。
	bs := []*model.Boundary{mkBoundary("a", 0, 30), mkBoundary("b", 10, 20)}
	if err := Validate(bs); err == nil {
		t.Fatal("sole inverted pair should be detected")
	}
}

func TestValidate_MultipleInversionsAllReported(t *testing.T) {
	bs := []*model.Boundary{
		mkBoundary("a", 0, 15),  // a-b 倒置
		mkBoundary("b", 10, 25), // b-c 倒置
		mkBoundary("c", 20, 30),
	}
	var oe *Error
	if !errors.As(Validate(bs), &oe) || len(oe.Violations) != 2 {
		t.Fatalf("expected 2 violations, got %+v", oe)
	}
}

func TestSortByDepth_Stable(t *testing.T) {
	bs := []*model.Boundary{
		mkBoundary("b", 20, 30), mkBoundary("a", 0, 10), mkBoundary("c", 5, 15),
	}
	SortByDepth(bs)
	if bs[0].ID != "a" || bs[1].ID != "c" || bs[2].ID != "b" {
		t.Errorf("sort order wrong: %s %s %s", bs[0].ID, bs[1].ID, bs[2].ID)
	}
}

func TestFindInversions(t *testing.T) {
	bs := []*model.Boundary{mkBoundary("a", 0, 10), mkBoundary("b", 5, 15), mkBoundary("c", 20, 30)}
	inv := FindInversions(bs)
	if len(inv) != 1 {
		t.Fatalf("expected 1 inversion, got %d", len(inv))
	}
	if inv[0].Left.ID != "a" || inv[0].Right.ID != "b" {
		t.Errorf("inversion pair wrong: %s vs %s", inv[0].Left.ID, inv[0].Right.ID)
	}
	if inv[0].Detail() == "" {
		t.Error("detail should be non-empty")
	}
}

func TestAffectedRange(t *testing.T) {
	m := &model.Marker{Interval: model.Interval{Min: 100, Max: 110}}
	r := AffectedRange(m, 5)
	if r == nil || r.Min != 95 || r.Max != 115 {
		t.Errorf("range = %+v, want [95, 115]", r)
	}
	if r2 := AffectedRange(m, -1); r2 != nil {
		t.Error("negative tolerance should mean full range (nil)")
	}
}

func TestRecomputeAffected_Partial(t *testing.T) {
	bs := []*model.Boundary{mkBoundary("a", 0, 10), mkBoundary("b", 20, 30), mkBoundary("c", 40, 50)}
	affected := &model.Interval{Min: 18, Max: 22} // 只影响 b
	if err := RecomputeAffected(bs, affected); err != nil {
		t.Fatalf("no overlap in affected range should pass: %v", err)
	}
	// 邻域覆盖 a/b 边界 -> 应触发冲突（b 起点 20 > a 终点 10 实际不冲突，OK）。
	affected2 := &model.Interval{Min: 5, Max: 25}
	if err := RecomputeAffected(bs, affected2); err != nil {
		t.Fatalf("a-b adjacent should pass: %v", err)
	}
}

func TestRecomputeAffected_DetectsLocalOverlap(t *testing.T) {
	bs := []*model.Boundary{mkBoundary("a", 0, 25), mkBoundary("b", 20, 30)}
	affected := &model.Interval{Min: 22, Max: 24}
	err := RecomputeAffected(bs, affected)
	if err == nil {
		t.Fatal("local overlap should be detected")
	}
	if !IsDiscontinuous(err) {
		t.Errorf("expected discontinuous error, got %T", err)
	}
}

func TestClassifyMarkers(t *testing.T) {
	bs := []*model.Boundary{mkBoundary("a", 0, 10), mkBoundary("b", 20, 30)}
	ms := []*model.Marker{
		{ID: "m1", Depth: 5, Interval: model.Interval{Min: 4, Max: 6}},   // inside a
		{ID: "m2", Depth: 50, Interval: model.Interval{Min: 45, Max: 55}}, // nowhere
	}
	st := ClassifyMarkers(bs, ms)
	if st["m1"] != model.MarkerStatusSupporting {
		t.Errorf("m1 should be supporting, got %s", st["m1"])
	}
	if st["m2"] != model.MarkerStatusPending {
		t.Errorf("m2 should be pending, got %s", st["m2"])
	}
}
