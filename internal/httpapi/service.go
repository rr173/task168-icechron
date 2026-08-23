package httpapi

import (
	"context"

	"task168-icechron/internal/chrono"
	"task168-icechron/internal/model"
	"task168-icechron/internal/ordering"
	"task168-icechron/internal/service"
)

// Service 是 HTTP 层对应用服务的完整依赖接口。
// 直接复用 service 包的类型，保证 main 注入的 *service.Service 天然满足。
type Service interface {
	// 冰芯
	CreateCore(ctx context.Context, in service.CreateCoreInput) (*model.IceCore, error)
	GetCore(ctx context.Context, id string) (*model.IceCore, error)
	ListCores(ctx context.Context) ([]*model.IceCore, error)
	TransitionCore(ctx context.Context, id string, next model.Status) (*model.IceCore, error)
	GetCoreStats(ctx context.Context, coreID string) (*service.CoreStats, error)

	// 标记
	SubmitMarker(ctx context.Context, in service.SubmitMarkerInput) (*model.Marker, bool, error)
	GetMarker(ctx context.Context, id string) (*model.Marker, error)
	ListMarkers(ctx context.Context, coreID string) ([]*model.Marker, error)
	TransitionMarker(ctx context.Context, id string, next model.Status) (*model.Marker, error)

	// 候选界限与聚合
	AggregateCore(ctx context.Context, coreID string) ([]*model.Boundary, error)
	ListBoundaries(ctx context.Context, coreID string) ([]*model.Boundary, error)
	GetBoundary(ctx context.Context, id string) (*model.Boundary, error)
	FindConflicts(ctx context.Context, coreID string) ([]ordering.Violation, error)

	// 协商
	SubmitOpinion(ctx context.Context, in service.SubmitOpinionInput) (*model.Opinion, error)
	ListOpinionsByBoundary(ctx context.Context, boundaryID string) ([]*model.Opinion, error)
	ResolveOpinion(ctx context.Context, opinionID, boundaryID, resolver string) error
	HasConflict(ctx context.Context, boundaryID string) (bool, error)

	// 模型
	CreateModelDraft(ctx context.Context, coreID, name string) (*model.ChronModel, error)
	ListModels(ctx context.Context, coreID string) ([]*model.ChronModel, error)
	GetModel(ctx context.Context, id string) (*model.ChronModel, error)
	SubmitModelReview(ctx context.Context, modelID string) error
	PublishModel(ctx context.Context, modelID, by string) (*model.ChronModel, error)
	NewRevision(ctx context.Context, coreID string) (*model.ChronModel, error)
	CompareModels(ctx context.Context, leftID, rightID string) (*chrono.Diff, error)
}
