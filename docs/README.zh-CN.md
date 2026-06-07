# River 中文说明

本仓库是 `dianduji-20008` 个人账号维护的 River fork，基于官方
`riverqueue/river`，当前重点是为 River 增加通用的 claim-time 容量控制能力。

River 本身是 Go + PostgreSQL 的高性能任务队列。它适合处理后台任务、异步任
务、事务内入队、周期任务、延迟任务和多队列 worker。

## 本 fork 增加了什么

本 fork 新增 `river.LimitRule`，用于在 worker claim 任务时做跨进程容量控制：

- 跨 Pod / 跨进程的全局运行中任务数限制。
- 一段时间内的任务启动次数限制，可表达 RPS 或启动速率。
- 支持全局 scope 和队列 scope。
- 使用 job metadata 匹配限流规则，默认 key 是 `limit_key`。
- `riverpgxv5` driver 使用 PostgreSQL transaction advisory lock 降低并发
  claim 超额风险。

相关文档：

- [项目说明](project.zh-CN.md)
- [Claim-time 限流中文说明](limits.zh-CN.md)
- [Claim-time limits 英文说明](limits.md)

## 典型使用场景

- AI 视频生成接口：创建任务接口有并发/RPS 限制，轮询接口不限。
- 图片生成接口：每个模型或供应商有独立并发池。
- GPU 推理服务：多个 Pod 共享有限 GPU 容量。
- 第三方 SaaS API：账号级别限流，不应被水平扩容突破。
- 爬虫、转码、批处理：需要全局控制正在运行的长任务数量。

## 与 Temporal / River Pro 的关系

本 fork 当前不实现工作流引擎，也不复制 Temporal。

它聚焦一个更小、更 River-native 的能力：让 River 队列在 claim 阶段具备跨进
程容量控制。这可以作为实际业务中的基础设施增强，也可以作为后续 lightweight
workflow / callback 能力的基础。

## 版本

当前 fork release：

`v0.39.1-limits.0`

River 是多 module 仓库，因此配套子 module tag 包括：

- `riverdriver/v0.39.1-limits.0`
- `riverdriver/riverpgxv5/v0.39.1-limits.0`
- `rivershared/v0.39.1-limits.0`
- `rivertype/v0.39.1-limits.0`

## 本地验证

```powershell
$env:TEST_DATABASE_URL='postgres://river:river@localhost:54329/river_test?sslmode=disable'
go test ./riverdriver/riverpgxv5 -run 'TestExecutor_JobGetAvailableWithLimits' -count=1
go test ./riverdriver/riverpgxv5 -count=1
go test ./... -run '^$'
```

`go test -race` 需要 `CGO_ENABLED=1`。
