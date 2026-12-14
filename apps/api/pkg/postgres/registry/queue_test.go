package registry

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/mock/gomock"

	"hasir/api/internal/registry"
)

func setupQueueTestEnvironment(t *testing.T) (*SdkGenerationJobQueue, *pgxpool.Pool, func()) {
	t.Helper()

	postgresContainer := setupPgContainer(t)

	connString, err := postgresContainer.ConnectionString(t.Context())
	require.NoError(t, err)

	createSdkGenerationJobsTable(t, connString)

	pool, err := pgxpool.New(t.Context(), connString)
	require.NoError(t, err)

	queue := NewSdkGenerationJobQueue(pool, noop.NewTracerProvider().Tracer("test"))

	cleanup := func() {
		pool.Close()
		if err := postgresContainer.Terminate(t.Context()); err != nil {
			t.Logf("failed to terminate postgres container: %v", err)
		}
	}

	return queue, pool, cleanup
}

func createSdkGenerationJobsTable(t *testing.T, connString string) {
	t.Helper()

	conn, err := pgx.Connect(t.Context(), connString)
	require.NoError(t, err)
	defer func() {
		err = conn.Close(t.Context())
		require.NoError(t, err)
	}()

	sdkEnumSQL := `DO $$ BEGIN
		CREATE TYPE sdk_type AS ENUM (
			'GO_PROTOBUF',
			'GO_CONNECTRPC',
			'GO_GRPC',
			'JS_BUFBUILD_ES',
			'JS_PROTOBUF',
			'JS_CONNECTRPC'
		);
	EXCEPTION
		WHEN duplicate_object THEN null;
	END $$`
	_, err = conn.Exec(t.Context(), sdkEnumSQL)
	require.NoError(t, err)

	jobStatusEnumSQL := `DO $$ BEGIN
		CREATE TYPE sdk_generation_job_status AS ENUM (
			'pending',
			'processing',
			'completed',
			'failed'
		);
	EXCEPTION
		WHEN duplicate_object THEN null;
	END $$`
	_, err = conn.Exec(t.Context(), jobStatusEnumSQL)
	require.NoError(t, err)

	tableSQL := `CREATE TABLE IF NOT EXISTS sdk_generation_jobs (
		id VARCHAR(36) PRIMARY KEY,
		repository_id VARCHAR(36) NOT NULL,
		commit_hash VARCHAR(40) NOT NULL,
		sdk sdk_type NOT NULL,
		status sdk_generation_job_status NOT NULL DEFAULT 'pending',
		attempts INTEGER NOT NULL DEFAULT 0,
		max_attempts INTEGER NOT NULL DEFAULT 5,
		created_at TIMESTAMP NOT NULL DEFAULT NOW(),
		processed_at TIMESTAMP,
		completed_at TIMESTAMP,
		error_message TEXT
	)`
	_, err = conn.Exec(t.Context(), tableSQL)
	require.NoError(t, err)
}

func TestEnqueueSdkGenerationJobs(t *testing.T) {
	queue, pool, cleanup := setupQueueTestEnvironment(t)
	defer cleanup()

	tests := []struct {
		name      string
		jobs      []*registry.SdkGenerationJobDTO
		wantError bool
	}{
		{
			name:      "empty jobs list",
			jobs:      []*registry.SdkGenerationJobDTO{},
			wantError: false,
		},
		{
			name: "single job",
			jobs: []*registry.SdkGenerationJobDTO{
				{
					Id:           uuid.NewString(),
					RepositoryId: uuid.NewString(),
					CommitHash:   "abc123",
					Sdk:          registry.SdkGoProtobuf,
					Status:       registry.SdkGenerationJobStatusPending,
					Attempts:     0,
					MaxAttempts:  5,
					CreatedAt:    time.Now().UTC(),
				},
			},
			wantError: false,
		},
		{
			name: "multiple jobs",
			jobs: []*registry.SdkGenerationJobDTO{
				{
					Id:           uuid.NewString(),
					RepositoryId: uuid.NewString(),
					CommitHash:   "abc123",
					Sdk:          registry.SdkGoProtobuf,
					Status:       registry.SdkGenerationJobStatusPending,
					Attempts:     0,
					MaxAttempts:  5,
					CreatedAt:    time.Now().UTC(),
				},
				{
					Id:           uuid.NewString(),
					RepositoryId: uuid.NewString(),
					CommitHash:   "def456",
					Sdk:          registry.SdkGoConnectRpc,
					Status:       registry.SdkGenerationJobStatusPending,
					Attempts:     0,
					MaxAttempts:  5,
					CreatedAt:    time.Now().UTC(),
				},
			},
			wantError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := queue.EnqueueSdkGenerationJobs(t.Context(), tt.jobs)

			if tt.wantError {
				assert.Error(t, err)
				return
			}

			assert.NoError(t, err)

			if len(tt.jobs) > 0 {
				var count int
				err = pool.QueryRow(t.Context(), "SELECT COUNT(*) FROM sdk_generation_jobs").Scan(&count)
				require.NoError(t, err)
				assert.GreaterOrEqual(t, count, len(tt.jobs))
			}
		})
	}
}

