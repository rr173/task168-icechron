// Package httpapi 提供基于标准库 net/http 的 JSON API。
//
// 路由统一以 /api 前缀，按资源分组：
//
//	/api/cores/*           冰芯 CRUD 与状态机
//	/api/cores/{id}/markers 标记提交与查询
//	/api/markers/*         标记详情与核验
//	/api/cores/{id}/boundaries 候选界限
//	/api/boundaries/*      界限详情、协商意见、复核
//	/api/cores/{id}/models 模型
//	/api/models/*          模型详情、复核、发布、差异
//	/api/stats             全局统计
//
// 所有响应统一为 JSON；错误通过 writeError 映射为 4xx/5xx。
package httpapi

import (
	"encoding/json"
	"net/http"
)

// Server 是 HTTP 处理器。
type Server struct {
	svc    Service
	mux    *http.ServeMux
	logger Logger
}

// Logger 是日志抽象。
type Logger interface {
	Printf(format string, args ...any)
}

// NewServer 构造 HTTP 服务器。
func NewServer(svc Service, logger Logger) *Server {
	s := &Server{svc: svc, logger: logger, mux: http.NewServeMux()}
	s.routes()
	return s
}

// Handler 返回可挂载的 http.Handler。
func (s *Server) Handler() http.Handler { return s.mux }

// writeJSON 写 JSON 响应。
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError 写错误响应 {error: "..."}。
func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// writeOK 写 200 响应。
func writeOK(w http.ResponseWriter, v any) { writeJSON(w, http.StatusOK, v) }

// writeCreated 写 201 响应。
func writeCreated(w http.ResponseWriter, v any) { writeJSON(w, http.StatusCreated, v) }
