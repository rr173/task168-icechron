package service

import (
	"context"
	"path/filepath"
	"testing"

	"task168-icechron/internal/model"
	"task168-icechron/internal/store"
)

func TestBug08_MarkerIdentityKeepsSourceAndType(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "ice.db"))
	if err != nil { t.Fatal(err) }
	defer st.Close()
	svc := New(st)
	core, err := svc.CreateCore(context.Background(), CreateCoreInput{Name: "core", MinDepth: 0, MaxDepth: 100})
	if err != nil { t.Fatal(err) }
	base := SubmitMarkerInput{CoreID: core.ID, Depth: 10, Interval: model.Interval{Min: 9, Max: 11}, Note: "same"}
	if _, dup, err := svc.SubmitMarker(context.Background(), SubmitMarkerInput{CoreID: core.ID, Source: "lab-a", Type: model.MarkerTypeTephra, Depth: base.Depth, Interval: base.Interval, Note: base.Note}); err != nil || dup { t.Fatalf("first marker: dup=%v err=%v", dup, err) }
	if _, dup, err := svc.SubmitMarker(context.Background(), SubmitMarkerInput{CoreID: core.ID, Source: "lab-b", Type: model.MarkerTypeIsotope, Depth: base.Depth, Interval: base.Interval, Note: base.Note}); err != nil { t.Fatal(err) } else if dup { t.Fatal("different source/type was treated as duplicate") }
}