func TestGetPendingSdkGenerationJobs(t *testing.T) {
	queue, pool, cleanup := setupQueueTestEnvironment(t)
	defer cleanup()

	now := time.Now().UTC()
	jobs := []*registry.SdkGenerationJobDTO{
		{
			Id:           uuid.NewString(),
			RepositoryId: uuid.NewString(),
			CommitHash:   "abc123",
			Sdk:          registry.SdkGoProtobuf,
			Status:       registry.SdkGenerationJobStatusPending,
			Attempts:     0,
			MaxAttempts:  5,
			CreatedAt:    now,
		},
		{
			Id:           uuid.NewString(),
			RepositoryId: uuid.NewString(),
			CommitHash:   "def456",
			Sdk:          registry.SdkGoConnectRpc,
			Status:       registry.SdkGenerationJobStatusPending,
			Attempts:     0,
			MaxAttempts:  5,
			CreatedAt:    now.Add(1 * time.Second),
		},
		{
			Id:           uuid.NewString(),
			RepositoryId: uuid.NewString(),
			CommitHash:   "ghi789",
			Sdk:          registry.SdkGoGrpc,
			Status:       registry.SdkGenerationJobStatusPending,
			Attempts:     0,
			MaxAttempts:  5,
			CreatedAt:    now.Add(2 * time.Second),
		},
	}

	err := queue.EnqueueSdkGenerationJobs(t.Context(), jobs)
	require.NoError(t, err)

	tests := []struct {
		name      string
		limit     int
		wantCount int
	}{
		{
			name:      "get one job",
			limit:     1,
			wantCount: 1,
		},
		{
			name:      "get two jobs",
			limit:     2,
			wantCount: 2,
		},
		{
			name:      "get all jobs",
			limit:     10,
			wantCount: 3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := pool.Exec(t.Context(), "UPDATE sdk_generation_jobs SET status = 'pending', attempts = 0")
			require.NoError(t, err)

			fetchedJobs, err := queue.GetPendingSdkGenerationJobs(t.Context(), tt.limit)
			require.NoError(t, err)

			assert.Equal(t, tt.wantCount, len(fetchedJobs))

			for _, job := range fetchedJobs {
				assert.Equal(t, registry.SdkGenerationJobStatusProcessing, job.Status)
				assert.Equal(t, 1, job.Attempts)
				assert.NotNil(t, job.ProcessedAt)
			}
		})
	}
}

func TestGetPendingSdkGenerationJobs_FIFO_Order(t *testing.T) {
	queue, _, cleanup := setupQueueTestEnvironment(t)
	defer cleanup()

	now := time.Now().UTC()
	jobs := []*registry.SdkGenerationJobDTO{
		{
			Id:           "job-1",
			RepositoryId: uuid.NewString(),
			CommitHash:   "abc123",
			Sdk:          registry.SdkGoProtobuf,
			Status:       registry.SdkGenerationJobStatusPending,
			Attempts:     0,
			MaxAttempts:  5,
			CreatedAt:    now,
		},
		{
			Id:           "job-2",
			RepositoryId: uuid.NewString(),
			CommitHash:   "def456",
			Sdk:          registry.SdkGoConnectRpc,
			Status:       registry.SdkGenerationJobStatusPending,
			Attempts:     0,
			MaxAttempts:  5,
			CreatedAt:    now.Add(1 * time.Second),
		},
	}

	err := queue.EnqueueSdkGenerationJobs(t.Context(), jobs)
	require.NoError(t, err)

	fetchedJobs, err := queue.GetPendingSdkGenerationJobs(t.Context(), 2)
	require.NoError(t, err)

	assert.Equal(t, 2, len(fetchedJobs))
	assert.Equal(t, "job-1", fetchedJobs[0].Id)
	assert.Equal(t, "job-2", fetchedJobs[1].Id)
}

