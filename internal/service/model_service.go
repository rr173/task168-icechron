package service

import (
	"context"
	"fmt"
	"time"

	"task168-icechron/internal/chrono"
	"task168-icechron/internal/model"
)

// chronoService 构造 chrono 领域服务（组合各仓储适配器）。
func (s *Service) chronoService() *chrono.Service {
	return chrono.NewService(
		chronoReader{bs: s.boundaries, ms: s.markers, models: s.models},
		chronoWriter{models: s.models},
	)
}

// CreateModelDraft 创建模型草稿（冻结快照）。
func (s *Service) CreateModelDraft(ctx context.Context, coreID, name string) (*model.ChronModel, error) {
	return s.chronoService().CreateDraft(ctx, coreID, name)
}

// ListModels 列出冰芯全部模型。
func (s *Service) ListModels(ctx context.Context, coreID string) ([]*model.ChronModel, error) {
	return s.models.ListByCore(ctx, coreID)
}

// GetModel 按 ID 查询模型。
func (s *Service) GetModel(ctx context.Context, id string) (*model.ChronModel, error) {
	return s.models.Get(ctx, id)
}

// SubmitModelReview 提交模型进入同行复核。
func (s *Service) SubmitModelReview(ctx context.Context, modelID string) error {
	return s.chronoService().SubmitReview(ctx, modelID)
}

// PublishModel 发布模型。
func (s *Service) PublishModel(ctx context.Context, modelID, by string) (*model.ChronModel, error) {
	if err := s.chronoService().Publish(ctx, modelID, by); err != nil {
		return nil, err
	}
	return s.models.Get(ctx, modelID)
}

// NewRevision 生成修订候选模型。
func (s *Service) NewRevision(ctx context.Context, coreID string) (*model.ChronModel, error) {
	if err := s.validateRevisionBase(ctx, coreID); err != nil {
		return nil, err
	}
	return s.chronoService().NewRevision(ctx, coreID)
}

func (s *Service) validateRevisionBase(ctx context.Context, coreID string) error {
	latest, err := s.models.LatestByCore(ctx, coreID)
	if err != nil {
		return err
	}
	if latest.Status != model.ModelStatusPublished {
		return fmt.Errorf("%w: latest model %s is %s, expected published", model.ErrNotReady, latest.ID, latest.Status)
	}
	return nil
}

// CompareModels 比较两个模型快照差异。
func (s *Service) CompareModels(ctx context.Context, leftID, rightID string) (*chrono.Diff, error) {
	left, err := s.models.Get(ctx, leftID)
	if err != nil {
		return nil, err
	}
	right, err := s.models.Get(ctx, rightID)
	if err != nil {
		return nil, err
	}
	return chrono.Compare(left, right), nil
}

// nowUTC 返回当前 UTC 时间。
func nowUTC() string { return time.Now().UTC().Format("2006-01-02T15:04:05.999999999Z07:00") }
