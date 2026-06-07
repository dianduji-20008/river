# Claim-time 限流中文说明

River 可以在 worker claim 任务时，根据 job metadata 对任务启动做容量限制。
限制在 PostgreSQL 中执行，因此同一个数据库/schema 下的多个 River 进程或 Pod
共享同一套限制。

## 核心概念

### LimitMetadataKey

用于从 job metadata 中读取限流 key。默认值是：

```go
river.LimitMetadataKeyDefault // "limit_key"
```

例如任务 metadata：

```json
{"limit_key":"wan2.2"}
```

### LimitRule

`river.LimitRule` 定义某个 key 的容量规则：

```go
type LimitRule struct {
    Key                string
    Scope              river.LimitScope
    MaxRunning         int
    MaxStartsPerPeriod int
    Period             time.Duration
}
```

- `Key`：匹配 metadata 中的值。
- `Scope`：`global` 或 `queue`。
- `MaxRunning`：最多同时处于 `running` 的任务数。
- `MaxStartsPerPeriod`：一个周期内最多启动多少个任务。
- `Period`：启动速率统计周期。

`MaxRunning` 和 `MaxStartsPerPeriod` 可以只设置一个，也可以同时设置。

## Scope 语义

### Queue scope

`river.LimitScopeQueue` 表示规则只在当前队列内生效，但仍然跨 Pod / 跨进程共享。

适合每个队列代表一个独立资源池的场景：

- `wan2.2`
- `wan2.6`
- `kling:image`
- `kling:video`

### Global scope

`river.LimitScopeGlobal` 表示规则在当前 River schema 的所有队列之间共享。

适合多个队列共用同一个上游账号或同一个资源池的场景。

如果不设置 `Scope`，默认是 `global`。

## 示例：AI 生成任务

```go
riverClient, err := river.NewClient(riverpgxv5.New(dbPool), &river.Config{
    Queues: map[string]river.QueueConfig{
        "wan2.2":      {MaxWorkers: 100},
        "wan2.6":      {MaxWorkers: 100},
        "kling:image": {MaxWorkers: 200},
        "kling:video": {MaxWorkers: 100},
    },
    LimitRules: []river.LimitRule{
        {
            Key:                "wan2.2",
            Scope:              river.LimitScopeQueue,
            MaxRunning:         10,
            MaxStartsPerPeriod: 2,
            Period:             time.Second,
        },
        {
            Key:                "wan2.6",
            Scope:              river.LimitScopeQueue,
            MaxRunning:         5,
            MaxStartsPerPeriod: 1,
            Period:             time.Second,
        },
        {
            Key:        "kling:image",
            Scope:      river.LimitScopeQueue,
            MaxRunning: 100,
        },
        {
            Key:        "kling:video",
            Scope:      river.LimitScopeQueue,
            MaxRunning: 20,
        },
    },
    Workers: workers,
})
```

插入任务：

```go
_, err = riverClient.Insert(ctx, GenerateVideoArgs{}, &river.InsertOpts{
    Queue:    "wan2.2",
    Metadata: []byte(`{"limit_key":"wan2.2"}`),
})
```

## 创建任务和轮询任务

如果上游 API 只限制创建任务的 POST 接口，不限制轮询状态接口，应使用不同的
limit key。

例如：

```json
{"limit_key":"qwen:video:create"}
```

而轮询任务可以不写 `limit_key`，或使用：

```json
{"limit_key":"qwen:video:poll"}
```

然后只对 `qwen:video:create` 配置 RPS。

## 实现细节

pgxv5 driver 在 claim 时：

1. 找到当前队列中可运行的 `available` jobs。
2. 根据 metadata 匹配 `LimitRule`。
3. 统计当前 `running` 数量和最近启动次数。
4. 对同一个 rule 获取 PostgreSQL transaction advisory lock。
5. 只 claim 有容量的 jobs。

advisory lock 的粒度：

- global scope：schema + metadata key + scope + rule key。
- queue scope：schema + metadata key + scope + queue + rule key。

## 当前限制

- 目前 enforcement 和 stats 实现在 `riverpgxv5`。
- sqlite / database/sql driver 暂时只保持接口兼容。
- 如果业务直接绕过 River 修改 job state，限流统计会受到影响。
