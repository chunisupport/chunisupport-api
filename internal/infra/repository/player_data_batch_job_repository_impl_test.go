package repository

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/username/usernametest"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupPlayerDataBatchJobRepositoryDB(t *testing.T) *sqlx.DB {
	t.Helper()

	db := mysqltest.NewDatabase(t, "")

	_, err := db.Exec(`
		INSERT INTO users (id, username) VALUES (10, 'adminuser');
	`)
	require.NoError(t, err)

	return db
}

var playerDataBatchJobRepoStartedAt = time.Date(2026, 9, 28, 3, 0, 0, 0, time.UTC)

func TestPlayerDataBatchJobRepository_SaveAndFindByID(t *testing.T) {
	finishedAt := playerDataBatchJobRepoStartedAt.Add(5 * time.Minute)
	requester := entity.BatchJobRequester{UserID: 10, Username: usernametest.New(t, "adminuser")}

	tests := []struct {
		name   string
		newJob func() *entity.BatchJob
	}{
		{
			name: "CLIから開始した実行中のジョブを保存して取得できる",
			newJob: func() *entity.BatchJob {
				return entity.StartBatchJobFromCLI(uuid.NewV4(), playerDataBatchJobRepoStartedAt)
			},
		},
		{
			name: "管理画面から開始して失敗したジョブを要求者付きで取得できる",
			newJob: func() *entity.BatchJob {
				job := entity.StartBatchJobFromAdmin(uuid.NewV4(), requester, playerDataBatchJobRepoStartedAt)
				require.NoError(t, job.Fail("update player: deadlock", finishedAt))
				return job
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			db := setupPlayerDataBatchJobRepositoryDB(t)
			repo := NewPlayerDataBatchJobRepository(db)
			job := tt.newJob()

			// When
			require.NoError(t, repo.Save(context.Background(), job))
			found, err := repo.FindByID(context.Background(), job.ID())

			// Then
			require.NoError(t, err)
			assert.Equal(t, job, found)
		})
	}
}

func TestPlayerDataBatchJobRepository_Save_既存ジョブを更新する(t *testing.T) {
	// Given
	db := setupPlayerDataBatchJobRepositoryDB(t)
	repo := NewPlayerDataBatchJobRepository(db)
	job := entity.StartBatchJobFromCLI(uuid.NewV4(), playerDataBatchJobRepoStartedAt)
	require.NoError(t, repo.Save(context.Background(), job))
	require.NoError(t, job.Complete(playerDataBatchJobRepoStartedAt.Add(time.Minute)))

	// When
	err := repo.Save(context.Background(), job)

	// Then
	require.NoError(t, err)
	found, err := repo.FindByID(context.Background(), job.ID())
	require.NoError(t, err)
	assert.Equal(t, entity.BatchJobStatusSucceeded, found.Status())
	var count int
	require.NoError(t, db.Get(&count, `SELECT COUNT(*) FROM player_data_batch_jobs`))
	assert.Equal(t, 1, count)
}

func TestPlayerDataBatchJobRepository_Save_終了済みのジョブは上書きしない(t *testing.T) {
	// Given: 取り残されたジョブとして中断扱いにした行
	db := setupPlayerDataBatchJobRepositoryDB(t)
	repo := NewPlayerDataBatchJobRepository(db)
	id := uuid.NewV4()
	orphan := entity.StartBatchJobFromCLI(id, playerDataBatchJobRepoStartedAt)
	require.NoError(t, repo.Save(context.Background(), orphan))
	require.NoError(t, orphan.Interrupt("", playerDataBatchJobRepoStartedAt.Add(time.Hour)))
	require.NoError(t, repo.Save(context.Background(), orphan))
	late := entity.StartBatchJobFromCLI(id, playerDataBatchJobRepoStartedAt)
	require.NoError(t, late.Complete(playerDataBatchJobRepoStartedAt.Add(2*time.Hour)))

	// When: ロックを失った元のプロセスが後から成功を記録しようとする
	err := repo.Save(context.Background(), late)

	// Then
	assert.Error(t, err)
	found, err := repo.FindByID(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, entity.BatchJobStatusInterrupted, found.Status())
}

