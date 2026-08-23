package service

import (
	"context"
	"testing"

	"task168-icechron/internal/model"
	"task168-icechron/internal/store"
)

func TestBug09_RevisionWithUpdatedMarkerDoesNotPanic(t *testing.T) {
	svc, st := newTestService(t)
	ctx := context.Background()
	core, err := svc.CreateCore(ctx, CreateCoreInput{Name: "core", MinDepth: 0, MaxDepth: 100})
	if err != nil { t.Fatal(err) }
	marker, _, err := svc.SubmitMarker(ctx, SubmitMarkerInput{CoreID: core.ID, Source: "lab", Type: model.MarkerTypeTephra, Depth: 10, Interval: model.Interval{Min: 9, Max: 11}})
	if err != nil { t.Fatal(err) }
	boundary := &model.Boundary{ID: "b1", CoreID: core.ID, Name: "b", Interval: model.Interval{Min: 9, Max: 11}, Confidence: model.ConfidenceHigh, Status: model.BoundaryStatusAccepted, CreatedAt: model.TimeNow(), UpdatedAt: model.TimeNow()}
	if err := store.NewBoundaryStore(st).Create(ctx, boundary); err != nil { t.Fatal(err) }
	base := &model.ChronModel{ID: "m1", CoreID: core.ID, Name: "published", Version: 1, Status: model.ModelStatusPublished, BoundaryIDs: []string{"b1"}, MarkerEpoch: "epoch-old", CreatedAt: model.TimeNow(), UpdatedAt: model.TimeNow()}
	if err := store.NewModelStore(st).Create(ctx, base); err != nil { t.Fatal(err) }
	if _, err := svc.TransitionMarker(ctx, marker.ID, model.MarkerStatusSupporting); err != nil { t.Fatal(err) }
	revision, err := svc.NewRevision(ctx, core.ID)
	if err != nil { t.Fatal(err) }
	if revision.Status != model.ModelStatusRevision || revision.MarkerEpoch == "" { t.Fatalf("unexpected revision: %+v", revision) }
}
