# 项目说明

本项目是 `dianduji-20008` 维护的 River fork。

官方 River 是一个优秀的 Go 后台任务队列。本 fork 的目标不是改变 River 的定位，
而是在保持 River 简洁模型的前提下，补足生产环境中经常需要的“跨进程容量控
制”能力。

## 背景

实际部署中，服务通常会有多个 Pod 或多个进程。River 的 `MaxWorkers` 控制的是
单个客户端/单个队列的本地 worker 数量。它无法直接表达：

- 某个模型跨所有 Pod 最多运行 10 个任务。
- 某个第三方 API 每秒最多创建 2 个任务。
- 某个资源池在所有队列之间共享 20 个运行槽位。

当服务水平扩容时，仅靠本地 worker 数很容易突破上游 API 或资源池限制。

## 本 fork 的设计选择

本 fork 将限制放在 claim 阶段。任务只有在规则有容量时，才会从 `available`
变成 `running`。

这种设计有几个好处：

- 不要求业务 worker 自己写分布式锁。
- 不要求每个 Pod 之间额外通信。
- 不绑定具体 AI 供应商或 API。
- 与 River 已有队列、metadata、worker 模型兼容。
- River UI 可以直接观测规则和当前运行状态。

## 非目标

本 fork 当前不做这些事：

- 不实现完整工作流引擎。
- 不复刻 Temporal。
- 不把 River 绑定到 AI API。
- 不实现供应商专用 DSL。

后续如果加入 callback、轻量 workflow 或更多 UI 能力，也应保持通用、轻量、
River-native。

## 仓库关系

- River core fork：`github.com/dianduji-20008/river`
- River UI fork：`github.com/dianduji-20008/riverui`

River UI 依赖本 fork 的 River core tag，用于展示限流规则和聚合统计。

## 面试作品价值

这个项目体现的工程点包括：

- 阅读并扩展真实开源项目。
- Go 公共 API 设计。
- PostgreSQL claim-time SQL 与 advisory lock。
- 多 module Go 仓库版本管理。
- 前后端联动：core API、HTTP API、React UI。
- 测试覆盖：并发 claim、API endpoint、构建验证。

它不是一个玩具 demo，而是一个围绕真实生产问题的小型基础设施增强。
