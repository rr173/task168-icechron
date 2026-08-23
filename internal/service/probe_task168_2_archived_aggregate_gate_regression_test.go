package service

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"task168-icechron/internal/model"
	"task168-icechron/internal/store"
)

func TestBug02_ArchivedCoreRejectsAggregation(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "ice.db"))
	if err != nil { t.Fatal(err) }
	defer st.Close()
	svc := New(st)
	core, err := svc.CreateCore(context.Background(), CreateCoreInput{Name: "archived", MinDepth: 0, MaxDepth: 100})
	if err != nil { t.Fatal(err) }
	if _, err = svc.TransitionCore(context.Background(), core.ID, model.CoreStatusArchived); err != nil { t.Fatal(err) }
	_, err = svc.AggregateCore(context.Background(), core.ID)
	if err == nil { t.Fatal("archived core accepted aggregation") }
	if !errors.Is(err, model.ErrInvalidState) { t.Fatalf("expected invalid state, got %v", err) }
}
