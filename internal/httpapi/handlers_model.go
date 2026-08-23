package httpapi

import (
	"net/http"
)

// handleCreateModel 创建模型草稿（冻结快照）。
func (s *Server) handleCreateModel(w http.ResponseWriter, r *http.Request) {
	coreID := pathID(r, "id")
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body: "+err.Error())
		return
	}
	m, err := s.svc.CreateModelDraft(r.Context(), coreID, body.Name)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	writeCreated(w, m)
}

// handleListModels 列出冰芯全部模型。
func (s *Server) handleListModels(w http.ResponseWriter, r *http.Request) {
	coreID := pathID(r, "id")
	ms, err := s.svc.ListModels(r.Context(), coreID)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	writeOK(w, map[string]any{"items": ms, "count": len(ms)})
}

// handleGetModel 查询模型详情。
func (s *Server) handleGetModel(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	m, err := s.svc.GetModel(r.Context(), id)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	writeOK(w, m)
}

// handleSubmitReview 提交同行复核。
func (s *Server) handleSubmitReview(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	if err := s.svc.SubmitModelReview(r.Context(), id); err != nil {
		s.handleError(w, r, err)
		return
	}
	m, err := s.svc.GetModel(r.Context(), id)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	writeOK(w, m)
}

// handlePublishModel 发布模型。
func (s *Server) handlePublishModel(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	var body struct {
		PublishedBy string `json:"published_by"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body: "+err.Error())
		return
	}
	m, err := s.svc.PublishModel(r.Context(), id, body.PublishedBy)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	writeOK(w, m)
}

// handleNewRevision 基于最新发布模型生成修订候选。
func (s *Server) handleNewRevision(w http.ResponseWriter, r *http.Request) {
	coreID := pathID(r, "id")
	m, err := s.svc.NewRevision(r.Context(), coreID)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	writeCreated(w, m)
}

// handleCompareModels 对比两个模型快照。
func (s *Server) handleCompareModels(w http.ResponseWriter, r *http.Request) {
	left := pathID(r, "left")
	right := pathID(r, "right")
	d, err := s.svc.CompareModels(r.Context(), left, right)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	writeOK(w, d)
}
