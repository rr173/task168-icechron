package aggregate

import (
	"testing"

	"task168-icechron/internal/model"
)

func mkMarker(id string, lo, hi float64) *model.Marker {
	return &model.Marker{
		ID:       id,
		Interval: model.Interval{Min: lo, Max: hi},
		Type:     model.MarkerTypeTephra,
	}
}

func TestBuildClusters_OverlappingMerge(t *testing.T) {
	// [0,10] [8,20] [25,30] -> 两个簇
	ms := []*model.Marker{mkMarker("a", 0, 10), mkMarker("b", 8, 20), mkMarker("c", 25, 30)}
	clusters := BuildClusters(ms)
	if len(clusters) != 2 {
		t.Fatalf("expected 2 clusters, got %d", len(clusters))
	}
	if clusters[0].Interval.Min != 0 || clusters[0].Interval.Max != 20 {
		t.Errorf("cluster0 = [%v, %v], want [0, 20]", clusters[0].Interval.Min, clusters[0].Interval.Max)
	}
	if len(clusters[0].MarkerIDs) != 2 {
		t.Errorf("cluster0 should have 2 markers, got %d", len(clusters[0].MarkerIDs))
	}
}

func TestBuildClusters_ChainOverlap(t *testing.T) {
	// 链式重叠：[0,10] [5,15] [12,20] -> 单簇 [0,20]
	ms := []*model.Marker{mkMarker("a", 0, 10), mkMarker("b", 5, 15), mkMarker("c", 12, 20)}
	clusters := BuildClusters(ms)
	if len(clusters) != 1 {
		t.Fatalf("expected 1 cluster, got %d", len(clusters))
	}
	if len(clusters[0].MarkerIDs) != 3 {
		t.Errorf("cluster should have 3 markers, got %d", len(clusters[0].MarkerIDs))
	}
}

func TestBuildClusters_Disjoint(t *testing.T) {
	ms := []*model.Marker{mkMarker("a", 0, 5), mkMarker("b", 10, 15)}
	clusters := BuildClusters(ms)
	if len(clusters) != 2 {
		t.Fatalf("expected 2 clusters, got %d", len(clusters))
	}
}

func TestBuildClusters_TouchBoundary(t *testing.T) {
	// [0,10] [10,20] 恰好相接（共享端点）也应并为一簇。
	ms := []*model.Marker{mkMarker("a", 0, 10), mkMarker("b", 10, 20)}
	clusters := BuildClusters(ms)
	if len(clusters) != 1 {
		t.Fatalf("touching intervals should merge, got %d clusters", len(clusters))
	}
}

func TestBuildClusters_UnsortedInput(t *testing.T) {
	ms := []*model.Marker{mkMarker("b", 8, 20), mkMarker("a", 0, 10)}
	clusters := BuildClusters(ms)
	if len(clusters) != 1 {
		t.Fatalf("expected 1 cluster after sorting, got %d", len(clusters))
	}
	if clusters[0].MarkerIDs[0] != "a" {
		t.Errorf("first marker should be sorted to 'a', got %s", clusters[0].MarkerIDs[0])
	}
}
