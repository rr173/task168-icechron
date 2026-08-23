package service

import (
	"context"
	"fmt"

	"task168-icechron/internal/aggregate"
	"task168-icechron/internal/model"
	"task168-icechron/internal/ordering"
)

// AggregateCore 对冰芯执行全量聚合：基于未排除标记构建候选界限，
// 并校验排序单调性。返回新建的候选界限。
func (s *Service) AggregateCore(ctx context.Context, coreID string) ([]*model.Boundary, error) {
	core, err := s.cores.Get(ctx, coreID)
	if err != nil {
		return nil, err
	}
	if !core.CanAggregate() {
		return nil, fmt.Errorf("%w: core %s status %s disallows aggregation",
			model.ErrInvalidState, core.ID, core.Status)
	}
	agg := aggregate.NewService(
		aggregateMarkerReader{ms: s.markers},
		aggregateBoundaryWriter{bs: s.boundaries},
	)
	bs, err := agg.AggregateCore(ctx, coreID)
	if err != nil {
		return nil, err
	}
	// 聚合后推进到协商阶段（若无界限则保持现状）。
	if len(bs) == 0 {
		return bs, nil
	}
	ordered := append([]*model.Boundary(nil), bs...)
	ordering.SortByDepth(ordered)
	if err := ordering.Validate(ordered); err != nil {
		// 聚合本身不失败：倒置标记已标记为冲突，但界限保留，交由协商解决。
		return bs, nil
	}
	now := nowUTC()
	for _, b := range ordered {
		if err := s.boundaries.UpdateStatus(ctx, b.ID, model.BoundaryStatusNegotiating, now); err != nil {
			return nil, err
		}
	}
	return bs, nil
}

// ListBoundaries 列出冰芯全部候选界限。
func (s *Service) ListBoundaries(ctx context.Context, coreID string) ([]*model.Boundary, error) {
	return s.boundaries.ListByCore(ctx, coreID)
}

// GetBoundary 按 ID 查询候选界限。
func (s *Service) GetBoundary(ctx context.Context, id string) (*model.Boundary, error) {
	return s.boundaries.Get(ctx, id)
}

// FindConflicts 返回冰芯内全部排序倒置对。
func (s *Service) FindConflicts(ctx context.Context, coreID string) ([]ordering.Violation, error) {
	bs, err := s.boundaries.ListByCore(ctx, coreID)
	if err != nil {
		return nil, err
	}
	return ordering.RequireInversions(ordering.FindInversions(bs)), nil
}
