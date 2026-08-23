# BENZHI 评测说明：task168-icechron 冰芯年代层界限协商服务

## 项目定位

纯后端 Go 服务：古气候研究者登记实验室标记（火山灰/同位素/季节层/气泡），
服务聚合重叠标记为候选年代界限、校验沿深度的单调排序、保存协商意见，
最终冻结发布带完整证据的年代模型。真实 SQLite 持久化，重启后数据与
已发布模型快照完整保留。

## 构建与环境

- Go 1.26.3（GOTOOLCHAIN=local），SQLite 3.46.1（modernc.org/sqlite 纯 Go 驱动，CGO_ENABLED=0）。
- 版本锁定见 `component-versions.json`。

```bash
CGO_ENABLED=0 GOTOOLCHAIN=local go build ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go vet   ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go test  ./...
```

## --smoke-test 契约（Docker 验证唯一判据）

```bash
go run ./cmd/task168-icechron --smoke-test --db /tmp/icechron-smoke.db
```

自检步骤（全部通过后以 0 退出）：

1. 创建冰芯 NGRIP-Drill-A（深度标尺 0~3000 cm）。
2. 两个实验室提交重叠火山灰标记（Lab-A、Lab-B），重复提交 Lab-A 同内容
   验证幂等去重。
3. 提交季节层计数标记，触发排序冲突。
4. 聚合 → 生成候选界限。
5. 协商：Dr Wang 支持 + Dr Liu 反对 → 冲突意见并列保留。
6. 复核者 Reviewer Chen 解决反对意见 → 界限自动接受。
7. 模型草稿 → 同行复核 → 发布（冻结标记版本指纹）。
8. 发布后新增同位素标记 → 生成修订候选。
9. 关闭数据库并重新打开 → 验证冰芯、4 个标记、2 个模型全部恢复，
   已发布模型状态与版本指纹不变。

Docker 镜像入口直接执行：

```bash
docker run --rm <image> /app/task168-icechron --smoke-test
```

退出码 0 = 通过；非 0 = 失败（stderr 输出失败原因）。

## Docker 双架构构建

```bash
bash build_benzhi_docker.sh task168-icechron linux/amd64
bash build_benzhi_docker.sh task168-icechron linux/arm64
```

各自 `docker run --rm <image> /app/task168-icechron --smoke-test` 必须通过。

## HTTP API

启动：`go run ./cmd/task168-icechron --addr :8080 --db task168-icechron.db`
全部路由 `/api` 前缀，JSON 请求/响应。核心端点：

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | /api/cores | 创建冰芯 `{name, site, min_depth, max_depth, ...}` |
| POST | /api/cores/{id}/markers | 提交标记 `{source, type, depth, interval:{min,max}}` |
| POST | /api/cores/{id}/aggregate | 聚合生成候选界限 |
| POST | /api/boundaries/{id}/opinions | 协商意见 `{core_id, researcher, position, adopt_from, adopt_to, confidence}` |
| POST | /api/boundaries/{id}/resolve | 复核解决 `{opinion_id, resolver}` |
| POST | /api/cores/{id}/models | 冻结模型草稿 `{name}` |
| POST | /api/models/{id}/submit-review | 提交同行复核 |
| POST | /api/models/{id}/publish | 发布模型 `{published_by}` |
| GET | /api/cores/{id}/conflicts | 排序冲突报告 |
| GET | /api/models/{left}/diff/{right} | 模型差异 |

## 业务规则要点

- 负深度、倒置区间、跨冰芯意见、不连续界限排序一律拒绝。
- 相同来源标记以内容哈希幂等（重复提交返回 duplicate=true）。
- 冲突协商意见并列保留，必须复核显式解决。
- 发布模型保留当时的标记版本与排序解释；后续新标记仅生成修订候选。
- 重启后只重算受新增标记影响的深度邻域（局部重算语义）。