func TestUpdateSdkGenerationJobStatus(t *testing.T) {
	t.Run("processing to completed", func(t *testing.T) {
		queue, _, cleanup := setupQueueTestEnvironment(t)
		defer cleanup()

		now := time.Now().UTC()
		job := &registry.SdkGenerationJobDTO{
			Id:           uuid.NewString(),
			RepositoryId: uuid.NewString(),
			CommitHash:   "abc123",
			Sdk:          registry.SdkGoProtobuf,
			Status:       registry.SdkGenerationJobStatusPending,
			Attempts:     0,
			MaxAttempts:  5,
			CreatedAt:    now,
		}

		err := queue.EnqueueSdkGenerationJobs(t.Context(), []*registry.SdkGenerationJobDTO{job})
		require.NoError(t, err)

		jobs, err := queue.GetPendingSdkGenerationJobs(t.Context(), 1)
		require.NoError(t, err)
		assert.Len(t, jobs, 1)

		err = queue.UpdateSdkGenerationJobStatus(t.Context(), jobs[0].Id, registry.SdkGenerationJobStatusCompleted, nil)
		assert.NoError(t, err)
	})

	t.Run("processing to failed with error message", func(t *testing.T) {
		queue, _, cleanup := setupQueueTestEnvironment(t)
		defer cleanup()

		now := time.Now().UTC()
		job := &registry.SdkGenerationJobDTO{
			Id:           uuid.NewString(),
			RepositoryId: uuid.NewString(),
			CommitHash:   "abc123",
			Sdk:          registry.SdkGoProtobuf,
			Status:       registry.SdkGenerationJobStatusPending,
			Attempts:     0,
			MaxAttempts:  5,
			CreatedAt:    now,
		}

		err := queue.EnqueueSdkGenerationJobs(t.Context(), []*registry.SdkGenerationJobDTO{job})
		require.NoError(t, err)

		jobs, err := queue.GetPendingSdkGenerationJobs(t.Context(), 1)
		require.NoError(t, err)
		assert.Len(t, jobs, 1)

		errorMsg := "generation failed"
		err = queue.UpdateSdkGenerationJobStatus(t.Context(), jobs[0].Id, registry.SdkGenerationJobStatusFailed, &errorMsg)
		assert.NoError(t, err)
	})

	t.Run("processing to pending (retry)", func(t *testing.T) {
		queue, _, cleanup := setupQueueTestEnvironment(t)
		defer cleanup()

		now := time.Now().UTC()
		job := &registry.SdkGenerationJobDTO{
			Id:           uuid.NewString(),
			RepositoryId: uuid.NewString(),
			CommitHash:   "abc123",
			Sdk:          registry.SdkGoProtobuf,
			Status:       registry.SdkGenerationJobStatusPending,
			Attempts:     0,
			MaxAttempts:  5,
			CreatedAt:    now,
		}

		err := queue.EnqueueSdkGenerationJobs(t.Context(), []*registry.SdkGenerationJobDTO{job})
		require.NoError(t, err)

		jobs, err := queue.GetPendingSdkGenerationJobs(t.Context(), 1)
		require.NoError(t, err)
		assert.Len(t, jobs, 1)

		err = queue.UpdateSdkGenerationJobStatus(t.Context(), jobs[0].Id, registry.SdkGenerationJobStatusPending, nil)
		assert.NoError(t, err)
	})
}

