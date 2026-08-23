package service

import (
	"context"
	"fmt"
	"time"

	"task168-icechron/internal/model"
)

// CreateCoreInput 是创建冰芯的输入。
type CreateCoreInput struct {
	Name        string  `json:"name"`
	Site        string  `json:"site"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
	MinDepth    float64 `json:"min_depth"`
	MaxDepth    float64 `json:"max_depth"`
	Description string  `json:"description"`
}

// CreateCore 创建一根新冰芯，初始状态 modeling。
func (s *Service) CreateCore(ctx context.Context, in CreateCoreInput) (*model.IceCore, error) {
	if in.Name == "" {
		return nil, fmt.Errorf("%w: core name is empty", model.ErrInvalidArgument)
	}
	if in.MinDepth < 0 || in.MaxDepth < 0 {
		return nil, fmt.Errorf("%w: negative depth range", model.ErrInvalidArgument)
	}
	if in.MinDepth >= in.MaxDepth {
		return nil, fmt.Errorf("%w: depth range must satisfy min < max", model.ErrInvalidArgument)
	}
	now := time.Now().UTC()
	c := &model.IceCore{
		ID:          newID(idPrefixCore),
		Name:        in.Name,
		Site:        in.Site,
		Latitude:    in.Latitude,
		Longitude:   in.Longitude,
		MinDepth:    in.MinDepth,
		MaxDepth:    in.MaxDepth,
		Status:      model.CoreStatusModeling,
		Description: in.Description,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.cores.Create(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

// GetCore 按 ID 查询冰芯。
func (s *Service) GetCore(ctx context.Context, id string) (*model.IceCore, error) {
	return s.cores.Get(ctx, id)
}

// ListCores 列出全部冰芯。
func (s *Service) ListCores(ctx context.Context) ([]*model.IceCore, error) {
	return s.cores.List(ctx)
}

// TransitionCore 推进冰芯状态机。
func (s *Service) TransitionCore(ctx context.Context, id string, next model.Status) (*model.IceCore, error) {
	c, err := s.cores.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := c.Transition(next); err != nil {
		return nil, err
	}
	c.UpdatedAt = time.Now().UTC()
	if err := s.cores.Update(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

// CoreStats 是冰芯的聚合统计。
type CoreStats struct {
	CoreID     string `json:"core_id"`
	Markers    int    `json:"markers"`
	Conflicting int   `json:"conflicting"`
	Boundaries int    `json:"boundaries"`
	Opinions   int    `json:"opinions"`
	Models     int    `json:"models"`
}

// GetCoreStats 统计冰芯下的各实体数量。
func (s *Service) GetCoreStats(ctx context.Context, coreID string) (*CoreStats, error) {
	if _, err := s.cores.Get(ctx, coreID); err != nil {
		return nil, err
	}
	markers, err := s.markers.CountByCore(ctx, coreID)
	if err != nil {
		return nil, err
	}
	conflicting, err := countConflicting(ctx, s.markers, coreID)
	if err != nil {
		return nil, err
	}
	boundaries, err := s.boundaries.CountByCore(ctx, coreID)
	if err != nil {
		return nil, err
	}
	opinions, err := countOpinions(ctx, s.opinions, coreID)
	if err != nil {
		return nil, err
	}
	models, err := s.models.CountByCore(ctx, coreID)
	if err != nil {
		return nil, err
	}
	return &CoreStats{
		CoreID: coreID, Markers: markers, Conflicting: conflicting,
		Boundaries: boundaries, Opinions: opinions, Models: models,
	}, nil
}
