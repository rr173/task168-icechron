package httpapi

import (
	"net/http"

	"task168-icechron/internal/service"
)

// handleSubmitMarker 提交标记（幂等）。
func (s *Server) handleSubmitMarker(w http.ResponseWriter, r *http.Request) {
	coreID := pathID(r, "id")
	var in service.SubmitMarkerInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body: "+err.Error())
		return
	}
	in.CoreID = coreID
	m, dup, err := s.svc.SubmitMarker(r.Context(), in)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	if dup {
		writeOK(w, map[string]any{"marker": m, "duplicate": true})
		return
	}
	writeCreated(w, map[string]any{"marker": m, "duplicate": false})
}

// handleListMarkers 列出冰芯标记。
func (s *Server) handleListMarkers(w http.ResponseWriter, r *http.Request) {
	coreID := pathID(r, "id")
	markers, err := s.svc.ListMarkers(r.Context(), coreID)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	writeOK(w, map[string]any{"items": markers, "count": len(markers)})
}

// handleGetMarker 查询标记详情。
func (s *Server) handleGetMarker(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	m, err := s.svc.GetMarker(r.Context(), id)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	writeOK(w, m)
}

// handleTransitionMarker 变更标记状态（核验/排除）。
func (s *Server) handleTransitionMarker(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	var body struct {
		Status string `json:"status"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body: "+err.Error())
		return
	}
	m, err := s.svc.TransitionMarker(r.Context(), id, body.Status)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	writeOK(w, m)
}
