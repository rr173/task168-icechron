package service

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"task168-icechron/internal/model"
	"task168-icechron/internal/store"
)

func TestBug01_PublishedCoreRejectsNewMarker(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "ice.db"))
	if err != nil { t.Fatal(err) }
	defer st.Close()
	svc := New(st)
	core, err := svc.CreateCore(context.Background(), CreateCoreInput{Name: "published", MinDepth: 0, MaxDepth: 100})
	if err != nil { t.Fatal(err) }
	if _, err = svc.TransitionCore(context.Background(), core.ID, model.CoreStatusNegotiating); err != nil { t.Fatal(err) }
	if _, err = svc.TransitionCore(context.Background(), core.ID, model.CoreStatusPublished); err != nil { t.Fatal(err) }
	_, _, err = svc.SubmitMarker(context.Background(), SubmitMarkerInput{CoreID: core.ID, Source: "lab", Type: model.MarkerTypeTephra, Depth: 10, Interval: model.Interval{Min: 9, Max: 11}})
	if err == nil { t.Fatal("published core accepted a new marker") }
	if !errors.Is(err, model.ErrInvalidState) { t.Fatalf("expected invalid state, got %v", err) }
}
