# Claim-time limits

River can limit job starts by metadata value while workers claim jobs. Limits
are enforced in Postgres, so they apply across every River process using the
same database and schema.

This is useful when the constrained resource is outside the current process:
third-party APIs, GPUs, paid model providers, or any service that has a global
concurrency or request-rate quota.

## Configure rules

Rules match jobs by a metadata key. The default metadata key is `limit_key`.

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

Insert jobs with matching metadata:

```go
_, err = riverClient.Insert(ctx, GenerateVideoArgs{}, &river.InsertOpts{
    Queue: "wan2.2",
    Metadata: []byte(`{"limit_key":"wan2.2"}`),
})
```

`MaxWorkers` is still a local per-client/per-queue worker limit. `LimitRule`
adds database-enforced capacity control that is shared across River processes.

## Scope

`LimitScopeQueue` applies the rule only within the queue currently claiming
jobs. This is the usual choice when each queue represents an independently
limited resource.

`LimitScopeGlobal` applies the rule across all queues in the River schema. Use
it when multiple queues share the same upstream capacity.

If `Scope` is omitted, River uses `LimitScopeGlobal`.

## Concurrency and rate

`MaxRunning` limits jobs that have been claimed and are currently in the
`running` state.

`MaxStartsPerPeriod` and `Period` limit how many matching jobs may start within
a rolling period. This is a start-rate limit, useful for upstream RPS quotas.
It only counts job starts. It does not limit unrelated polling jobs unless those
jobs use the same metadata value and matching rule.

For example, if an API limits only task creation calls and not asynchronous
status polling, insert creation jobs with `{"limit_key":"qwen:create"}` and
polling jobs with another key or no key.

## Enforcement

Limits are enforced at claim time. River checks capacity before moving jobs from
`available` to `running`.

The pgx v5 driver serializes claims for the same limit rule with Postgres
transaction advisory locks. This prevents multiple River processes from
claiming the same remaining capacity concurrently. Queue-scoped locks include
the queue name; global locks do not.

Jobs without matching metadata remain unrestricted.

## Driver support

Claim-time limits are implemented for `riverpgxv5`.

Other drivers may expose configured rules through the client, but limit stats
and enforcement require driver support.
