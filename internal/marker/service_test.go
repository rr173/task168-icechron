package marker

import (
	"testing"

	"task168-icechron/internal/model"
)

func TestValidate(t *testing.T) {
	svc := NewService()
	base := model.Marker{
		Source: "Lab-A", Type: model.MarkerTypeTephra,
		Depth: 100, Interval: model.Interval{Min: 95, Max: 105},
	}
	if err := svc.Validate(&base); err != nil {
		t.Fatalf("valid marker rejected: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(m *model.Marker)
	}{
		{"empty source", func(m *model.Marker) { m.Source = " " }},
		{"bad type", func(m *model.Marker) { m.Type = "mystery" }},
		{"negative depth", func(m *model.Marker) { m.Depth = -1 }},
		{"negative interval", func(m *model.Marker) { m.Interval = model.Interval{Min: -5, Max: 5} }},
		{"inverted interval", func(m *model.Marker) { m.Interval = model.Interval{Min: 110, Max: 90} }},
		{"center outside interval", func(m *model.Marker) { m.Interval = model.Interval{Min: 200, Max: 300} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := base
			tc.mutate(&m)
			if err := svc.Validate(&m); err == nil {
				t.Error("expected validation error")
			}
		})
	}
}

func TestContentHashDeterministic(t *testing.T) {
	iv := model.Interval{Min: 10, Max: 20}
	h1 := ContentHash("Lab-A", model.MarkerTypeTephra, 15, iv, "note", "core-1")
	h2 := ContentHash("Lab-A", model.MarkerTypeTephra, 15, iv, "note", "core-1")
	if h1 != h2 {
		t.Error("hash must be deterministic")
	}
	h3 := ContentHash("Lab-A", model.MarkerTypeTephra, 15.001, iv, "note", "core-1")
	if h1 == h3 {
		t.Error("different depth must produce different hash")
	}
	h4 := ContentHash("Lab-B", model.MarkerTypeTephra, 15, iv, "note", "core-1")
	if h1 == h4 {
		t.Error("different source must produce different hash")
	}
	// 不同证据类型即使深度/区间/备注/冰芯完全一致，也不应共享哈希。
	h5 := ContentHash("Lab-A", model.MarkerTypeIsotope, 15, iv, "note", "core-1")
	if h1 == h5 {
		t.Error("different type must produce different hash")
	}
}

func TestNormalize(t *testing.T) {
	svc := NewService()
	m := &model.Marker{CoreID: "c1", Source: "Lab", Type: model.MarkerTypeIsotope,
		Depth: 5, Interval: model.Interval{Min: 4, Max: 6}}
	if err := svc.Normalize(m); err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if m.ContentHash == "" {
		t.Error("content hash should be set")
	}
	if m.Status != model.MarkerStatusPending {
		t.Errorf("initial status = %s, want pending", m.Status)
	}
}

func TestClassify(t *testing.T) {
	svc := NewService()
	m := &model.Marker{ID: "m1", Status: model.MarkerStatusPending}
	if got := svc.Classify(m, true, false); got != model.MarkerStatusSupporting {
		t.Errorf("inside boundary -> %s, want supporting", got)
	}
	if got := svc.Classify(m, false, true); got != model.MarkerStatusConflicting {
		t.Errorf("conflicting -> %s, want conflicting", got)
	}
	if got := svc.Classify(m, false, false); got != model.MarkerStatusPending {
		t.Errorf("else -> %s, want pending", got)
	}
}
