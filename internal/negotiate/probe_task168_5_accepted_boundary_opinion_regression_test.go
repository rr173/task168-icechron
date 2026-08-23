package negotiate

import (
	"context"
	"testing"

	"task168-icechron/internal/model"
)

func TestBug05_AcceptedBoundaryRejectsNewOpinion(t *testing.T) {
	b := &model.Boundary{ID: "b1", CoreID: "c1", Status: model.BoundaryStatusAccepted}
	_, _, svc := newFake(b)
	err := svc.SubmitOpinion(context.Background(), &model.Opinion{BoundaryID: "b1", CoreID: "c1", Researcher: "r", Position: model.PositionSupport, AdoptFrom: 1, AdoptTo: 2, Confidence: model.ConfidenceHigh})
	if err == nil { t.Fatal("accepted boundary accepted a new opinion") }
	if err != model.ErrInvalidState && !containsInvalidState(err) { t.Fatalf("expected invalid state, got %v", err) }
}

func containsInvalidState(err error) bool { return err != nil && len(err.Error()) >= len(model.ErrInvalidState.Error()) && err.Error()[:len(model.ErrInvalidState.Error())] == model.ErrInvalidState.Error() }