func TestPlayerDataBatchJobRepository_Save_上限を超えた古いジョブを削除する(t *testing.T) {
	// Given: 上限件数まで保存済み
	db := setupPlayerDataBatchJobRepositoryDB(t)
	repo := NewPlayerDataBatchJobRepository(db)
	var oldestID uuid.UUID
	for i := range info.PlayerDataBatchJobHistoryLimit {
		startedAt := playerDataBatchJobRepoStartedAt.Add(time.Duration(i) * time.Hour)
		job := entity.StartBatchJobFromCLI(uuid.NewV4(), startedAt)
		require.NoError(t, job.Complete(startedAt.Add(time.Minute)))
		require.NoError(t, repo.Save(context.Background(), job))
		if i == 0 {
			oldestID = job.ID()
		}
	}
	newest := entity.StartBatchJobFromCLI(uuid.NewV4(), playerDataBatchJobRepoStartedAt.Add(time.Duration(info.PlayerDataBatchJobHistoryLimit)*time.Hour))

	// When
	err := repo.Save(context.Background(), newest)

	// Then
	require.NoError(t, err)
	var count int
	require.NoError(t, db.Get(&count, `SELECT COUNT(*) FROM player_data_batch_jobs`))
	assert.Equal(t, info.PlayerDataBatchJobHistoryLimit, count)
	_, err = repo.FindByID(context.Background(), oldestID)
	assert.ErrorIs(t, err, domainrepo.ErrPlayerDataBatchJobNotFound)
	_, err = repo.FindByID(context.Background(), newest.ID())
	assert.NoError(t, err)
}

func TestPlayerDataBatchJobRepository_FindByID_存在しない場合は専用エラーを返す(t *testing.T) {
	// Given
	db := setupPlayerDataBatchJobRepositoryDB(t)
	repo := NewPlayerDataBatchJobRepository(db)

	// When
	_, err := repo.FindByID(context.Background(), uuid.NewV4())

	// Then
	assert.ErrorIs(t, err, domainrepo.ErrPlayerDataBatchJobNotFound)
}

func TestPlayerDataBatchJobRepository_FindRunning(t *testing.T) {
	// Given
	db := setupPlayerDataBatchJobRepositoryDB(t)
	repo := NewPlayerDataBatchJobRepository(db)
	running := entity.StartBatchJobFromCLI(uuid.NewV4(), playerDataBatchJobRepoStartedAt)
	finished := entity.StartBatchJobFromCLI(uuid.NewV4(), playerDataBatchJobRepoStartedAt)
	require.NoError(t, finished.Complete(playerDataBatchJobRepoStartedAt.Add(time.Minute)))
	require.NoError(t, repo.Save(context.Background(), running))
	require.NoError(t, repo.Save(context.Background(), finished))

	// When
	jobs, err := repo.FindRunning(context.Background())

	// Then
	require.NoError(t, err)
	require.Len(t, jobs, 1)
	assert.Equal(t, running.ID(), jobs[0].ID())
}

func TestPlayerDataBatchJobRepository_ListRecent_開始日時の新しい順に件数を制限して返す(t *testing.T) {
	// Given
	db := setupPlayerDataBatchJobRepositoryDB(t)
	repo := NewPlayerDataBatchJobRepository(db)
	var ids []uuid.UUID
	for i := range 3 {
		job := entity.StartBatchJobFromCLI(uuid.NewV4(), playerDataBatchJobRepoStartedAt.Add(time.Duration(i)*time.Hour))
		require.NoError(t, repo.Save(context.Background(), job))
		ids = append(ids, job.ID())
	}

	// When
	jobs, err := repo.ListRecent(context.Background(), 2)

	// Then
	require.NoError(t, err)
	require.Len(t, jobs, 2)
	assert.Equal(t, ids[2], jobs[0].ID())
	assert.Equal(t, ids[1], jobs[1].ID())
}

func TestPlayerDataBatchJobRepository_要求者が削除された場合は要求者なしで復元する(t *testing.T) {
	// Given
	db := setupPlayerDataBatchJobRepositoryDB(t)
	repo := NewPlayerDataBatchJobRepository(db)
	requester := entity.BatchJobRequester{UserID: 10, Username: usernametest.New(t, "adminuser")}
	job := entity.StartBatchJobFromAdmin(uuid.NewV4(), requester, playerDataBatchJobRepoStartedAt)
	require.NoError(t, repo.Save(context.Background(), job))
	// MySQL の ON DELETE SET NULL 相当
	_, err := db.Exec(`UPDATE player_data_batch_jobs SET requested_by_user_id = NULL`)
	require.NoError(t, err)

	// When
	found, err := repo.FindByID(context.Background(), job.ID())

	// Then
	require.NoError(t, err)
	assert.Equal(t, entity.BatchJobTriggerAdmin, found.Trigger())
	assert.Nil(t, found.Requester())
}
