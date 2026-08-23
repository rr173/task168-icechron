// Command task168-icechron 是冰芯年代层界限协商服务的可执行入口。
//
// 用法：
//
//	./task168-icechron --addr :8080 --db task168-icechron.db      # 启动 HTTP 服务
//	./task168-icechron --smoke-test --db /tmp/smoke.db            # 离线自检
//
// --smoke-test 不启动长驻服务：真实创建冰芯/标记/界限/意见/模型，
// 关闭并重新打开数据库验证持久化与重启恢复，全部通过后以 0 退出。
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"task168-icechron/internal/httpapi"
	"task168-icechron/internal/model"
	"task168-icechron/internal/service"
	"task168-icechron/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dbPath := flag.String("db", "task168-icechron.db", "SQLite database path")
	smoke := flag.Bool("smoke-test", false, "run offline self-check and exit")
	flag.Parse()

	logger := log.New(os.Stderr, "[icechron] ", log.LstdFlags)

	if *smoke {
		if err := runSmokeTest(*dbPath, logger); err != nil {
			logger.Printf("SMOKE TEST FAILED: %v", err)
			os.Exit(1)
		}
		logger.Printf("SMOKE TEST PASSED")
		os.Exit(0)
	}

	st, err := store.Open(*dbPath)
	if err != nil {
		logger.Fatalf("open store: %v", err)
	}
	defer st.Close()

	svc := service.New(st)
	srv := httpapi.NewServer(svc, logger)

	logger.Printf("listening on %s (db=%s)", *addr, *dbPath)
	srvHTTP := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	if err := srvHTTP.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Fatalf("serve: %v", err)
	}
}

