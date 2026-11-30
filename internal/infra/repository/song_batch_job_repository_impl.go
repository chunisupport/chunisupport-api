package repository

import (
	"context"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/chunisupport/chunisupport-api/internal/infra/models"
	"github.com/jmoiron/sqlx"
)

// songBatchJobSelect は要求者のユーザー名を JOIN して取得する共通の SELECT 句です。
const songBatchJobSelect = `
SELECT
	j.id, j.mode, j.fill_missing_release_date, j.trigger_type, j.status,
	j.requested_by_user_id, u.username AS requested_by_username,
	j.started_at, j.finished_at, j.warning_count, j.error_message
FROM song_batch_jobs j
LEFT JOIN users u ON u.id = j.requested_by_user_id
`

type songBatchJobRepository struct {
	batchJobQueries[entity.SongBatchJob, models.SongBatchJobModel]
}

func NewSongBatchJobRepository(db *sqlx.DB) domainrepo.SongBatchJobRepository {
	return &songBatchJobRepository{batchJobQueries[entity.SongBatchJob, models.SongBatchJobModel]{
		db:           db,
		table:        "song_batch_jobs",
		selectSQL:    songBatchJobSelect,
		running:      string(entity.SongBatchJobStatusRunning),
		notFound:     domainrepo.ErrSongBatchJobNotFound,
		historyLimit: info.SongBatchJobHistoryLimit,
		toEntity:     (*models.SongBatchJobModel).ToEntity,
	}}
}

func (r *songBatchJobRepository) Save(ctx context.Context, job *entity.SongBatchJob) error {
	model := models.FromSongBatchJobEntity(job)
	return r.save(ctx, `
UPDATE song_batch_jobs
SET status = ?, finished_at = ?, warning_count = ?, error_message = ?
WHERE id = ? AND status = ?
`, []any{model.Status, model.FinishedAt, model.WarningCount, model.ErrorMessage, model.ID, string(entity.SongBatchJobStatusRunning)}, `
INSERT INTO song_batch_jobs (
	id, mode, fill_missing_release_date, trigger_type, status,
	requested_by_user_id, started_at, finished_at, warning_count, error_message
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`, []any{model.ID, model.Mode, model.FillMissingReleaseDate, model.TriggerType, model.Status,
		model.RequestedByUserID, model.StartedAt, model.FinishedAt, model.WarningCount, model.ErrorMessage})
}
