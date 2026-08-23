// Package aggregate 把互相重叠的实验室标记聚合为候选年代界限。
//
// 聚合算法：
//  1. 取某冰芯全部「未排除」标记，按区间起点排序；
//  2. 用扫描线合并互相重叠的区间，形成连通的聚合簇；
//  3. 每簇生成一条候选界限，置信等级取簇内标记置信的最大值；
//  4. 已有候选界限与新标记重叠时，选择「受影响深度邻域」内重新聚合。
//
// 重启恢复语义：只重算受新增标记影响的深度邻域，而非全量重算，
// 避免破坏已协商/已接受的界限。
package aggregate

import (
	"context"
	"fmt"
	"sort"

	"task168-icechron/internal/model"
)

// MarkerReader 提供聚合所需的标记读取能力（仓储或内存实现）。
type MarkerReader interface {
	// ListUnexcludedByCore 返回某冰芯全部未排除标记，按深度升序。
	ListUnexcludedByCore(ctx context.Context, coreID string) ([]*model.Marker, error)
}

// BoundaryWriter 提供候选界限的持久化能力。
type BoundaryWriter interface {
	Create(ctx context.Context, b *model.Boundary) error
	Update(ctx context.Context, b *model.Boundary) error
	Get(ctx context.Context, id string) (*model.Boundary, error)
}

// Service 是聚合领域的编排服务。
type Service struct {
	markers  MarkerReader
	boundary BoundaryWriter
}

// NewService 构造聚合服务。
func NewService(m MarkerReader, b BoundaryWriter) *Service {
	return &Service{markers: m, boundary: b}
}

// Cluster 是一次聚合产生的候选界限簇。
type Cluster struct {
	Interval   model.Interval
	MarkerIDs  []string
	Confidence model.Confidence
}

// BuildClusters 对标记列表执行区间扫描线聚合，返回有序簇。
//
// 每个标记只会落入一个簇；不相连的区间各自成簇。返回结果按区间
// 起点升序排列，保证后续排序检查的输入有序。
func BuildClusters(ms []*model.Marker) []Cluster {
	type span struct {
		lo, hi     float64
		markerID   string
		markerType string
	}
	spans := make([]span, 0, len(ms))
	for _, m := range ms {
		spans = append(spans, span{
			lo:       m.Interval.Min,
			hi:       m.Interval.Max,
			markerID: m.ID,
			markerType: m.Type,
		})
	}
	sort.Slice(spans, func(i, j int) bool {
		if spans[i].lo == spans[j].lo {
			return spans[i].hi < spans[j].hi
		}
		return spans[i].lo < spans[j].lo
	})

	var clusters []Cluster
	for i := 0; i < len(spans); {
		cur := model.Interval{Min: spans[i].lo, Max: spans[i].hi}
		ids := []string{spans[i].markerID}
		types := map[string]bool{spans[i].markerType: true}
		j := i + 1
		for j < len(spans) && spans[j].lo <= cur.Max {
			// 当前区间与簇相连：并入并扩展簇上界。
			if spans[j].hi > cur.Max {
				cur.Max = spans[j].hi
			}
			ids = append(ids, spans[j].markerID)
			types[spans[j].markerType] = true
			j++
		}
		clusters = append(clusters, Cluster{
			Interval:   cur,
			MarkerIDs:  ids,
			Confidence: confidenceByEvidence(types),
		})
		i = j
	}
	return clusters
}

// confidenceByEvidence 依据簇内证据类型多样性推导置信等级：
// 单一证据类型 -> low；两种 -> medium；三种及以上 -> high。
// 不同实验室/证据类型的相互印证提升置信。
func confidenceByEvidence(types map[string]bool) model.Confidence {
	switch len(types) {
	case 0, 1:
		return model.ConfidenceLow
	case 2:
		return model.ConfidenceMedium
	default:
		return model.ConfidenceHigh
	}
}

// AggregateCore 对冰芯执行全量聚合：删除/重建候选界限。
// 调用方负责在事务中执行；仅允许处于 modeling / negotiating 状态。
func (s *Service) AggregateCore(ctx context.Context, coreID string) ([]*model.Boundary, error) {
	ms, err := s.markers.ListUnexcludedByCore(ctx, coreID)
	if err != nil {
		return nil, fmt.Errorf("list markers: %w", err)
	}
	clusters := BuildClusters(ms)
	var out []*model.Boundary
	for _, c := range clusters {
		b := &model.Boundary{
			ID:                fmt.Sprintf("bnd-%s-%s", coreID, randSuffix()),
			CoreID:            coreID,
			Name:              fmt.Sprintf("Boundary@%.1f-%.1f", c.Interval.Min, c.Interval.Max),
			Interval:          c.Interval,
			SupportingMarkers: c.MarkerIDs,
			Confidence:        c.Confidence,
			Status:            model.BoundaryStatusAggregating,
			CreatedAt:         model.TimeNow(),
			UpdatedAt:         model.TimeNow(),
		}
		if err := s.boundary.Create(ctx, b); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}