func TestSdkGenerationJobQueue_StartStop(t *testing.T) {
	queue, _, cleanup := setupQueueTestEnvironment(t)
	defer cleanup()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	ctrl := gomock.NewController(t)
	mockService := registry.NewMockService(ctrl)

	mockService.EXPECT().GenerateSDK(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
	mockService.EXPECT().ProcessSdkTrigger(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil).AnyTimes()

	queue.Start(ctx, mockService, mockService, 10, 100*time.Millisecond)

	time.Sleep(200 * time.Millisecond)

	queue.Stop()
}

func TestProcessSdkGenerationJobs_Success(t *testing.T) {
	queue, _, cleanup := setupQueueTestEnvironment(t)
	defer cleanup()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	ctrl := gomock.NewController(t)
	mockService := registry.NewMockService(ctrl)

	var mu sync.Mutex
	generatedSDKs := make(map[string]bool)
	mockService.EXPECT().GenerateSDK(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, repositoryId, commitHash string, sdk registry.SDK) error {
			mu.Lock()
			generatedSDKs[repositoryId+"-"+commitHash+"-"+string(sdk)] = true
			mu.Unlock()
			return nil
		}).AnyTimes()
	mockService.EXPECT().ProcessSdkTrigger(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil).AnyTimes()

	now := time.Now().UTC()
	jobs := []*registry.SdkGenerationJobDTO{
		{
			Id:           uuid.NewString(),
			RepositoryId: "repo-1",
			CommitHash:   "abc123",
			Sdk:          registry.SdkGoProtobuf,
			Status:       registry.SdkGenerationJobStatusPending,
			Attempts:     0,
			MaxAttempts:  5,
			CreatedAt:    now,
		},
	}

	err := queue.EnqueueSdkGenerationJobs(ctx, jobs)
	require.NoError(t, err)

	queue.Start(ctx, mockService, mockService, 10, 100*time.Millisecond)
	defer queue.Stop()

	time.Sleep(500 * time.Millisecond)

	mu.Lock()
	hasGen := generatedSDKs["repo-1-abc123-GO_PROTOBUF"]
	mu.Unlock()
	assert.True(t, hasGen)

	fetchedJobs, err := queue.GetPendingSdkGenerationJobs(ctx, 10)
	require.NoError(t, err)
	assert.Equal(t, 0, len(fetchedJobs))
}

func TestProcessSdkGenerationJobs_Retry(t *testing.T) {
	queue, pool, cleanup := setupQueueTestEnvironment(t)
	defer cleanup()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	ctrl := gomock.NewController(t)
	mockService := registry.NewMockService(ctrl)

	var attemptCount atomic.Int32
	mockService.EXPECT().GenerateSDK(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, _, _ string, _ registry.SDK) error {
			attemptCount.Add(1)
			return assert.AnError
		}).AnyTimes()
	mockService.EXPECT().ProcessSdkTrigger(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil).AnyTimes()

	now := time.Now().UTC()
	jobId := uuid.NewString()
	jobs := []*registry.SdkGenerationJobDTO{
		{
			Id:           jobId,
			RepositoryId: "repo-1",
			CommitHash:   "abc123",
			Sdk:          registry.SdkGoProtobuf,
			Status:       registry.SdkGenerationJobStatusPending,
			Attempts:     0,
			MaxAttempts:  3,
			CreatedAt:    now,
		},
	}

	err := queue.EnqueueSdkGenerationJobs(ctx, jobs)
	require.NoError(t, err)

	queue.Start(ctx, mockService, mockService, 10, 100*time.Millisecond)
	defer queue.Stop()

	time.Sleep(1 * time.Second)

	var status registry.SdkGenerationJobStatus
	var errorMsg *string
	err = pool.QueryRow(ctx, "SELECT status, error_message FROM sdk_generation_jobs WHERE id = $1", jobId).Scan(&status, &errorMsg)
	require.NoError(t, err)

	assert.Equal(t, registry.SdkGenerationJobStatusFailed, status)
	assert.NotNil(t, errorMsg)
	assert.GreaterOrEqual(t, int(attemptCount.Load()), 3)
}

