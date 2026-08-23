package chrono

import (
	"context"
	"errors"
	"testing"

	"task168-icechron/internal/model"
)

// fakeReader 是测试用模型读取仓储。
type fakeReader struct {
	accepted []*model.Boundary
	epoch    string
	latest   *model.ChronModel
}

func (f *fakeReader) ListAccepted(_ context.Context, _ string) ([]*model.Boundary, error) {
	return f.accepted, nil
}
func (f *fakeReader) MarkerEpoch(_ context.Context, _ string) (string, error) { return f.epoch, nil }
func (f *fakeReader) LatestByCore(_ context.Context, _ string) (*model.ChronModel, error) {
	if f.latest == nil {
		return nil, model.ErrNotFound
	}
	return f.latest, nil
}

// fakeWriter 是测试用模型写入仓储。
type fakeWriter struct {
	models   map[string]*model.ChronModel
	versions map[string]int
	order    []*model.ChronModel
}

func (f *fakeWriter) Create(_ context.Context, m *model.ChronModel) error {
	f.models[m.ID] = m
	f.order = append(f.order, m)
	return nil
}
func (f *fakeWriter) Update(_ context.Context, m *model.ChronModel) error {
	f.models[m.ID] = m
	return nil
}
func (f *fakeWriter) Get(_ context.Context, id string) (*model.ChronModel, error) {
	if m, ok := f.models[id]; ok {
		return m, nil
	}
	return nil, model.ErrNotFound
}
func (f *fakeWriter) ListByCore(_ context.Context, _ string) ([]*model.ChronModel, error) {
	return f.order, nil
}
func (f *fakeWriter) NextVersion(_ context.Context, _ string) (int, error) {
	f.versions["v"]++
	return f.versions["v"], nil
}

func newFake(accepted []*model.Boundary, epoch string) (*fakeReader, *fakeWriter, *Service) {
	r := &fakeReader{accepted: accepted, epoch: epoch}
	w := &fakeWriter{models: map[string]*model.ChronModel{}, versions: map[string]int{}}
	return r, w, NewService(r, w)
}

func TestCreateDraft(t *testing.T) {
	bs := []*model.Boundary{
		{ID: "b1", Interval: model.Interval{Min: 0, Max: 10}},
		{ID: "b2", Interval: model.Interval{Min: 20, Max: 30}},
	}
	r, w, svc := newFake(bs, "epoch-abc")
	m, err := svc.CreateDraft(context.Background(), "c1", "v1")
	if err != nil {
		t.Fatalf("create draft: %v", err)
	}
	if m.Status != model.ModelStatusDraft {
		t.Errorf("status = %s, want draft", m.Status)
	}
	if m.Version != 1 {
		t.Errorf("version = %d, want 1", m.Version)
	}
	if len(m.BoundaryIDs) != 2 || m.BoundaryIDs[0] != "b1" {
		t.Errorf("boundary ids wrong: %v", m.BoundaryIDs)
	}
	if m.MarkerEpoch != "epoch-abc" {
		t.Errorf("epoch = %s", m.MarkerEpoch)
	}
	_ = r
	_ = w
}

func TestCreateDraft_NoAccepted(t *testing.T) {
	_, _, svc := newFake(nil, "e")
	_, err := svc.CreateDraft(context.Background(), "c1", "v1")
	if !errors.Is(err, model.ErrNotReady) {
		t.Fatalf("expected not-ready, got %v", err)
	}
}

