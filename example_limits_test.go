package river_test

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivershared/riversharedtest"
)

type GenerateVideoArgs struct{}

func (GenerateVideoArgs) Kind() string { return "generate_video" }

type GenerateVideoWorker struct {
	river.WorkerDefaults[GenerateVideoArgs]
}

func (w *GenerateVideoWorker) Work(ctx context.Context, job *river.Job[GenerateVideoArgs]) error {
	return nil
}

func Example_claimTimeLimits() {
	ctx := context.Background()

	dbPool, err := pgxpool.New(ctx, riversharedtest.TestDatabaseURL())
	if err != nil {
		panic(err)
	}
	defer dbPool.Close()

	workers := river.NewWorkers()
	river.AddWorker(workers, &GenerateVideoWorker{})

	riverClient, err := river.NewClient(riverpgxv5.New(dbPool), initTestConfig(ctx, dbPool, &river.Config{
		Queues: map[string]river.QueueConfig{
			"wan2.2": {MaxWorkers: 100},
			"wan2.6": {MaxWorkers: 100},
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
		},
		Workers: workers,
	}))
	if err != nil {
		panic(err)
	}

	_, err = riverClient.Insert(ctx, GenerateVideoArgs{}, &river.InsertOpts{
		Queue:    "wan2.2",
		Metadata: []byte(`{"limit_key":"wan2.2"}`),
	})
	if err != nil {
		panic(err)
	}
}
