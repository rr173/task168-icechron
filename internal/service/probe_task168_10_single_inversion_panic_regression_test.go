package service

import (
	"context"
	"testing"

	"task168-icechron/internal/model"
	"task168-icechron/internal/store"
)

func TestBug10_SingleBoundaryInversionDoesNotPanic(t *testing.T) {
	svc, st := newTestService(t)
	ctx := context.Background()
	core, err := svc.CreateCore(ctx, CreateCoreInput{Name: "core", MinDepth: 0, MaxDepth: 100})
	if err != nil { t.Fatal(err) }
	bs := store.NewBoundaryStore(st)
	for _, b := range []*model.Boundary{
		{ID: "b1", CoreID: core.ID, Name: "first", Interval: model.Interval{Min: 0, Max: 10}, Confidence: model.ConfidenceHigh, Status: model.BoundaryStatusNegotiating, CreatedAt: model.TimeNow(), UpdatedAt: model.TimeNow()},
		{ID: "b2", CoreID: core.ID, Name: "second", Interval: model.Interval{Min: 5, Max: 6}, Confidence: model.ConfidenceHigh, Status: model.BoundaryStatusNegotiating, CreatedAt: model.TimeNow(), UpdatedAt: model.TimeNow()},
	} {
		if err := bs.Create(ctx, b); err != nil { t.Fatal(err) }
	}
	violations, err := svc.FindConflicts(ctx, core.ID)
	if err != nil { t.Fatal(err) }
	if len(violations) != 1 { t.Fatalf("violations=%d, want 1", len(violations)) }
}
