// Package service 是应用编排层：组合仓储与领域服务，
// 对外暴露完整的业务操作，并维护跨实体的业务不变量。
package service

import (
	"fmt"
	"time"

	"task168-icechron/internal/model"

	"task168-icechron/internal/store"
)

// Service 是应用服务门面。
type Service struct {
	store     *store.Store
	cores     *store.CoreStore
	markers   *store.MarkerStore
	boundaries *store.BoundaryStore
	opinions  *store.OpinionStore
	models    *store.ModelStore
}

// New 构造应用服务。
func New(st *store.Store) *Service {
	return &Service{
		store:      st,
		cores:      store.NewCoreStore(st),
		markers:    store.NewMarkerStore(st),
		boundaries: store.NewBoundaryStore(st),
		opinions:   store.NewOpinionStore(st),
		models:     store.NewModelStore(st),
	}
}

// Store 返回底层仓储门面（供 HTTP 层做统计等只读操作）。
func (s *Service) Store() *store.Store { return s.store }

func (s *Service) canSubmitMarkerCore(c *model.IceCore) bool {
	// 已发布快照不可变：published / archived 冰芯拒绝新增标记，
	// 新证据只能经 NewRevision 产生修订候选。
	return c.CanAddMarker()
}

// idPrefix 是实体 ID 前缀表。
const (
	idPrefixCore     = "core"
	idPrefixMarker   = "mk"
	idPrefixBoundary = "bnd"
	idPrefixOpinion  = "opn"
)

// newID 生成带前缀的实体 ID。
func newID(prefix string) string {
	return fmt.Sprintf("%s-%d-%06x", prefix, time.Now().UnixNano()/1e6, randUint())
}

// randUint 生成随机 uint（实现见 util.go）。
func randUint() uint32 { return randomUint32() }