// runSmokeTest 执行离线自检并验证持久化重启恢复。
func runSmokeTest(dbPath string, logger *log.Logger) error {
	if dbPath == "" || dbPath == "task168-icechron.db" {
		dbPath = os.TempDir() + "/task168-icechron-smoke.db"
	}
	_ = os.Remove(dbPath)

	ctx := context.Background()

	// 阶段一：建库并写入完整业务闭环。
	st, err := store.Open(dbPath)
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	svc := service.New(st)

	core, err := svc.CreateCore(ctx, service.CreateCoreInput{
		Name: "NGRIP-Drill-A", Site: "Greenland Summit", Latitude: 75.1, Longitude: -42.3,
		MinDepth: 0, MaxDepth: 3000, Description: "deep ice core for boundary negotiation",
	})
	if err != nil {
		return fmt.Errorf("create core: %w", err)
	}
	logger.Printf("core created: %s", core.ID)

	// 两个实验室提交重叠火山灰标记（应聚合为同一候选界限）。
	_, dup1, err := svc.SubmitMarker(ctx, service.SubmitMarkerInput{
		CoreID: core.ID, Source: "Lab-A", Type: model.MarkerTypeTephra,
		Depth: 1200.5, Interval: model.Interval{Min: 1198.0, Max: 1203.0},
		Note: "visible ash layer",
	})
	if err != nil || dup1 {
		return fmt.Errorf("submit marker1: dup=%v err=%w", dup1, err)
	}
	_, dup2, err := svc.SubmitMarker(ctx, service.SubmitMarkerInput{
		CoreID: core.ID, Source: "Lab-B", Type: model.MarkerTypeTephra,
		Depth: 1201.2, Interval: model.Interval{Min: 1199.5, Max: 1202.5},
		Note: "ash confirmed by geochem",
	})
	if err != nil || dup2 {
		return fmt.Errorf("submit marker2: dup=%v err=%w", dup2, err)
	}
	// 幂等：重复提交同来源同哈希应返回 duplicate=true 且不新增。
	_, dupAgain, err := svc.SubmitMarker(ctx, service.SubmitMarkerInput{
		CoreID: core.ID, Source: "Lab-A", Type: model.MarkerTypeTephra,
		Depth: 1200.5, Interval: model.Interval{Min: 1198.0, Max: 1203.0},
		Note: "visible ash layer",
	})
	if err != nil || !dupAgain {
		return fmt.Errorf("idempotency check failed: dup=%v err=%w", dupAgain, err)
	}
	logger.Printf("markers submitted (idempotent duplicate detected: %v)", dupAgain)

	// 季节层计数标记故意倒置 -> 触发排序冲突（模拟端到端场景 2）。
	_, _, err = svc.SubmitMarker(ctx, service.SubmitMarkerInput{
		CoreID: core.ID, Source: "Lab-C", Type: model.MarkerTypeLayerCount,
		Depth: 1100.0, Interval: model.Interval{Min: 1098.0, Max: 1102.0},
		Note: "seasonal layer count",
	})
	if err != nil {
		return fmt.Errorf("submit marker3: %w", err)
	}

	bs, err := svc.AggregateCore(ctx, core.ID)
	if err != nil {
		return fmt.Errorf("aggregate: %w", err)
	}
	if len(bs) == 0 {
		return fmt.Errorf("expected at least one boundary, got 0")
	}
	logger.Printf("boundaries aggregated: %d", len(bs))

	// 协商：两位研究者意见冲突 -> 并列保留。
	boundary := bs[0]
	_, err = svc.SubmitOpinion(ctx, service.SubmitOpinionInput{
		BoundaryID: boundary.ID, CoreID: core.ID, Researcher: "Dr Wang",
		Position: model.PositionSupport, AdoptFrom: 1199.0, AdoptTo: 1202.0,
		Confidence: model.ConfidenceHigh, Rationale: "ash geochemistry consistent",
	})
	if err != nil {
		return fmt.Errorf("opinion1: %w", err)
	}
	o2, err := svc.SubmitOpinion(ctx, service.SubmitOpinionInput{
		BoundaryID: boundary.ID, CoreID: core.ID, Researcher: "Dr Liu",
		Position: model.PositionOppose, AdoptFrom: 1198.0, AdoptTo: 1201.0,
		Confidence: model.ConfidenceMedium, Rationale: "gaps in layer count",
	})
	if err != nil {
		return fmt.Errorf("opinion2: %w", err)
	}
	conflicted, err := svc.HasConflict(ctx, boundary.ID)
	if err != nil {
		return fmt.Errorf("has conflict: %w", err)
	}
	if !conflicted {
		return fmt.Errorf("expected conflicting opinions to be retained")
	}
	logger.Printf("conflicting opinions retained: %v", conflicted)

	// 复核解决冲突 -> 界限接受。
	if err := svc.ResolveOpinion(ctx, o2.ID, boundary.ID, "Reviewer Chen"); err != nil {
		return fmt.Errorf("resolve: %w", err)
	}
	conflicted, err = svc.HasConflict(ctx, boundary.ID)
	if err != nil {
		return fmt.Errorf("has conflict after resolve: %w", err)
	}
	if conflicted {
		return fmt.Errorf("conflict should be resolved")
	}
	bAfter, err := svc.GetBoundary(ctx, boundary.ID)
	if err != nil {
		return fmt.Errorf("get boundary: %w", err)
	}
	if bAfter.Status != model.BoundaryStatusAccepted {
		return fmt.Errorf("boundary should be accepted, got %s", bAfter.Status)
	}
	logger.Printf("boundary accepted after review: %s", bAfter.Status)

	// 模型：草稿 -> 复核 -> 发布。
	mdl, err := svc.CreateModelDraft(ctx, core.ID, "NGRIP-A v1")
	if err != nil {
		return fmt.Errorf("create draft: %w", err)
	}
	if err := svc.SubmitModelReview(ctx, mdl.ID); err != nil {
		return fmt.Errorf("submit review: %w", err)
	}
	published, err := svc.PublishModel(ctx, mdl.ID, "Reviewer Chen")
	if err != nil {
		return fmt.Errorf("publish: %w", err)
	}
	if published.Status != model.ModelStatusPublished {
		return fmt.Errorf("model should be published, got %s", published.Status)
	}
	logger.Printf("model published: v%d (%s)", published.Version, published.MarkerEpoch[:12])

	// 发布后新增标记只生成修订候选（端到端场景 3）。
	_, _, err = svc.SubmitMarker(ctx, service.SubmitMarkerInput{
		CoreID: core.ID, Source: "Lab-D", Type: model.MarkerTypeIsotope,
		Depth: 1500.0, Interval: model.Interval{Min: 1497.0, Max: 1503.0},
		Note: "new isotope excursion",
	})
	if err != nil {
		return fmt.Errorf("post-publish marker: %w", err)
	}
	rev, err := svc.NewRevision(ctx, core.ID)
	if err != nil {
		return fmt.Errorf("revision: %w", err)
	}
	if rev.Status != model.ModelStatusRevision {
		return fmt.Errorf("revision should be revision, got %s", rev.Status)
	}
	logger.Printf("revision candidate created: v%d", rev.Version)

	// 阶段二：关闭并重新打开，验证持久化与重启恢复。
	if err := st.Close(); err != nil {
		return fmt.Errorf("close store: %w", err)
	}
	st2, err := store.Open(dbPath)
	if err != nil {
		return fmt.Errorf("reopen store: %w", err)
	}
	defer st2.Close()
	svc2 := service.New(st2)

	coreReloaded, err := svc2.GetCore(ctx, core.ID)
	if err != nil {
		return fmt.Errorf("reload core: %w", err)
	}
	if coreReloaded.Name != "NGRIP-Drill-A" {
		return fmt.Errorf("core name mismatch after restart")
	}
	msReloaded, err := svc2.ListMarkers(ctx, core.ID)
	if err != nil {
		return fmt.Errorf("reload markers: %w", err)
	}
	if len(msReloaded) != 4 {
		return fmt.Errorf("expected 4 markers after restart, got %d", len(msReloaded))
	}
	modelsReloaded, err := svc2.ListModels(ctx, core.ID)
	if err != nil {
		return fmt.Errorf("reload models: %w", err)
	}
	if len(modelsReloaded) != 2 {
		return fmt.Errorf("expected 2 models after restart, got %d", len(modelsReloaded))
	}
	// 重启后已发布模型保持原快照。
	pubReloaded, err := svc2.GetModel(ctx, published.ID)
	if err != nil {
		return fmt.Errorf("reload published model: %w", err)
	}
	if pubReloaded.Status != model.ModelStatusPublished {
		return fmt.Errorf("published model status lost after restart: %s", pubReloaded.Status)
	}
	if pubReloaded.MarkerEpoch != published.MarkerEpoch {
		return fmt.Errorf("published model epoch changed after restart")
	}
	logger.Printf("restart recovery verified: %d markers, %d models, published model intact",
		len(msReloaded), len(modelsReloaded))
	return nil
}
