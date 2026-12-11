package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/infra/models"
	"github.com/jmoiron/sqlx"
)

const songBatchScheduleSettingColumns = "id, paused, updated_by_user_id, updated_at"

type songBatchScheduleSettingRepository struct {
	db *sqlx.DB
}

// NewSongBatchScheduleSettingRepository は楽曲バッチの定期実行設定リポジトリを生成します。
func NewSongBatchScheduleSettingRepository(db *sqlx.DB) domainrepo.SongBatchScheduleSettingRepository {
	return &songBatchScheduleSettingRepository{db: db}
}

// Find はsingleton行を取得し、ドメインの不変条件を検証して復元します。
func (r *songBatchScheduleSettingRepository) Find(ctx context.Context) (*entity.SongBatchScheduleSetting, error) {
	var model models.SongBatchScheduleSettingModel
	query := `SELECT ` + songBatchScheduleSettingColumns + ` FROM song_batch_schedule_setting WHERE id = ?`
	if err := r.db.GetContext(ctx, &model, query, entity.SongBatchScheduleSettingID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domainrepo.ErrSongBatchScheduleSettingNotFound
		}
		return nil, err
	}
	return model.ToEntity()
}

// Save は定期実行設定の集約全体を既存のsingleton行へ保存します。
// 値が変わらない更新では影響行数が0になるため、行の存在を確かめてから不在を判定します。
func (r *songBatchScheduleSettingRepository) Save(ctx context.Context, setting *entity.SongBatchScheduleSetting) error {
	model := models.FromSongBatchScheduleSettingEntity(setting)
	return updateExistingRow(ctx, r.db, `
UPDATE song_batch_schedule_setting
SET paused = ?, updated_by_user_id = ?, updated_at = ?
WHERE id = ?
`, []any{model.Paused, model.UpdatedByUserID, model.UpdatedAt, model.ID},
		"song_batch_schedule_setting", "id", model.ID, domainrepo.ErrSongBatchScheduleSettingNotFound)
}

var _ domainrepo.SongBatchScheduleSettingRepository = (*songBatchScheduleSettingRepository)(nil)
