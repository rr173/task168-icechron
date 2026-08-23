package chrono

import (
	"context"
	"errors"
	"testing"

	"task168-icechron/internal/model"
)

func TestBug03_DraftCannotPublishWithoutReview(t *testing.T) {
	r, w, svc := newFake([]*model.Boundary{{ID: "b1"}}, "epoch")
	m, err := svc.CreateDraft(context.Background(), "c1", "draft")
	if err != nil { t.Fatal(err) }
	if err = svc.Publish(context.Background(), m.ID, "reviewer"); !errors.Is(err, model.ErrNotReady) {
		t.Fatalf("expected peer-review gate, got %v", err)
	}
	_ = r
	_ = w
}