func TestPublish_RequiresPeerReview(t *testing.T) {
	r, w, svc := newFake([]*model.Boundary{{ID: "b1"}}, "e")
	m, err := svc.CreateDraft(context.Background(), "c1", "v1")
	if err != nil {
		t.Fatal(err)
	}
	// 未复核直接发布应失败。
	if err := svc.Publish(context.Background(), m.ID, "user"); !errors.Is(err, model.ErrNotReady) {
		t.Fatalf("expected not-ready, got %v", err)
	}
	// 复核后发布成功。
	if err := svc.SubmitReview(context.Background(), m.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Publish(context.Background(), m.ID, "Reviewer"); err != nil {
		t.Fatalf("publish: %v", err)
	}
	pub := w.models[m.ID]
	if pub.Status != model.ModelStatusPublished || pub.PublishedBy != "Reviewer" {
		t.Errorf("publish state wrong: %+v", pub)
	}
	_ = r
}

func TestNewRevision(t *testing.T) {
	r, w, svc := newFake([]*model.Boundary{{ID: "b1"}}, "epoch-old")
	base, err := svc.CreateDraft(context.Background(), "c1", "v1")
	if err != nil {
		t.Fatal(err)
	}
	r.latest = w.models[base.ID] // 最新模型是草稿（未发布）
	// 未发布不可生成修订。
	if _, err := svc.NewRevision(context.Background(), "c1"); !errors.Is(err, model.ErrNotReady) {
		t.Fatalf("expected not-ready for unpublished, got %v", err)
	}
	// 发布后可生成修订。
	if err := svc.SubmitReview(context.Background(), base.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Publish(context.Background(), base.ID, "Reviewer"); err != nil {
		t.Fatal(err)
	}
	r.latest = w.models[base.ID]
	r.epoch = "epoch-new"
	rev, err := svc.NewRevision(context.Background(), "c1")
	if err != nil {
		t.Fatalf("new revision: %v", err)
	}
	if rev.Status != model.ModelStatusRevision {
		t.Errorf("status = %s, want revision", rev.Status)
	}
	if rev.MarkerEpoch != "epoch-new" {
		t.Errorf("revision should capture new epoch, got %s", rev.MarkerEpoch)
	}
}

// TestNewRevision_RevisionNotABaseline 锁定修订基线状态约束：
// 最新模型已处于 revision（尚未发布新基线）时，不可再次派生修订，
// 必须返回 ErrNotReady，防止在未发布新基线前无限链式生成修订候选。
func TestNewRevision_RevisionNotABaseline(t *testing.T) {
	r, w, svc := newFake([]*model.Boundary{{ID: "b1"}}, "epoch-old")
	base, err := svc.CreateDraft(context.Background(), "c1", "v1")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SubmitReview(context.Background(), base.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Publish(context.Background(), base.ID, "Reviewer"); err != nil {
		t.Fatal(err)
	}
	// 第一次修订：以已发布模型为基线，成功生成 revision 候选。
	r.latest = w.models[base.ID]
	rev, err := svc.NewRevision(context.Background(), "c1")
	if err != nil {
		t.Fatalf("first revision: %v", err)
	}
	// 最新模型现为 revision 状态；再次派生应被拒绝。
	r.latest = rev
	if _, err := svc.NewRevision(context.Background(), "c1"); !errors.Is(err, model.ErrNotReady) {
		t.Fatalf("expected not-ready for revision baseline, got %v", err)
	}
	// 确认未生成多余修订候选（版本号不应自增）。
	if got := len(w.order); got != 2 {
		t.Errorf("model count = %d, want 2 (one published + one revision)", got)
	}
}

func TestCompare(t *testing.T) {
	a := &model.ChronModel{ID: "m1", MarkerEpoch: "e1",
		BoundaryIDs: []string{"b1", "b2", "b3"}}
	b := &model.ChronModel{ID: "m2", MarkerEpoch: "e2",
		BoundaryIDs: []string{"b1", "b3", "b4"}}
	d := Compare(a, b)
	if !d.EpochChanged {
		t.Error("epoch should be marked changed")
	}
	if len(d.Added) != 1 || d.Added[0] != "b4" {
		t.Errorf("added = %v, want [b4]", d.Added)
	}
	if len(d.Removed) != 1 || d.Removed[0] != "b2" {
		t.Errorf("removed = %v, want [b2]", d.Removed)
	}
	if d.Reordered {
		t.Error("b1,b3 在两侧顺序一致，reordered 应为 false")
	}
	// 顺序变化：a: b1,b2  b: b2,b1
	c1 := &model.ChronModel{ID: "x", BoundaryIDs: []string{"b1", "b2"}}
	c2 := &model.ChronModel{ID: "y", BoundaryIDs: []string{"b2", "b1"}}
	d2 := Compare(c1, c2)
	if !d2.Reordered {
		t.Error("reversed common order should be flagged")
	}
}
