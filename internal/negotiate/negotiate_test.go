package negotiate

import (
	"context"
	"errors"
	"testing"

	"task168-icechron/internal/model"
)

// fakeReader 是测试用读取仓储。
type fakeReader struct {
	bs     map[string]*model.Boundary
	ops    map[string][]*model.Opinion
	unres  map[string]int
}

func (f *fakeReader) Get(_ context.Context, id string) (*model.Boundary, error) {
	if b, ok := f.bs[id]; ok {
		return b, nil
	}
	return nil, model.ErrNotFound
}

func (f *fakeReader) ListByBoundary(_ context.Context, boundaryID string) ([]*model.Opinion, error) {
	return f.ops[boundaryID], nil
}

func (f *fakeReader) UnresolvedCount(_ context.Context, boundaryID string) (int, error) {
	return f.unres[boundaryID], nil
}

// fakeWriter 是测试用写入仓储。
type fakeWriter struct {
	ops     []*model.Opinion
	status  map[string]model.Status
	resolved map[string]bool
}

func (f *fakeWriter) Create(_ context.Context, o *model.Opinion) error {
	f.ops = append(f.ops, o)
	return nil
}

func (f *fakeWriter) MarkResolved(_ context.Context, id, by, _ string) error {
	f.resolved[id] = true
	return nil
}

func (f *fakeWriter) UpdateStatus(_ context.Context, id string, s model.Status, _ string) error {
	f.status[id] = s
	return nil
}

func newFake(b *model.Boundary) (*fakeReader, *fakeWriter, *Service) {
	r := &fakeReader{
		bs:    map[string]*model.Boundary{b.ID: b},
		ops:   map[string][]*model.Opinion{},
		unres: map[string]int{},
	}
	w := &fakeWriter{status: map[string]model.Status{}, resolved: map[string]bool{}}
	return r, w, NewService(r, w)
}

func TestSubmitOpinion_Valid(t *testing.T) {
	b := &model.Boundary{ID: "b1", CoreID: "c1", Status: model.BoundaryStatusNegotiating}
	_, _, svc := newFake(b)
	err := svc.SubmitOpinion(context.Background(), &model.Opinion{
		BoundaryID: "b1", CoreID: "c1", Researcher: "Dr A",
		Position: model.PositionSupport, AdoptFrom: 0, AdoptTo: 10,
		Confidence: model.ConfidenceHigh,
	})
	if err != nil {
		t.Fatalf("valid opinion rejected: %v", err)
	}
}

func TestSubmitOpinion_CrossCoreRejected(t *testing.T) {
	b := &model.Boundary{ID: "b1", CoreID: "c1", Status: model.BoundaryStatusNegotiating}
	_, _, svc := newFake(b)
	err := svc.SubmitOpinion(context.Background(), &model.Opinion{
		BoundaryID: "b1", CoreID: "c2", Researcher: "Dr A",
		Position: model.PositionSupport, Confidence: model.ConfidenceHigh,
	})
	if !errors.Is(err, model.ErrCrossCore) {
		t.Fatalf("expected cross-core error, got %v", err)
	}
}

func TestSubmitOpinion_InvalidPosition(t *testing.T) {
	b := &model.Boundary{ID: "b1", CoreID: "c1", Status: model.BoundaryStatusNegotiating}
	_, _, svc := newFake(b)
	err := svc.SubmitOpinion(context.Background(), &model.Opinion{
		BoundaryID: "b1", CoreID: "c1", Researcher: "Dr A",
		Position: "maybe", Confidence: model.ConfidenceHigh,
	})
	if !errors.Is(err, model.ErrInvalidArgument) {
		t.Fatalf("expected invalid argument, got %v", err)
	}
}

func TestSubmitOpinion_NegativeAdoptRangeRejected(t *testing.T) {
	b := &model.Boundary{ID: "b1", CoreID: "c1", Status: model.BoundaryStatusNegotiating}
	for _, c := range []struct {
		name      string
		from, to  float64
	}{
		{"both negative", -5, -3},
		{"from negative", -1, 10},
		{"to negative", 0, -1},
		{"inverted", 10, 5},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, _, svc := newFake(b)
			err := svc.SubmitOpinion(context.Background(), &model.Opinion{
				BoundaryID: "b1", CoreID: "c1", Researcher: "Dr A",
				Position: model.PositionSupport, AdoptFrom: c.from, AdoptTo: c.to,
				Confidence: model.ConfidenceHigh,
			})
			if !errors.Is(err, model.ErrInvalidArgument) {
				t.Fatalf("adopt range [%.2f, %.2f] should be rejected, got %v", c.from, c.to, err)
			}
		})
	}
}

func TestHasIrreconcilableConflict(t *testing.T) {
	b := &model.Boundary{ID: "b1", CoreID: "c1", Status: model.BoundaryStatusNegotiating}
	r, _, svc := newFake(b)
	r.ops["b1"] = []*model.Opinion{
		{Position: model.PositionSupport, Resolved: false},
		{Position: model.PositionOppose, Resolved: false},
	}
	conflict, err := svc.HasIrreconcilableConflict(context.Background(), "b1")
	if err != nil || !conflict {
		t.Fatalf("expected conflict, got %v err=%v", conflict, err)
	}
	// 解决 oppose 后不再冲突。
	r.ops["b1"][1].Resolved = true
	conflict, err = svc.HasIrreconcilableConflict(context.Background(), "b1")
	if err != nil || conflict {
		t.Fatalf("expected no conflict after resolve, got %v err=%v", conflict, err)
	}
}

func TestResolveOpinion_AutoAccept(t *testing.T) {
	b := &model.Boundary{ID: "b1", CoreID: "c1", Status: model.BoundaryStatusNegotiating}
	r, w, svc := newFake(b)
	r.ops["b1"] = []*model.Opinion{
		{Position: model.PositionSupport, Resolved: false},
		{Position: model.PositionOppose, Resolved: false},
	}
	// 解决 support 意见：仍有 oppose 未解决 -> 不自动接受。
	if err := svc.ResolveOpinion(context.Background(), "opn1", "b1", "Reviewer", "now"); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if !w.resolved["opn1"] {
		t.Error("opinion should be marked resolved")
	}
	if st, ok := w.status["b1"]; ok && st == model.BoundaryStatusAccepted {
		t.Error("boundary should not be accepted while oppose remains")
	}
	// 解决 oppose 意见：无互斥 -> 自动接受。
	r.ops["b1"][1].Resolved = true
	if err := svc.ResolveOpinion(context.Background(), "opn2", "b1", "Reviewer", "now"); err != nil {
		t.Fatalf("resolve second: %v", err)
	}
	if w.status["b1"] != model.BoundaryStatusAccepted {
		t.Errorf("boundary should be accepted, got %s", w.status["b1"])
	}
}
