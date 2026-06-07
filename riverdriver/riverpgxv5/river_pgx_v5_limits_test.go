package riverpgxv5_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdbtest"
	"github.com/riverqueue/river/riverdriver"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivershared/riversharedtest"
	"github.com/riverqueue/river/rivershared/testfactory"
	"github.com/riverqueue/river/rivershared/util/ptrutil"
	"github.com/riverqueue/river/rivertype"
)

func TestExecutor_JobGetAvailableWithLimits(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	type testBundle struct {
		exec riverdriver.Executor
		now  time.Time
	}

	setup := func(t *testing.T) *testBundle {
		t.Helper()

		tx := riverdbtest.TestTxPgx(ctx, t)
		return &testBundle{
			exec: riverpgxv5.New(nil).UnwrapExecutor(tx),
			now:  time.Date(2026, 6, 7, 8, 0, 0, 0, time.UTC),
		}
	}

	insertJob := func(t *testing.T, bundle *testBundle, queue string, metadata string) int64 {
		t.Helper()

		results, err := bundle.exec.JobInsertFastMany(ctx, &riverdriver.JobInsertFastManyParams{
			Jobs: []*riverdriver.JobInsertFastParams{
				{
					EncodedArgs:  []byte("{}"),
					Kind:         "limited_job",
					MaxAttempts:  river.MaxAttemptsDefault,
					Metadata:     []byte(metadata),
					Priority:     river.PriorityDefault,
					Queue:        queue,
					ScheduledAt:  ptrutil.Ptr(bundle.now),
					State:        rivertype.JobStateAvailable,
					UniqueStates: 0,
				},
			},
		})
		require.NoError(t, err)
		require.Len(t, results, 1)
		return results[0].Job.ID
	}

	claimMax := func(t *testing.T, bundle *testBundle, queue string, rules []riverdriver.JobLimitRule, maxToLock int) []*rivertype.JobRow {
		t.Helper()

		jobs, err := bundle.exec.JobGetAvailable(ctx, &riverdriver.JobGetAvailableParams{
			ClientID:         "worker-1",
			LimitMetadataKey: "limit_key",
			LimitRules:       rules,
			MaxAttemptedBy:   100,
			MaxToLock:        maxToLock,
			Now:              ptrutil.Ptr(bundle.now),
			Queue:            queue,
		})
		require.NoError(t, err)
		return jobs
	}

	claim := func(t *testing.T, bundle *testBundle, queue string, rules []riverdriver.JobLimitRule) []*rivertype.JobRow {
		t.Helper()

		return claimMax(t, bundle, queue, rules, 10)
	}

	t.Run("MaxRunning", func(t *testing.T) {
		t.Parallel()

		bundle := setup(t)
		firstID := insertJob(t, bundle, river.QueueDefault, `{"limit_key":"qwen:video:create"}`)
		insertJob(t, bundle, river.QueueDefault, `{"limit_key":"qwen:video:create"}`)
		insertJob(t, bundle, river.QueueDefault, `{"limit_key":"qwen:video:create"}`)

		rules := []riverdriver.JobLimitRule{
			{Key: "qwen:video:create", MaxRunning: 1},
		}
		jobs := claim(t, bundle, river.QueueDefault, rules)
		require.Len(t, jobs, 1)
		require.Equal(t, firstID, jobs[0].ID)

		jobs = claim(t, bundle, river.QueueDefault, rules)
		require.Empty(t, jobs)
	})

	t.Run("MaxStartsPerPeriod", func(t *testing.T) {
		t.Parallel()

		bundle := setup(t)
		firstID := insertJob(t, bundle, river.QueueDefault, `{"limit_key":"qwen:video:create"}`)
		insertJob(t, bundle, river.QueueDefault, `{"limit_key":"qwen:video:create"}`)

		rules := []riverdriver.JobLimitRule{
			{Key: "qwen:video:create", MaxStartsPerPeriod: 1, Period: time.Minute},
		}
		jobs := claim(t, bundle, river.QueueDefault, rules)
		require.Len(t, jobs, 1)
		require.Equal(t, firstID, jobs[0].ID)

		jobs = claim(t, bundle, river.QueueDefault, rules)
		require.Empty(t, jobs)
	})

	t.Run("UnmatchedOperationsRemainUnrestricted", func(t *testing.T) {
		t.Parallel()

		bundle := setup(t)
		insertJob(t, bundle, river.QueueDefault, `{"limit_key":"qwen:video:create"}`)
		pollID := insertJob(t, bundle, river.QueueDefault, `{"limit_key":"qwen:video:poll"}`)

		rules := []riverdriver.JobLimitRule{
			{Key: "qwen:video:create", MaxRunning: 1},
		}
		require.Len(t, claimMax(t, bundle, river.QueueDefault, rules, 1), 1)

		jobs := claim(t, bundle, river.QueueDefault, rules)
		require.Len(t, jobs, 1)
		require.Equal(t, pollID, jobs[0].ID)
	})

	t.Run("QueueScopeCountsOnlyCurrentQueue", func(t *testing.T) {
		t.Parallel()

		const (
			defaultQueue = river.QueueDefault
			otherQueue   = "other_queue"
		)

		bundle := setup(t)
		insertJob(t, bundle, otherQueue, `{"limit_key":"wan2.2"}`)
		defaultID := insertJob(t, bundle, defaultQueue, `{"limit_key":"wan2.2"}`)

		globalRules := []riverdriver.JobLimitRule{
			{Key: "wan2.2", Scope: string(river.LimitScopeGlobal), MaxRunning: 1},
		}
		require.Len(t, claim(t, bundle, otherQueue, globalRules), 1)
		require.Empty(t, claim(t, bundle, defaultQueue, globalRules))

		bundle = setup(t)
		insertJob(t, bundle, otherQueue, `{"limit_key":"wan2.2"}`)
		defaultID = insertJob(t, bundle, defaultQueue, `{"limit_key":"wan2.2"}`)

		queueRules := []riverdriver.JobLimitRule{
			{Key: "wan2.2", Scope: string(river.LimitScopeQueue), MaxRunning: 1},
		}
		require.Len(t, claim(t, bundle, otherQueue, queueRules), 1)

		jobs := claim(t, bundle, defaultQueue, queueRules)
		require.Len(t, jobs, 1)
		require.Equal(t, defaultID, jobs[0].ID)
	})
}

