package httpapi

import (
	"net/http"

	"task168-icechron/internal/service"
)

// handleCreateCore 创建冰芯。
func (s *Server) handleCreateCore(w http.ResponseWriter, r *http.Request) {
	var in service.CreateCoreInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body: "+err.Error())
		return
	}
	core, err := s.svc.CreateCore(r.Context(), in)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	writeCreated(w, core)
}

// handleListCores 列出全部冰芯。
func (s *Server) handleListCores(w http.ResponseWriter, r *http.Request) {
	cores, err := s.svc.ListCores(r.Context())
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	writeOK(w, map[string]any{"items": cores, "count": len(cores)})
}

// handleGetCore 查询冰芯详情。
func (s *Server) handleGetCore(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	core, err := s.svc.GetCore(r.Context(), id)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	writeOK(w, core)
}

// handleTransitionCore 变更冰芯状态。
func (s *Server) handleTransitionCore(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	var body struct {
		Status string `json:"status"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body: "+err.Error())
		return
	}
	core, err := s.svc.TransitionCore(r.Context(), id, body.Status)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	writeOK(w, core)
}

// handleCoreStats 统计冰芯各实体数量。
func (s *Server) handleCoreStats(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	stats, err := s.svc.GetCoreStats(r.Context(), id)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	writeOK(w, stats)
}

// handleGlobalStats 全局统计。
func (s *Server) handleGlobalStats(w http.ResponseWriter, r *http.Request) {
	cores, err := s.svc.ListCores(r.Context())
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	type coreStat struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Status    string `json:"status"`
		Markers   int    `json:"markers"`
		Boundaries int   `json:"boundaries"`
	}
	out := make([]coreStat, 0, len(cores))
	totalMarkers := 0
	totalBoundaries := 0
	for _, c := range cores {
		ms, err := s.svc.ListMarkers(r.Context(), c.ID)
		if err != nil {
			s.handleError(w, r, err)
			return
		}
		bs, err := s.svc.ListBoundaries(r.Context(), c.ID)
		if err != nil {
			s.handleError(w, r, err)
			return
		}
		totalMarkers += len(ms)
		totalBoundaries += len(bs)
		out = append(out, coreStat{
			ID: c.ID, Name: c.Name, Status: c.Status,
			Markers: len(ms), Boundaries: len(bs),
		})
	}
	writeOK(w, map[string]any{
		"cores": out, "core_count": len(cores),
		"total_markers": totalMarkers, "total_boundaries": totalBoundaries,
	})
}
