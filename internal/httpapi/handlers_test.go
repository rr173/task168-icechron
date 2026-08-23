package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"task168-icechron/internal/model"
	"task168-icechron/internal/service"
	"task168-icechron/internal/store"
)

// newTestServer 构造带真实存储的测试服务器。
func newTestServer(t *testing.T) (*httptest.Server, *service.Service) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "api.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	svc := service.New(st)
	logger := log.New(io.Discard, "", 0)
	srv := NewServer(svc, logger)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, svc
}

// doJSON 发起 JSON 请求并解析响应。
func doJSON(t *testing.T, method, url string, body any, out any) int {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, url, &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatalf("decode response: %v", err)
		}
	}
	return resp.StatusCode
}

func TestCoreEndpoints(t *testing.T) {
	ts, _ := newTestServer(t)

	// 创建
	var core struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Status string `json:"status"`
	}
	code := doJSON(t, http.MethodPost, ts.URL+"/api/cores", map[string]any{
		"name": "GRIP", "site": "Greenland", "min_depth": 0, "max_depth": 1000,
	}, &core)
	if code != http.StatusCreated {
		t.Fatalf("create status = %d", code)
	}
	if core.Status != model.CoreStatusModeling {
		t.Errorf("status = %s", core.Status)
	}

	// 查询详情
	var got struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	code = doJSON(t, http.MethodGet, ts.URL+"/api/cores/"+core.ID, nil, &got)
	if code != http.StatusOK || got.Name != "GRIP" {
		t.Fatalf("get core: status=%d name=%s", code, got.Name)
	}

	// 状态迁移
	var after struct {
		Status string `json:"status"`
	}
	code = doJSON(t, http.MethodPatch, ts.URL+"/api/cores/"+core.ID+"/status",
		map[string]string{"status": model.CoreStatusNegotiating}, &after)
	if code != http.StatusOK || after.Status != model.CoreStatusNegotiating {
		t.Fatalf("transition: status=%d after=%s", code, after.Status)
	}

	// 列表
	var list struct {
		Count int `json:"count"`
	}
	code = doJSON(t, http.MethodGet, ts.URL+"/api/cores", nil, &list)
	if code != http.StatusOK || list.Count != 1 {
		t.Fatalf("list: status=%d count=%d", code, list.Count)
	}

	// 404
	var errResp map[string]string
	code = doJSON(t, http.MethodGet, ts.URL+"/api/cores/ghost", nil, &errResp)
	if code != http.StatusNotFound {
		t.Fatalf("404 expected, got %d", code)
	}
}

func TestMarkerAndBoundaryFlow(t *testing.T) {
	ts, _ := newTestServer(t)
	ctx := context.Background()

	// 准备：创建冰芯 + 提交标记（直接走 service，简化）。
	var core struct {
		ID string `json:"id"`
	}
	doJSON(t, http.MethodPost, ts.URL+"/api/cores", map[string]any{
		"name": "Vostok", "min_depth": 0, "max_depth": 500,
	}, &core)

	// 提交两个重叠标记
	var m1 struct {
		Marker struct {
			ID string `json:"id"`
		} `json:"marker"`
	}
	code := doJSON(t, http.MethodPost, ts.URL+"/api/cores/"+core.ID+"/markers", map[string]any{
		"source": "L1", "type": model.MarkerTypeTephra, "depth": 200,
		"interval": map[string]any{"min": 190, "max": 210},
	}, &m1)
	if code != http.StatusCreated {
		t.Fatalf("submit marker status = %d", code)
	}
	// 幂等重复 -> 200 + duplicate=true
	var dupResp struct {
		Duplicate bool `json:"duplicate"`
	}
	code = doJSON(t, http.MethodPost, ts.URL+"/api/cores/"+core.ID+"/markers", map[string]any{
		"source": "L1", "type": model.MarkerTypeTephra, "depth": 200,
		"interval": map[string]any{"min": 190, "max": 210},
	}, &dupResp)
	if code != http.StatusOK || !dupResp.Duplicate {
		t.Fatalf("idempotent: status=%d duplicate=%v", code, dupResp.Duplicate)
	}
	doJSON(t, http.MethodPost, ts.URL+"/api/cores/"+core.ID+"/markers", map[string]any{
		"source": "L2", "type": model.MarkerTypeTephra, "depth": 202,
		"interval": map[string]any{"min": 195, "max": 208},
	}, nil)

	// 聚合
	var agg struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	code = doJSON(t, http.MethodPost, ts.URL+"/api/cores/"+core.ID+"/aggregate", nil, &agg)
	if code != http.StatusOK || len(agg.Items) != 1 {
		t.Fatalf("aggregate: status=%d count=%d", code, len(agg.Items))
	}
	boundaryID := agg.Items[0].ID

	// 提交意见（支持）与核验标记
	code = doJSON(t, http.MethodPost, ts.URL+"/api/boundaries/"+boundaryID+"/opinions", map[string]any{
		"core_id": core.ID, "researcher": "Dr A", "position": model.PositionSupport,
		"adopt_from": 190, "adopt_to": 210, "confidence": 3,
	}, nil)
	if code != http.StatusCreated {
		t.Fatalf("opinion status = %d", code)
	}
	code = doJSON(t, http.MethodPatch, ts.URL+"/api/markers/"+m1.Marker.ID+"/status",
		map[string]string{"status": model.MarkerStatusSupporting}, nil)
	if code != http.StatusOK {
		t.Fatalf("verify marker status = %d", code)
	}

	// 冲突检测（不应有冲突）
	var conflicts struct {
		Count int `json:"count"`
	}
	code = doJSON(t, http.MethodGet, ts.URL+"/api/cores/"+core.ID+"/conflicts", nil, &conflicts)
	if code != http.StatusOK || conflicts.Count != 0 {
		t.Fatalf("conflicts: status=%d count=%d", code, conflicts.Count)
	}

	// 模型：创建 -> 复核 -> 发布
	var mdl struct {
		ID string `json:"id"`
	}
	code = doJSON(t, http.MethodPost, ts.URL+"/api/cores/"+core.ID+"/models",
		map[string]string{"name": "v1"}, &mdl)
	if code != http.StatusCreated {
		t.Fatalf("create model status = %d", code)
	}
	code = doJSON(t, http.MethodPost, ts.URL+"/api/models/"+mdl.ID+"/submit-review", nil, nil)
	if code != http.StatusOK {
		t.Fatalf("submit review status = %d", code)
	}
	var pub struct {
		Status string `json:"status"`
	}
	code = doJSON(t, http.MethodPost, ts.URL+"/api/models/"+mdl.ID+"/publish",
		map[string]string{"published_by": "Reviewer"}, &pub)
	if code != http.StatusOK || pub.Status != model.ModelStatusPublished {
		t.Fatalf("publish: status=%d pub=%s", code, pub.Status)
	}

	// 健康检查
	var health map[string]string
	code = doJSON(t, http.MethodGet, ts.URL+"/api/health", nil, &health)
	if code != http.StatusOK || health["status"] != "ok" {
		t.Fatalf("health: status=%d body=%v", code, health)
	}

	_ = ctx
}
