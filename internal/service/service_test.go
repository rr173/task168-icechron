package service

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"task168-icechron/internal/model"
	"task168-icechron/internal/store"
)

// newTestService 打开临时库并构造服务。
func newTestService(t *testing.T) (*Service, *store.Store) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "svc.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return New(st), st
}

func TestFullLifecycle(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	// 创建冰芯
	core, err := svc.CreateCore(ctx, CreateCoreInput{
		Name: "DomeC", Site: "Antarctica", MinDepth: 0, MaxDepth: 500,
	})
	if err != nil {
		t.Fatalf("create core: %v", err)
	}
	if core.Status != model.CoreStatusModeling {
		t.Errorf("initial status = %s, want modeling", core.Status)
	}

	// 提交两个重叠标记
	_, dup, err := svc.SubmitMarker(ctx, SubmitMarkerInput{
		CoreID: core.ID, Source: "L1", Type: model.MarkerTypeTephra,
		Depth: 100, Interval: model.Interval{Min: 95, Max: 105},
	})
	if err != nil || dup {
		t.Fatalf("marker1: dup=%v err=%v", dup, err)
	}
	_, dup, err = svc.SubmitMarker(ctx, SubmitMarkerInput{
		CoreID: core.ID, Source: "L2", Type: model.MarkerTypeTephra,
		Depth: 102, Interval: model.Interval{Min: 98, Max: 106},
	})
	if err != nil || dup {
		t.Fatalf("marker2: dup=%v err=%v", dup, err)
	}
	// 幂等重复
	_, dup, err = svc.SubmitMarker(ctx, SubmitMarkerInput{
		CoreID: core.ID, Source: "L1", Type: model.MarkerTypeTephra,
		Depth: 100, Interval: model.Interval{Min: 95, Max: 105},
	})
	if err != nil || !dup {
		t.Fatalf("idempotent resubmit: dup=%v err=%v", dup, err)
	}

	// 聚合 -> 1 个界限
	bs, err := svc.AggregateCore(ctx, core.ID)
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}
	if len(bs) != 1 {
		t.Fatalf("expected 1 boundary, got %d", len(bs))
	}

	// 协商：支持 + 反对 -> 冲突
	_, err = svc.SubmitOpinion(ctx, SubmitOpinionInput{
		BoundaryID: bs[0].ID, CoreID: core.ID, Researcher: "A",
		Position: model.PositionSupport, AdoptFrom: 95, AdoptTo: 105,
		Confidence: model.ConfidenceHigh,
	})
	if err != nil {
		t.Fatalf("opinion support: %v", err)
	}
	oppose, err := svc.SubmitOpinion(ctx, SubmitOpinionInput{
		BoundaryID: bs[0].ID, CoreID: core.ID, Researcher: "B",
		Position: model.PositionOppose, AdoptFrom: 98, AdoptTo: 104,
		Confidence: model.ConfidenceMedium,
	})
	if err != nil {
		t.Fatalf("opinion oppose: %v", err)
	}
	has, err := svc.HasConflict(ctx, bs[0].ID)
	if err != nil || !has {
		t.Fatalf("expected conflict, got %v err=%v", has, err)
	}

	// 复核解决
	if err := svc.ResolveOpinion(ctx, oppose.ID, bs[0].ID, "Reviewer"); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	has, err = svc.HasConflict(ctx, bs[0].ID)
	if err != nil || has {
		t.Fatalf("conflict should be gone, got %v err=%v", has, err)
	}
	bnd, err := svc.GetBoundary(ctx, bs[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if bnd.Status != model.BoundaryStatusAccepted {
		t.Errorf("boundary status = %s, want accepted", bnd.Status)
	}

	// 模型发布
	mdl, err := svc.CreateModelDraft(ctx, core.ID, "v1")
	if err != nil {
		t.Fatalf("create draft: %v", err)
	}
	if err := svc.SubmitModelReview(ctx, mdl.ID); err != nil {
		t.Fatalf("submit review: %v", err)
	}
	pub, err := svc.PublishModel(ctx, mdl.ID, "Reviewer")
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if pub.Status != model.ModelStatusPublished {
		t.Errorf("publish status = %s", pub.Status)
	}

	// 修订候选
	rev, err := svc.NewRevision(ctx, core.ID)
	if err != nil {
		t.Fatalf("revision: %v", err)
	}
	if rev.Status != model.ModelStatusRevision {
		t.Errorf("revision status = %s", rev.Status)
	}

	// 统计
	stats, err := svc.GetCoreStats(ctx, core.ID)
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if stats.Markers != 2 {
		t.Errorf("markers = %d, want 2", stats.Markers)
	}
	if stats.Boundaries != 1 || stats.Opinions != 2 || stats.Models != 2 {
		t.Errorf("stats mismatch: %+v", stats)
	}
}

func TestFindConflicts_SingleInversionPair(t *testing.T) {
	// 冰芯中只有一对倒置候选界限时，FindConflicts 不得 panic，
	// 且须返回该单一倒置冲突及其详情（曾因 RequireInversions 空指针解引用崩溃）。
	svc, st := newTestService(t)
	ctx := context.Background()
	core, err := svc.CreateCore(ctx, CreateCoreInput{Name: "C", MinDepth: 0, MaxDepth: 100})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	bstore := store.NewBoundaryStore(st)
	// 两条界限的区间互相倒置（a 的终点超过 b 的起点）。
	for _, b := range []*model.Boundary{
		{ID: "bnd-a", CoreID: core.ID, Name: "a", Interval: model.Interval{Min: 0, Max: 20},
			Confidence: model.ConfidenceHigh, Status: model.BoundaryStatusNegotiating, CreatedAt: now, UpdatedAt: now},
		{ID: "bnd-b", CoreID: core.ID, Name: "b", Interval: model.Interval{Min: 10, Max: 30},
			Confidence: model.ConfidenceHigh, Status: model.BoundaryStatusNegotiating, CreatedAt: now, UpdatedAt: now},
	} {
		if err := bstore.Create(ctx, b); err != nil {
			t.Fatalf("create boundary %s: %v", b.ID, err)
		}
	}

	vs, err := svc.FindConflicts(ctx, core.ID)
	if err != nil {
		t.Fatalf("FindConflicts returned error: %v", err)
	}
	if len(vs) != 1 {
		t.Fatalf("expected 1 conflict, got %d", len(vs))
	}
	if vs[0].Left == nil || vs[0].Right == nil {
		t.Fatal("conflict must carry both boundaries")
	}
	if vs[0].Left.ID != "bnd-a" || vs[0].Right.ID != "bnd-b" {
		t.Errorf("conflict pair = %s vs %s, want bnd-a vs bnd-b", vs[0].Left.ID, vs[0].Right.ID)
	}
	if vs[0].Detail() == "" {
		t.Error("conflict detail must be non-empty")
	}
}

func TestCreateCore_InvalidRange(t *testing.T) {
	svc, _ := newTestService(t)
	_, err := svc.CreateCore(context.Background(), CreateCoreInput{
		Name: "Bad", MinDepth: 100, MaxDepth: 0,
	})
	if !errors.Is(err, model.ErrInvalidArgument) {
		t.Fatalf("expected invalid argument, got %v", err)
	}
}

func TestSubmitMarker_OutsideCoreRange(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	core, err := svc.CreateCore(ctx, CreateCoreInput{Name: "C", MinDepth: 0, MaxDepth: 100})
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = svc.SubmitMarker(ctx, SubmitMarkerInput{
		CoreID: core.ID, Source: "L", Type: model.MarkerTypeTephra,
		Depth: 500, Interval: model.Interval{Min: 490, Max: 510},
	})
	if !errors.Is(err, model.ErrInvalidArgument) {
		t.Fatalf("expected invalid argument for out-of-range marker, got %v", err)
	}
}

func TestAggregateCore_DisallowedAfterArchive(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	core, err := svc.CreateCore(ctx, CreateCoreInput{Name: "C", MinDepth: 0, MaxDepth: 100})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.TransitionCore(ctx, core.ID, model.CoreStatusArchived); err != nil {
		t.Fatal(err)
	}
	_, err = svc.AggregateCore(ctx, core.ID)
	if !errors.Is(err, model.ErrInvalidState) {
		t.Fatalf("expected invalid state, got %v", err)
	}
}

func TestTransitionCore_Illegal(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	core, err := svc.CreateCore(ctx, CreateCoreInput{Name: "C", MinDepth: 0, MaxDepth: 100})
	if err != nil {
		t.Fatal(err)
	}
	// modeling -> published 非法（需先 negotiating）。
	_, err = svc.TransitionCore(ctx, core.ID, model.CoreStatusPublished)
	if !errors.Is(err, model.ErrInvalidState) {
		t.Fatalf("expected invalid state, got %v", err)
	}
}
