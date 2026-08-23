package service

import (
	"context"
	"fmt"

	"task168-icechron/internal/marker"
	"task168-icechron/internal/model"
)

// SubmitMarkerInput 是标记提交输入。
type SubmitMarkerInput struct {
	CoreID   string        `json:"core_id"`
	Source   string        `json:"source"`
	Type     string        `json:"type"`
	Depth    float64       `json:"depth"`
	Interval model.Interval `json:"interval"`
	Note     string        `json:"note"`
}

// SubmitMarker 提交一个标记；同来源+同类型+同内容哈希的标记幂等返回已有实体。
// 冰芯必须允许新增标记（modeling/negotiating）。
func (s *Service) SubmitMarker(ctx context.Context, in SubmitMarkerInput) (*model.Marker, bool, error) {
	core, err := s.cores.Get(ctx, in.CoreID)
	if err != nil {
		return nil, false, err
	}
	if !core.CanAddMarker() {
		return nil, false, fmt.Errorf("%w: core %s status %s disallows markers",
			model.ErrInvalidState, core.ID, core.Status)
	}
	m := &model.Marker{
		CoreID:   in.CoreID,
		Source:   in.Source,
		Type:     in.Type,
		Depth:    in.Depth,
		Interval: in.Interval,
		Note:     in.Note,
	}
	mSvc := marker.NewService()
	if err := mSvc.Validate(m); err != nil {
		return nil, false, err
	}
	if !m.InRange(core) {
		return nil, false, fmt.Errorf("%w: marker depth/interval outside core scale [%.2f, %.2f]",
			model.ErrInvalidArgument, core.MinDepth, core.MaxDepth)
	}
	if err := mSvc.Normalize(m); err != nil {
		return nil, false, err
	}
	m.ContentHash = marker.ContentHash(m.Source, m.Type, m.Depth, m.Interval, m.Note, m.CoreID)
	// 幂等检查：已有同键标记直接返回。
	existing, err := s.markers.GetByKey(ctx, m.Source, m.Type, m.ContentHash)
	if err == nil {
		return existing, true, nil
	}
	m.ID = newID(idPrefixMarker)
	m.Status = model.MarkerStatusPending
	created := m.CreatedAt
	_ = created
	if err := s.markers.Create(ctx, m); err != nil {
		if err == model.ErrDuplicate {
			existing, gerr := s.markers.GetByKey(ctx, m.Source, m.Type, m.ContentHash)
			if gerr != nil {
				return nil, false, gerr
			}
			return existing, true, nil
		}
		return nil, false, err
	}
	return m, false, nil
}

// GetMarker 按 ID 查询标记。
func (s *Service) GetMarker(ctx context.Context, id string) (*model.Marker, error) {
	return s.markers.Get(ctx, id)
}

// ListMarkers 列出冰芯全部标记（深度升序）。
func (s *Service) ListMarkers(ctx context.Context, coreID string) ([]*model.Marker, error) {
	return s.markers.ListByCore(ctx, coreID)
}

// TransitionMarker 推进标记状态机（核验为 supporting / conflicting / excluded）。
func (s *Service) TransitionMarker(ctx context.Context, id string, next model.Status) (*model.Marker, error) {
	m, err := s.markers.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := m.Transition(next); err != nil {
		return nil, err
	}
	if err := s.markers.Update(ctx, m); err != nil {
		return nil, err
	}
	return m, nil
}
