package model

import (
	"errors"
	"testing"
)

func TestNewInterval(t *testing.T) {
	iv, err := NewInterval(1, 5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if iv.Length() != 4 {
		t.Errorf("length = %v, want 4", iv.Length())
	}
	if _, err := NewInterval(-1, 5); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("negative min should fail, got %v", err)
	}
	if _, err := NewInterval(5, 2); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("inverted interval should fail, got %v", err)
	}
}

func TestIntervalOverlapsAndMerge(t *testing.T) {
	a, _ := NewInterval(0, 10)
	b, _ := NewInterval(8, 20)
	if !a.Overlaps(b) {
		t.Error("expected overlap")
	}
	m := a.Merge(b)
	if m.Min != 0 || m.Max != 20 {
		t.Errorf("merge = [%v, %v], want [0, 20]", m.Min, m.Max)
	}
	c, _ := NewInterval(30, 40)
	if a.Overlaps(c) {
		t.Error("expected no overlap")
	}
	if g := a.GapTo(c); g != 20 {
		t.Errorf("gap = %v, want 20", g)
	}
}

func TestConfidenceValid(t *testing.T) {
	if !ConfidenceLow.Valid() || !ConfidenceCertain.Valid() {
		t.Error("low/certain should be valid")
	}
	if Confidence(0).Valid() || Confidence(99).Valid() {
		t.Error("out-of-range confidence should be invalid")
	}
	if ConfidenceHigh.Label() != "high" {
		t.Errorf("label = %s, want high", ConfidenceHigh.Label())
	}
}

func TestMarkerTypeValid(t *testing.T) {
	for _, typ := range []string{MarkerTypeTephra, MarkerTypeIsotope, MarkerTypeLayerCount,
		MarkerTypeGasBubble, MarkerTypeMagnetic} {
		if !MarkerTypeValid(typ) {
			t.Errorf("type %s should be valid", typ)
		}
	}
	if MarkerTypeValid("unknown") {
		t.Error("unknown type should be invalid")
	}
}

func TestCoreTransition(t *testing.T) {
	c := &IceCore{Status: CoreStatusModeling}
	if err := c.Transition(CoreStatusNegotiating); err != nil {
		t.Fatalf("modeling->negotiating should pass: %v", err)
	}
	if err := c.Transition(CoreStatusPublished); err != nil {
		t.Fatalf("negotiating->published should pass: %v", err)
	}
	if err := c.Transition(CoreStatusModeling); !errors.Is(err, ErrInvalidState) {
		t.Errorf("published->modeling should fail, got %v", err)
	}
	if !c.CanPublish() {
		// 已发布后不可再 publish（无意义但状态机允许到 archived）。
		t.Log("published core no longer negotiating")
	}
}

func TestCoreDepthInRange(t *testing.T) {
	c := &IceCore{MinDepth: 0, MaxDepth: 100}
	if !c.DepthInRange(50) {
		t.Error("50 should be in range")
	}
	if c.DepthInRange(101) {
		t.Error("101 should be out of range")
	}
}

func TestMarkerTransition(t *testing.T) {
	m := &Marker{Status: MarkerStatusPending}
	if err := m.Transition(MarkerStatusSupporting); err != nil {
		t.Fatalf("pending->supporting should pass: %v", err)
	}
	if err := m.Transition(MarkerStatusExcluded); err != nil {
		t.Fatalf("supporting->excluded should pass: %v", err)
	}
	if err := m.Transition(MarkerStatusPending); !errors.Is(err, ErrInvalidState) {
		t.Errorf("excluded->pending should fail, got %v", err)
	}
}

func TestBoundaryTransition(t *testing.T) {
	b := &Boundary{Status: BoundaryStatusAggregating}
	if err := b.Transition(BoundaryStatusNegotiating); err != nil {
		t.Fatalf("aggregating->negotiating should pass: %v", err)
	}
	if err := b.Transition(BoundaryStatusAccepted); err != nil {
		t.Fatalf("negotiating->accepted should pass: %v", err)
	}
	if err := b.Transition(BoundaryStatusNegotiating); !errors.Is(err, ErrInvalidState) {
		t.Errorf("accepted->negotiating should fail, got %v", err)
	}
}

func TestChronModelTransition(t *testing.T) {
	m := &ChronModel{Status: ModelStatusDraft}
	if err := m.Transition(ModelStatusPeerReview); err != nil {
		t.Fatalf("draft->peer_review should pass: %v", err)
	}
	if err := m.Transition(ModelStatusPublished); err != nil {
		t.Fatalf("peer_review->published should pass: %v", err)
	}
	if err := m.Transition(ModelStatusRevision); err != nil {
		t.Fatalf("published->revision should pass: %v", err)
	}
	if err := m.Transition(ModelStatusDraft); !errors.Is(err, ErrInvalidState) {
		t.Errorf("revision->draft should fail, got %v", err)
	}
}

func TestPositionValid(t *testing.T) {
	if !PositionValid(PositionSupport) || !PositionValid(PositionOppose) || !PositionValid(PositionAbstain) {
		t.Error("all three positions should be valid")
	}
	if PositionValid("maybe") {
		t.Error("unknown position should be invalid")
	}
}

func TestMarkerKeyAndInRange(t *testing.T) {
	c := &IceCore{MinDepth: 0, MaxDepth: 1000}
	m := &Marker{Source: "Lab", Type: MarkerTypeTephra, ContentHash: "abc", Depth: 500,
		Interval: Interval{Min: 490, Max: 510}}
	if m.Key() != "Lab:"+MarkerTypeTephra+":abc" {
		t.Errorf("key = %s", m.Key())
	}
	if !m.InRange(c) {
		t.Error("marker should be in range")
	}
	m.Interval = Interval{Min: 490, Max: 1500}
	if m.InRange(c) {
		t.Error("marker beyond range should be rejected")
	}
}

func TestMarshalStringSlice(t *testing.T) {
	if s := MarshalStringSlice(nil); s != "[]" {
		t.Errorf("nil slice should marshal to [], got %s", s)
	}
	if s := MarshalStringSlice([]string{"a", "b"}); s != `["a","b"]` {
		t.Errorf("got %s", s)
	}
	out := UnmarshalStringSlice(`["x","y"]`)
	if len(out) != 2 || out[0] != "x" {
		t.Errorf("unmarshal failed: %v", out)
	}
	if len(UnmarshalStringSlice("garbage")) != 0 {
		t.Error("garbage should unmarshal to empty")
	}
}
