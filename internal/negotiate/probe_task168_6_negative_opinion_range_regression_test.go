package negotiate

import (
	"context"
	"errors"
	"testing"

	"task168-icechron/internal/model"
)

func TestBug06_NegativeAdoptRangeRejected(t *testing.T) {
	b := &model.Boundary{ID: "b1", CoreID: "c1", Status: model.BoundaryStatusNegotiating}
	_, _, svc := newFake(b)
	err := svc.SubmitOpinion(context.Background(), &model.Opinion{BoundaryID: "b1", CoreID: "c1", Researcher: "r", Position: model.PositionSupport, AdoptFrom: -2, AdoptTo: -1, Confidence: model.ConfidenceHigh})
	if err == nil || !errors.Is(err, model.ErrInvalidArgument) { t.Fatalf("expected invalid argument, got %v", err) }
}
