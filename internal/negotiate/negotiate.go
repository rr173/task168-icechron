// Package negotiate 负责候选界限的协商意见与复核解决。
//
// 协商语义：
//  1. 研究者对候选界限提交意见（支持/反对/弃权），意见必须绑定到
//     同一冰芯（禁止跨冰芯意见）；
//  2. 冲突意见并列保留：同一界限上存在互斥立场（支持 vs 反对）且都
//     未解决时，界限保持 negotiating，不允许进入模型；
//  3. 复核者显式解决冲突：对某条意见标记 resolved 并记录复核人；
//     全部冲突解决后界限可接受。
package negotiate

import (
	"context"
	"fmt"

	"task168-icechron/internal/model"
)

// BoundaryOpinionReader 提供协商所需的读取能力。
type BoundaryOpinionReader interface {
	Get(ctx context.Context, id string) (*model.Boundary, error)
	ListByBoundary(ctx context.Context, boundaryID string) ([]*model.Opinion, error)
	UnresolvedCount(ctx context.Context, boundaryID string) (int, error)
}

// OpinionWriter 提供意见与界限的写入能力。
type OpinionWriter interface {
	Create(ctx context.Context, o *model.Opinion) error
	MarkResolved(ctx context.Context, id, by string, at string) error
	UpdateStatus(ctx context.Context, id string, status model.Status, at string) error
}

// Service 是协商领域的编排服务。
type Service struct {
	reader BoundaryOpinionReader
	writer OpinionWriter
}

// NewService 构造协商服务。
func NewService(r BoundaryOpinionReader, w OpinionWriter) *Service {
	return &Service{reader: r, writer: w}
}

// SubmitOpinion 提交一条协商意见。
//
// 约束：
//   - 意见的 CoreID 必须与候选界限所属冰芯一致（禁止跨冰芯）；
//   - 立场必须合法；
//   - 采用范围必须非负且 from <= to；
//   - 置信等级必须合法。
func (s *Service) SubmitOpinion(ctx context.Context, o *model.Opinion) error {
	if !model.PositionValid(o.Position) {
		return fmt.Errorf("%w: invalid position %q", model.ErrInvalidArgument, o.Position)
	}
	if !o.Confidence.Valid() {
		return fmt.Errorf("%w: invalid confidence", model.ErrInvalidArgument)
	}
	if o.AdoptFrom < 0 || o.AdoptTo < 0 || o.AdoptFrom > o.AdoptTo {
		return fmt.Errorf("%w: invalid adopt range [%.2f, %.2f]",
			model.ErrInvalidArgument, o.AdoptFrom, o.AdoptTo)
	}
	b, err := s.reader.Get(ctx, o.BoundaryID)
	if err != nil {
		return err
	}
	if b.CoreID != o.CoreID {
		return model.ErrCrossCore
	}
	if b.Status != model.BoundaryStatusNegotiating && b.Status != model.BoundaryStatusAggregating {
		return fmt.Errorf("%w: boundary %s not open for negotiation (status=%s)",
			model.ErrInvalidState, b.ID, b.Status)
	}
	o.Resolved = false
	o.ResolvedBy = ""
	return s.writer.Create(ctx, o)
}

// HasIrreconcilableConflict 判断界限是否存在未解决的互斥立场。
// 互斥定义：存在一条 support 与一条 oppose 意见均未 resolved。
func (s *Service) HasIrreconcilableConflict(ctx context.Context, boundaryID string) (bool, error) {
	opinions, err := s.reader.ListByBoundary(ctx, boundaryID)
	if err != nil {
		return false, err
	}
	var support, oppose bool
	for _, o := range opinions {
		if o.Resolved {
			continue
		}
		switch o.Position {
		case model.PositionSupport:
			support = true
		case model.PositionOppose:
			oppose = true
		}
	}
	return support && oppose, nil
}

// ResolveOpinion 复核者显式解决一条意见。
// 解决后若界限不再有互斥立场，自动尝试推进界限状态到 accepted。
func (s *Service) ResolveOpinion(ctx context.Context, opinionID, boundaryID, resolver string, at string) error {
	if err := s.writer.MarkResolved(ctx, opinionID, resolver, at); err != nil {
		return err
	}
	conflict, err := s.HasIrreconcilableConflict(ctx, boundaryID)
	if err != nil {
		return err
	}
	if !conflict {
		return s.writer.UpdateStatus(ctx, boundaryID, model.BoundaryStatusAccepted, at)
	}
	return nil
}

// CanAccept 判断界限是否满足进入模型的全部条件：
//   - 状态为 negotiating 或 accepted；
//   - 无未解决互斥立场；
//   - 至少存在一条支持意见。
func (s *Service) CanAccept(ctx context.Context, b *model.Boundary) (bool, error) {
	if b.Status != model.BoundaryStatusNegotiating && b.Status != model.BoundaryStatusAccepted {
		return false, nil
	}
	opinions, err := s.reader.ListByBoundary(ctx, b.ID)
	if err != nil {
		return false, err
	}
	support := false
	for _, o := range opinions {
		if o.Resolved {
			continue
		}
		if o.Position == model.PositionSupport {
			support = true
		}
		if o.Position == model.PositionOppose {
			return false, nil
		}
	}
	return support, nil
}