func TestSdkTriggerJobQueue_Lifecycle(t *testing.T) {
	repo := setupMigratedRegistry(t, "000017_create_sdk_trigger_jobs_table.up.sql")
	ctx := t.Context()
	pool := repo.GetConnectionPool()
	queue := NewSdkGenerationJobQueue(pool, repo.GetTracer())
	repository := createTestRepository(t, "trigger-jobs")
	require.NoError(t, repo.CreateRepository(ctx, repository))

	now := time.Now().UTC().Truncate(time.Microsecond)
	older := registry.SdkTriggerJobDTO{
		Id: "older", RepositoryId: repository.Id, RepoPath: repository.Path,
		Status: registry.SdkGenerationJobStatusPending, MaxAttempts: 2, CreatedAt: now.Add(-time.Minute),
	}
	newer := older
	newer.Id, newer.RepoPath, newer.CreatedAt = "newer", repository.Path+"/newer", now
	require.NoError(t, queue.EnqueueSdkTriggerJob(ctx, &newer))
	require.NoError(t, queue.EnqueueSdkTriggerJob(ctx, &older))

	t.Run("duplicate enqueue and invalid claim leave jobs pending", func(t *testing.T) {
		err := queue.EnqueueSdkTriggerJob(t.Context(), &older)
		require.Equal(t, connect.CodeInternal, connect.CodeOf(err))
		require.ErrorContains(t, err, "failed to enqueue sdk trigger job")
		jobs, err := queue.GetPendingSdkTriggerJobs(t.Context(), -1)
		require.Equal(t, connect.CodeInternal, connect.CodeOf(err))
		require.Nil(t, jobs)
	})

	t.Run("canceled operations return internal errors", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		err := queue.EnqueueSdkTriggerJob(ctx, &older)
		require.Equal(t, connect.CodeInternal, connect.CodeOf(err))
		require.ErrorContains(t, err, "failed to acquire connection")
		jobs, err := queue.GetPendingSdkTriggerJobs(ctx, 1)
		require.Equal(t, connect.CodeInternal, connect.CodeOf(err))
		require.ErrorContains(t, err, "failed to acquire connection")
		require.Nil(t, jobs)
	})

	t.Run("claims oldest first then completes or exhausts retries", func(t *testing.T) {
		ctx := t.Context()
		err := queue.UpdateSdkTriggerJobStatus(ctx, older.Id, registry.SdkGenerationJobStatusCompleted, nil)
		require.Equal(t, connect.CodeNotFound, connect.CodeOf(err))

		jobs, err := queue.GetPendingSdkTriggerJobs(ctx, 1)
		require.NoError(t, err)
		require.Len(t, jobs, 1)
		got := jobs[0]
		require.Equal(t, older.Id, got.Id)
		require.Equal(t, older.RepositoryId, got.RepositoryId)
		require.Equal(t, older.RepoPath, got.RepoPath)
		require.Equal(t, older.MaxAttempts, got.MaxAttempts)
		require.True(t, got.CreatedAt.Equal(older.CreatedAt))
		require.Equal(t, registry.SdkGenerationJobStatusProcessing, got.Status)
		require.Equal(t, 1, got.Attempts)
		require.NotNil(t, got.ProcessedAt)
		require.Nil(t, got.CompletedAt)
		require.Nil(t, got.ErrorMessage)

		ctrl := gomock.NewController(t)
		processor := registry.NewMockService(ctrl)
		checkState := func(id string, want registry.SdkGenerationJobStatus, wantAttempts int, wantError error) {
			t.Helper()
			var status registry.SdkGenerationJobStatus
			var attempts int
			var processed, completed *time.Time
			var message *string
			err := pool.QueryRow(ctx, `SELECT status, attempts, processed_at, completed_at, error_message
				FROM sdk_trigger_jobs WHERE id = $1`, id).Scan(&status, &attempts, &processed, &completed, &message)
			require.NoError(t, err)
			require.Equal(t, want, status)
			require.Equal(t, wantAttempts, attempts)
			require.NotNil(t, processed)
			if want == registry.SdkGenerationJobStatusCompleted {
				require.NotNil(t, completed)
				// PostgreSQL timestamps claims, but the worker timestamps completion.
				require.WithinRange(t, *completed, now, time.Now().UTC())
			} else {
				require.Nil(t, completed)
			}
			if wantError == nil {
				require.Nil(t, message)
			} else {
				require.NotNil(t, message)
				require.Equal(t, wantError.Error(), *message)
			}
		}

		processor.EXPECT().ProcessSdkTrigger(gomock.Any(), newer.RepositoryId, newer.RepoPath).
			Return(assert.AnError).Times(newer.MaxAttempts)
		queue.processSdkTriggerJobs(ctx, processor, 1)
		checkState(older.Id, registry.SdkGenerationJobStatusProcessing, 1, nil)
		checkState(newer.Id, registry.SdkGenerationJobStatusPending, 1, nil)
		queue.processSdkTriggerJobs(ctx, processor, 1)
		checkState(newer.Id, registry.SdkGenerationJobStatusFailed, 2, assert.AnError)

		require.NoError(t, queue.UpdateSdkTriggerJobStatus(ctx, older.Id, registry.SdkGenerationJobStatusPending, nil))
		processor.EXPECT().ProcessSdkTrigger(gomock.Any(), older.RepositoryId, older.RepoPath).Return(nil)
		queue.processSdkTriggerJobs(ctx, processor, 1)
		checkState(older.Id, registry.SdkGenerationJobStatusCompleted, 2, nil)
		queue.processSdkTriggerJobs(ctx, processor, 1)
	})
}
