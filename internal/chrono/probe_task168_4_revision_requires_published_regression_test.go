package chrono

import (
	"context"
	"errors"
	"testing"

	"task168-icechron/internal/model"
)

func TestBug04_RevisionCannotUseRevisionAsBase(t *testing.T) {
	r, _, svc := newFake([]*model.Boundary{{ID: "b1"}}, "epoch")
	r.latest = &model.ChronModel{ID: "m1", CoreID: "c1", Name: "rev", Status: model.ModelStatusRevision, Version: 2, BoundaryIDs: []string{"b1"}}
	if _, err := svc.NewRevision(context.Background(), "c1"); !errors.Is(err, model.ErrNotReady) {
		t.Fatalf("expected published-base gate, got %v", err)
	}
}
