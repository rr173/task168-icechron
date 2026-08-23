package httpapi

import (
	"net/http"

	"task168-icechron/internal/service"
)

// handleAggregateCore 触发冰芯聚合。
func (s *Server) handleAggregateCore(w http.ResponseWriter, r *http.Request) {
	coreID := pathID(r, "id")
	bs, err := s.svc.AggregateCore(r.Context(), coreID)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	writeOK(w, map[string]any{"items": bs, "count": len(bs)})
}

// handleListBoundaries 列出冰芯候选界限。
func (s *Server) handleListBoundaries(w http.ResponseWriter, r *http.Request) {
	coreID := pathID(r, "id")
	bs, err := s.svc.ListBoundaries(r.Context(), coreID)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	writeOK(w, map[string]any{"items": bs, "count": len(bs)})
}

// handleGetBoundary 查询候选界限详情。
func (s *Server) handleGetBoundary(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	b, err := s.svc.GetBoundary(r.Context(), id)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	writeOK(w, b)
}

// handleFindConflicts 报告冰芯内排序倒置冲突。
func (s *Server) handleFindConflicts(w http.ResponseWriter, r *http.Request) {
	coreID := pathID(r, "id")
	vs, err := s.svc.FindConflicts(r.Context(), coreID)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	type conflictView struct {
		Left  string  `json:"left_id"`
		Right string  `json:"right_id"`
		Detail string `json:"detail"`
	}
	out := make([]conflictView, 0, len(vs))
	for _, v := range vs {
		out = append(out, conflictView{Left: v.Left.ID, Right: v.Right.ID, Detail: v.Detail()})
	}
	writeOK(w, map[string]any{"conflicts": out, "count": len(out)})
}

// handleSubmitOpinion 提交协商意见。
func (s *Server) handleSubmitOpinion(w http.ResponseWriter, r *http.Request) {
	boundaryID := pathID(r, "id")
	var in service.SubmitOpinionInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body: "+err.Error())
		return
	}
	in.BoundaryID = boundaryID
	o, err := s.svc.SubmitOpinion(r.Context(), in)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	writeCreated(w, o)
}

// handleListOpinions 列出界限的全部意见。
func (s *Server) handleListOpinions(w http.ResponseWriter, r *http.Request) {
	boundaryID := pathID(r, "id")
	ops, err := s.svc.ListOpinionsByBoundary(r.Context(), boundaryID)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	writeOK(w, map[string]any{"items": ops, "count": len(ops)})
}

// handleResolveOpinion 复核解决意见。
func (s *Server) handleResolveOpinion(w http.ResponseWriter, r *http.Request) {
	boundaryID := pathID(r, "id")
	var body struct {
		OpinionID string `json:"opinion_id"`
		Resolver  string `json:"resolver"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body: "+err.Error())
		return
	}
	if body.OpinionID == "" {
		writeError(w, http.StatusBadRequest, "opinion_id is required")
		return
	}
	if err := s.svc.ResolveOpinion(r.Context(), body.OpinionID, boundaryID, body.Resolver); err != nil {
		s.handleError(w, r, err)
		return
	}
	b, err := s.svc.GetBoundary(r.Context(), boundaryID)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	writeOK(w, b)
}
