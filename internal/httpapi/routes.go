package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"task168-icechron/internal/model"
	"task168-icechron/internal/ordering"
)

// routes 注册全部路由。
func (s *Server) routes() {
	// 冰芯
	s.mux.HandleFunc("POST /api/cores", s.handleCreateCore)
	s.mux.HandleFunc("GET /api/cores", s.handleListCores)
	s.mux.HandleFunc("GET /api/cores/{id}", s.handleGetCore)
	s.mux.HandleFunc("PATCH /api/cores/{id}/status", s.handleTransitionCore)
	s.mux.HandleFunc("GET /api/cores/{id}/stats", s.handleCoreStats)

	// 标记
	s.mux.HandleFunc("POST /api/cores/{id}/markers", s.handleSubmitMarker)
	s.mux.HandleFunc("GET /api/cores/{id}/markers", s.handleListMarkers)
	s.mux.HandleFunc("GET /api/markers/{id}", s.handleGetMarker)
	s.mux.HandleFunc("PATCH /api/markers/{id}/status", s.handleTransitionMarker)

	// 聚合与候选界限
	s.mux.HandleFunc("POST /api/cores/{id}/aggregate", s.handleAggregateCore)
	s.mux.HandleFunc("GET /api/cores/{id}/boundaries", s.handleListBoundaries)
	s.mux.HandleFunc("GET /api/cores/{id}/conflicts", s.handleFindConflicts)
	s.mux.HandleFunc("GET /api/boundaries/{id}", s.handleGetBoundary)

	// 协商
	s.mux.HandleFunc("POST /api/boundaries/{id}/opinions", s.handleSubmitOpinion)
	s.mux.HandleFunc("GET /api/boundaries/{id}/opinions", s.handleListOpinions)
	s.mux.HandleFunc("POST /api/boundaries/{id}/resolve", s.handleResolveOpinion)

	// 模型
	s.mux.HandleFunc("POST /api/cores/{id}/models", s.handleCreateModel)
	s.mux.HandleFunc("GET /api/cores/{id}/models", s.handleListModels)
	s.mux.HandleFunc("GET /api/models/{id}", s.handleGetModel)
	s.mux.HandleFunc("POST /api/models/{id}/submit-review", s.handleSubmitReview)
	s.mux.HandleFunc("POST /api/models/{id}/publish", s.handlePublishModel)
	s.mux.HandleFunc("POST /api/cores/{id}/revision", s.handleNewRevision)
	s.mux.HandleFunc("GET /api/models/{left}/diff/{right}", s.handleCompareModels)

	// 健康与统计
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/stats", s.handleGlobalStats)
}

// decodeBody 解析 JSON 请求体到 v。
func decodeBody(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// statusFor 把领域错误映射为 HTTP 状态码。
func statusFor(err error) int {
	switch {
	case errors.Is(err, model.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, model.ErrInvalidArgument):
		return http.StatusBadRequest
	case errors.Is(err, model.ErrInvalidState):
		return http.StatusConflict
	case errors.Is(err, model.ErrCrossCore):
		return http.StatusBadRequest
	case errors.Is(err, model.ErrDuplicate):
		return http.StatusConflict
	case errors.Is(err, model.ErrNotReady):
		return http.StatusPreconditionFailed
	case errors.Is(err, model.ErrConflict):
		return http.StatusConflict
	case ordering.IsDiscontinuous(err):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

// handleError 写错误响应并记录日志。
func (s *Server) handleError(w http.ResponseWriter, r *http.Request, err error) {
	if s.logger != nil {
		s.logger.Printf("http %s %s -> %v", r.Method, r.URL.Path, err)
	}
	msg := err.Error()
	if statusFor(err) == http.StatusInternalServerError {
		msg = "internal server error"
	}
	writeError(w, statusFor(err), msg)
}

// pathID 提取路径参数（Go 1.22+ 模式）。
func pathID(r *http.Request, key string) string {
	v := r.PathValue(key)
	return strings.TrimSpace(v)
}

// handleHealth 健康检查。
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeOK(w, map[string]string{"status": "ok", "service": "task168-icechron"})
}
