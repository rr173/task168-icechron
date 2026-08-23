package service

import (
	"context"

	"task168-icechron/internal/model"
	"task168-icechron/internal/store"
)

// countConflicting 统计冰芯内冲突标记数。
func countConflicting(ctx context.Context, ms *store.MarkerStore, coreID string) (int, error) {
	list, err := ms.ListConflicting(ctx, coreID)
	if err != nil {
		return 0, err
	}
	return len(list), nil
}

// countOpinions 统计冰芯内意见数。
func countOpinions(ctx context.Context, os *store.OpinionStore, coreID string) (int, error) {
	list, err := os.ListByCore(ctx, coreID)
	if err != nil {
		return 0, err
	}
	return len(list), nil
}

var _ = model.MarkerStatusConflicting // 保持 model 依赖可见