func TestExecutor_JobGetAvailableWithLimitsConcurrentClaims(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	dbPool := riversharedtest.DBPool(ctx, t)
	driver := riverpgxv5.New(dbPool)
	schema := riverdbtest.TestSchema(ctx, t, driver, nil)
	exec := driver.GetExecutor()
	now := time.Date(2026, 6, 7, 9, 0, 0, 0, time.UTC)

	for range 10 {
		testfactory.Job(ctx, t, exec, &testfactory.JobOpts{
			Metadata:    []byte(`{"limit_key":"wan2.2"}`),
			Queue:       ptrutil.Ptr(river.QueueDefault),
			ScheduledAt: ptrutil.Ptr(now),
			Schema:      schema,
			State:       ptrutil.Ptr(rivertype.JobStateAvailable),
		})
	}

	const claimers = 6
	start := make(chan struct{})
	var wg sync.WaitGroup
	claimedCounts := make([]int, claimers)

	for i := range claimers {
		wg.Add(1)
		go func() {
			defer wg.Done()

			tx, err := dbPool.Begin(ctx)
			require.NoError(t, err)
			defer tx.Rollback(ctx)

			<-start

			jobs, err := riverpgxv5.New(nil).UnwrapExecutor(tx).JobGetAvailable(ctx, &riverdriver.JobGetAvailableParams{
				ClientID:         "worker",
				LimitMetadataKey: "limit_key",
				LimitRules: []riverdriver.JobLimitRule{
					{Key: "wan2.2", Scope: string(river.LimitScopeQueue), MaxRunning: 3},
				},
				MaxAttemptedBy: 100,
				MaxToLock:      10,
				Now:            ptrutil.Ptr(now),
				Queue:          river.QueueDefault,
				Schema:         schema,
			})
			require.NoError(t, err)
			claimedCounts[i] = len(jobs)

			require.NoError(t, tx.Commit(ctx))
		}()
	}

	close(start)
	wg.Wait()

	running := countJobsWithLimitKey(ctx, t, dbPool, schema, "wan2.2", rivertype.JobStateRunning)
	require.Equal(t, 3, running)

	totalClaimed := 0
	for _, claimed := range claimedCounts {
		totalClaimed += claimed
	}
	require.Equal(t, 3, totalClaimed)
}

func countJobsWithLimitKey(ctx context.Context, t *testing.T, dbPool *pgxpool.Pool, schema, key string, state rivertype.JobState) int {
	t.Helper()

	var count int
	err := dbPool.QueryRow(ctx,
		`SELECT count(*)::integer FROM `+schema+`.river_job WHERE metadata ->> 'limit_key' = $1 AND state = $2`,
		key,
		state,
	).Scan(&count)
	require.NoError(t, err)
	return count
}
