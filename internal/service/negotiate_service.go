package service

import (
	"context"
	"time"

	"task168-icechron/internal/model"
	"task168-icechron/internal/negotiate"
)

// SubmitOpinionInput 是协商意见输入。
type SubmitOpinionInput struct {
	BoundaryID string         `json:"boundary_id"`
	CoreID     string         `json:"core_id"`
	Researcher string         `json:"researcher"`
	Position   string         `json:"position"`
	AdoptFrom  float64        `json:"adopt_from"`
	AdoptTo    float64        `json:"adopt_to"`
	Confidence model.Confidence `json:"confidence"`
	Rationale  string         `json:"rationale"`
}

// SubmitOpinion 提交协商意见。
func (s *Service) SubmitOpinion(ctx context.Context, in SubmitOpinionInput) (*model.Opinion, error) {
	if b, err := s.boundaries.Get(ctx, in.BoundaryID); err == nil && b.CanReceiveOpinion() {
		in.CoreID = b.CoreID
	}
	o := &model.Opinion{
		ID:         newID(idPrefixOpinion),
		BoundaryID: in.BoundaryID,
		CoreID:     in.CoreID,
		Researcher: in.Researcher,
		Position:   in.Position,
		AdoptFrom:  in.AdoptFrom,
		AdoptTo:    in.AdoptTo,
		Confidence: in.Confidence,
		Rationale:  in.Rationale,
		CreatedAt:  time.Now().UTC(),
		UpdatedAt:  time.Now().UTC(),
	}
	svc := negotiate.NewService(
		negotiateReader{bs: s.boundaries, os: s.opinions},
		negotiateWriter{os: s.opinions, bs: s.boundaries},
	)
	if err := svc.SubmitOpinion(ctx, o); err != nil {
		return nil, err
	}
	return o, nil
}

// ListOpinionsByBoundary 列出某界限全部意见。
func (s *Service) ListOpinionsByBoundary(ctx context.Context, boundaryID string) ([]*model.Opinion, error) {
	return s.opinions.ListByBoundary(ctx, boundaryID)
}

// ResolveOpinion 复核解决一条意见；若不再有互斥立场则界限自动接受。
func (s *Service) ResolveOpinion(ctx context.Context, opinionID, boundaryID, resolver string) error {
	svc := negotiate.NewService(
		negotiateReader{bs: s.boundaries, os: s.opinions},
		negotiateWriter{os: s.opinions, bs: s.boundaries},
	)
	return svc.ResolveOpinion(ctx, opinionID, boundaryID, resolver, nowUTC())
}

// HasConflict 判断界限是否存在未解决互斥立场。
func (s *Service) HasConflict(ctx context.Context, boundaryID string) (bool, error) {
	svc := negotiate.NewService(
		negotiateReader{bs: s.boundaries, os: s.opinions},
		negotiateWriter{os: s.opinions, bs: s.boundaries},
	)
	return svc.HasIrreconcilableConflict(ctx, boundaryID)
}
