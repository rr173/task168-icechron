package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"task168-icechron/internal/model"
)

// tempStore 打开临时数据库用于测试。
func tempStore(t *testing.T) *Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestStore_OpenMigrateReopen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mig.db")

	s1, err := Open(path)
	if err != nil {
		t.Fatalf("first open: %v", err)
	}
	// 插入一条冰芯。
	cs := NewCoreStore(s1)
	now := Now()
	c := &model.IceCore{
		ID: "core-1", Name: "EPICA", Site: "Antarctica",
		MinDepth: 0, MaxDepth: 3200, Status: model.CoreStatusModeling,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := cs.Create(context.Background(), c); err != nil {
		t.Fatalf("create core: %v", err)
	}
	if err := s1.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	// 重新打开：数据应保留。
	s2, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer s2.Close()
	cs2 := NewCoreStore(s2)
	got, err := cs2.Get(context.Background(), "core-1")
	if err != nil {
		t.Fatalf("get after reopen: %v", err)
	}
	if got.Name != "EPICA" || got.Status != model.CoreStatusModeling {
		t.Errorf("reloaded core mismatch: %+v", got)
	}
}

func TestCoreStore_NotFound(t *testing.T) {
	s := tempStore(t)
	cs := NewCoreStore(s)
	_, err := cs.Get(context.Background(), "nope")
	if !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestMarkerStore_DuplicateKey(t *testing.T) {
	s := tempStore(t)
	ctx := context.Background()
	cs := NewCoreStore(s)
	ms := NewMarkerStore(s)

	now := Now()
	c := &model.IceCore{ID: "c1", Name: "C", MinDepth: 0, MaxDepth: 100,
		Status: model.CoreStatusModeling, CreatedAt: now, UpdatedAt: now}
	if err := cs.Create(ctx, c); err != nil {
		t.Fatal(err)
	}
	mk := &model.Marker{ID: "m1", CoreID: "c1", Source: "Lab", Type: model.MarkerTypeTephra,
		Depth: 50, Interval: model.Interval{Min: 45, Max: 55}, ContentHash: "h1",
		Status: model.MarkerStatusPending, CreatedAt: now, UpdatedAt: now}
	if err := ms.Create(ctx, mk); err != nil {
		t.Fatal(err)
	}
	// 同幂等键再次插入应返回 ErrDuplicate。
	dup := &model.Marker{ID: "m2", CoreID: "c1", Source: "Lab", Type: model.MarkerTypeTephra,
		Depth: 50, Interval: model.Interval{Min: 45, Max: 55}, ContentHash: "h1",
		Status: model.MarkerStatusPending, CreatedAt: now, UpdatedAt: now}
	if err := ms.Create(ctx, dup); !errors.Is(err, model.ErrDuplicate) {
		t.Fatalf("expected duplicate, got %v", err)
	}
}

func TestMarkerStore_GetByKey(t *testing.T) {
	s := tempStore(t)
	ctx := context.Background()
	cs := NewCoreStore(s)
	ms := NewMarkerStore(s)
	now := Now()
	if err := cs.Create(ctx, &model.IceCore{ID: "c1", Name: "C", MinDepth: 0, MaxDepth: 100,
		Status: model.CoreStatusModeling, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	mk := &model.Marker{ID: "m1", CoreID: "c1", Source: "Lab", Type: model.MarkerTypeTephra,
		Depth: 50, Interval: model.Interval{Min: 45, Max: 55}, ContentHash: "h1",
		Status: model.MarkerStatusPending, CreatedAt: now, UpdatedAt: now}
	if err := ms.Create(ctx, mk); err != nil {
		t.Fatal(err)
	}
	got, err := ms.GetByKey(ctx, "Lab", model.MarkerTypeTephra, "h1")
	if err != nil {
		t.Fatalf("get by key: %v", err)
	}
	if got.ID != "m1" {
		t.Errorf("got %s, want m1", got.ID)
	}
	// 相同内容哈希、但来源/类型不同的记录不得视为同一标记。
	if _, err := ms.GetByKey(ctx, "OtherLab", model.MarkerTypeTephra, "h1"); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("different source must not match, got err=%v", err)
	}
	if _, err := ms.GetByKey(ctx, "Lab", model.MarkerTypeIsotope, "h1"); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("different type must not match, got err=%v", err)
	}
}

func TestMarkerEpoch_ChangesOnStatus(t *testing.T) {
	s := tempStore(t)
	ctx := context.Background()
	cs := NewCoreStore(s)
	ms := NewMarkerStore(s)
	now := Now()
	if err := cs.Create(ctx, &model.IceCore{ID: "c1", Name: "C", MinDepth: 0, MaxDepth: 100,
		Status: model.CoreStatusModeling, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	mk := &model.Marker{ID: "m1", CoreID: "c1", Source: "Lab", Type: model.MarkerTypeTephra,
		Depth: 50, Interval: model.Interval{Min: 45, Max: 55}, ContentHash: "h1",
		Status: model.MarkerStatusPending, CreatedAt: now, UpdatedAt: now}
	if err := ms.Create(ctx, mk); err != nil {
		t.Fatal(err)
	}
	e1, err := ms.MarkerEpoch(ctx, "c1")
	if err != nil {
		t.Fatal(err)
	}
	if err := ms.UpdateStatus(ctx, "m1", model.MarkerStatusSupporting, now.Format(timeLayout)); err != nil {
		t.Fatal(err)
	}
	e2, err := ms.MarkerEpoch(ctx, "c1")
	if err != nil {
		t.Fatal(err)
	}
	if e1 == e2 {
		t.Error("epoch should change when marker status changes")
	}
}

func TestOpinionStore_Resolve(t *testing.T) {
	s := tempStore(t)
	ctx := context.Background()
	cs := NewCoreStore(s)
	os := NewOpinionStore(s)
	bs := NewBoundaryStore(s)
	now := Now()
	if err := cs.Create(ctx, &model.IceCore{ID: "c1", Name: "C", MinDepth: 0, MaxDepth: 100,
		Status: model.CoreStatusModeling, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := bs.Create(ctx, &model.Boundary{ID: "b1", CoreID: "c1", Name: "B",
		Interval: model.Interval{Min: 0, Max: 10}, Confidence: model.ConfidenceLow,
		Status: model.BoundaryStatusNegotiating, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	o := &model.Opinion{ID: "o1", BoundaryID: "b1", CoreID: "c1", Researcher: "Dr A",
		Position: model.PositionSupport, AdoptFrom: 0, AdoptTo: 10,
		Confidence: model.ConfidenceHigh, CreatedAt: now, UpdatedAt: now}
	if err := os.Create(ctx, o); err != nil {
		t.Fatal(err)
	}
	if err := os.MarkResolved(ctx, "o1", "Reviewer", now.Format(timeLayout)); err != nil {
		t.Fatal(err)
	}
	got, err := os.Get(ctx, "o1")
	if err != nil {
		t.Fatal(err)
	}
	if !got.Resolved || got.ResolvedBy != "Reviewer" {
		t.Errorf("opinion not resolved properly: %+v", got)
	}
}

func TestModelStore_NextVersion(t *testing.T) {
	s := tempStore(t)
	ctx := context.Background()
	cs := NewCoreStore(s)
	models := NewModelStore(s)
	now := Now()
	if err := cs.Create(ctx, &model.IceCore{ID: "c1", Name: "C", MinDepth: 0, MaxDepth: 100,
		Status: model.CoreStatusModeling, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	m1 := &model.ChronModel{ID: "mdl-1", CoreID: "c1", Name: "v1", Version: 1,
		Status: model.ModelStatusDraft, CreatedAt: now, UpdatedAt: now}
	if err := models.Create(ctx, m1); err != nil {
		t.Fatal(err)
	}
	v, err := models.NextVersion(ctx, "c1")
	if err != nil {
		t.Fatal(err)
	}
	if v != 2 {
		t.Errorf("next version = %d, want 2", v)
	}
	latest, err := models.LatestByCore(ctx, "c1")
	if err != nil {
		t.Fatal(err)
	}
	if latest.Version != 1 {
		t.Errorf("latest version = %d, want 1", latest.Version)
	}
}

func TestStore_DeleteCorrupt(t *testing.T) {
	// 确保初始化时目录不存在也能创建。
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "nested", "x.db")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("open with nested dir: %v", err)
	}
	defer s.Close()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("db file not created: %v", err)
	}
}
