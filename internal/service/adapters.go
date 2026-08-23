package service

import (
	"context"

	"task168-icechron/internal/model"
	"task168-icechron/internal/store"
)

// 本文件为领域包（aggregate / ordering / negotiate / chrono）的接口
// 提供基于 store 仓储的组合适配器。领域包保持接口纯净，不直接依赖
// store 包；跨实体操作（如协商需要同时读写意见与界限）在此组合。

// aggregateMarkerReader 实现 aggregate.MarkerReader。
type aggregateMarkerReader struct{ ms *store.MarkerStore }

func (r aggregateMarkerReader) ListUnexcludedByCore(ctx context.Context, coreID string) ([]*model.Marker, error) {
	return r.ms.ListUnexcludedByCore(ctx, coreID)
}

// aggregateBoundaryWriter 实现 aggregate.BoundaryWriter。
type aggregateBoundaryWriter struct{ bs *store.BoundaryStore }

func (w aggregateBoundaryWriter) Create(ctx context.Context, b *model.Boundary) error {
	return w.bs.Create(ctx, b)
}
func (w aggregateBoundaryWriter) Update(ctx context.Context, b *model.Boundary) error {
	return w.bs.Update(ctx, b)
}
func (w aggregateBoundaryWriter) Get(ctx context.Context, id string) (*model.Boundary, error) {
	return w.bs.Get(ctx, id)
}

// negotiateReader 实现 negotiate.BoundaryOpinionReader。
type negotiateReader struct {
	bs *store.BoundaryStore
	os *store.OpinionStore
}

func (r negotiateReader) Get(ctx context.Context, id string) (*model.Boundary, error) {
	return r.bs.Get(ctx, id)
}
func (r negotiateReader) ListByBoundary(ctx context.Context, boundaryID string) ([]*model.Opinion, error) {
	return r.os.ListByBoundary(ctx, boundaryID)
}
func (r negotiateReader) UnresolvedCount(ctx context.Context, boundaryID string) (int, error) {
	return r.os.UnresolvedCount(ctx, boundaryID)
}

// negotiateWriter 实现 negotiate.OpinionWriter。
type negotiateWriter struct {
	os *store.OpinionStore
	bs *store.BoundaryStore
}

func (w negotiateWriter) Create(ctx context.Context, o *model.Opinion) error {
	return w.os.Create(ctx, o)
}
func (w negotiateWriter) MarkResolved(ctx context.Context, id, by, at string) error {
	return w.os.MarkResolved(ctx, id, by, at)
}
func (w negotiateWriter) UpdateStatus(ctx context.Context, id string, status model.Status, at string) error {
	return w.bs.UpdateStatus(ctx, id, status, at)
}

// chronoReader 实现 chrono.ModelReader：跨 boundary/marker/model 仓储。
type chronoReader struct {
	bs     *store.BoundaryStore
	ms     *store.MarkerStore
	models *store.ModelStore
}

func (r chronoReader) ListAccepted(ctx context.Context, coreID string) ([]*model.Boundary, error) {
	return r.bs.ListAccepted(ctx, coreID)
}
func (r chronoReader) MarkerEpoch(ctx context.Context, coreID string) (string, error) {
	return r.ms.MarkerEpoch(ctx, coreID)
}
func (r chronoReader) LatestByCore(ctx context.Context, coreID string) (*model.ChronModel, error) {
	return r.models.LatestByCore(ctx, coreID)
}

// chronoWriter 实现 chrono.ModelWriter。
type chronoWriter struct{ models *store.ModelStore }

func (w chronoWriter) Create(ctx context.Context, m *model.ChronModel) error {
	return w.models.Create(ctx, m)
}
func (w chronoWriter) Update(ctx context.Context, m *model.ChronModel) error {
	return w.models.Update(ctx, m)
}
func (w chronoWriter) Get(ctx context.Context, id string) (*model.ChronModel, error) {
	return w.models.Get(ctx, id)
}
func (w chronoWriter) ListByCore(ctx context.Context, coreID string) ([]*model.ChronModel, error) {
	return w.models.ListByCore(ctx, coreID)
}
func (w chronoWriter) NextVersion(ctx context.Context, coreID string) (int, error) {
	return w.models.NextVersion(ctx, coreID)
}
