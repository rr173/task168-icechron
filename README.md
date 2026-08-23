# task168-icechron 冰芯年代层界限协商服务

古气候研究者把火山灰、同位素突变、季节层计数和气泡成分等证据归并为冰芯年代层界限，
明确哪些证据支持、反驳或不足以确定一个年代边界，并最终发布带完整证据的快照年代模型。

## 业务闭环

1. 建立冰芯深度标尺（`modeling` → `negotiating` → `published` → `archived`）。
2. 登记不同实验室的标记及误差区间（按 来源+类型+内容哈希 幂等去重）。
3. 服务把互相重叠的标记聚合为候选界限（区间扫描线算法）。
4. 排序模块检查界限沿深度的单调性，发现倒置即报告冲突。
5. 研究者对候选界限提交协商意见（支持/反对/弃权），冲突意见并列保留，
   必须由复核显式解决后界限才能接受。
6. 模型冻结当前界限排序与标记版本指纹，经同行复核后发布；
   发布后新增标记只生成修订候选，不改变已发布快照。

## 项目结构

```
env/
├── cmd/task168-icechron/main.go      # 入口：--addr --db --smoke-test
├── internal/
│   ├── model/        # 实体与领域错误
│   ├── store/        # SQLite 持久化（modernc.org/sqlite，WAL）
│   ├── marker/       # 标记验证与内容哈希
│   ├── aggregate/    # 重叠标记聚合为候选界限
│   ├── ordering/     # 单调排序与倒置冲突检测
│   ├── negotiate/    # 协商意见与复核解决
│   ├── chrono/       # 模型冻结、发布、修订、差异
│   ├── service/      # 应用编排层
│   └── httpapi/      # JSON HTTP API（/api 前缀）
├── component-versions.json
├── Dockerfile / benzhi.Dockerfile
└── build_benzhi_docker.sh
```

## 标准命令

```bash
# 构建 / 静态检查 / 测试
CGO_ENABLED=0 GOTOOLCHAIN=local go build ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go vet   ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go test  ./...

# 离线自检（真实写库 -> 关闭 -> 重开验证持久化与重启恢复）
go run ./cmd/task168-icechron --smoke-test --db /tmp/icechron-smoke.db

# 启动服务
go run ./cmd/task168-icechron --addr :8080 --db task168-icechron.db
```

## API 一览（全部 `/api` 前缀）

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | /api/cores | 创建冰芯 |
| GET | /api/cores | 列出冰芯 |
| GET | /api/cores/{id} | 冰芯详情 |
| PATCH | /api/cores/{id}/status | 变更冰芯状态 |
| GET | /api/cores/{id}/stats | 冰芯统计 |
| POST | /api/cores/{id}/markers | 提交标记（幂等） |
| GET | /api/cores/{id}/markers | 列出标记 |
| GET | /api/markers/{id} | 标记详情 |
| PATCH | /api/markers/{id}/status | 标记核验/排除 |
| POST | /api/cores/{id}/aggregate | 触发聚合 |
| GET | /api/cores/{id}/boundaries | 候选界限列表 |
| GET | /api/cores/{id}/conflicts | 排序冲突报告 |
| GET | /api/boundaries/{id} | 界限详情 |
| POST | /api/boundaries/{id}/opinions | 提交协商意见 |
| GET | /api/boundaries/{id}/opinions | 意见列表 |
| POST | /api/boundaries/{id}/resolve | 复核解决 |
| POST | /api/cores/{id}/models | 创建模型草稿 |
| GET | /api/cores/{id}/models | 模型列表 |
| GET | /api/models/{id} | 模型详情 |
| POST | /api/models/{id}/submit-review | 提交同行复核 |
| POST | /api/models/{id}/publish | 发布模型 |
| POST | /api/cores/{id}/revision | 生成修订候选 |
| GET | /api/models/{left}/diff/{right} | 模型差异 |
| GET | /api/health | 健康检查 |
| GET | /api/stats | 全局统计 |

## 持久化

SQLite（`modernc.org/sqlite` 纯 Go 驱动，CGO 无关），WAL 模式，事务化迁移。
保存：深度轴、标记来源与误差区间、候选聚合、协商意见、模型快照。
`--smoke-test` 会真实创建实体、关闭并重开数据库验证重启恢复。

## 版本锁定

- Go 1.26.3，SQLite 3.46.1（见 `component-versions.json`）。
