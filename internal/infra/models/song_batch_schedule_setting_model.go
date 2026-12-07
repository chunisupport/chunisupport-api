package models

import (
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
)

// SongBatchScheduleSettingModel は楽曲バッチの定期実行設定のデータベースモデルです。
type SongBatchScheduleSettingModel struct {
	ID              int       `db:"id"`
	Paused          bool      `db:"paused"`
	UpdatedByUserID *int      `db:"updated_by_user_id"`
	UpdatedAt       time.Time `db:"updated_at"`
}

// ToEntity は永続化モデルを不変条件が検証された定期実行設定へ変換します。
func (m *SongBatchScheduleSettingModel) ToEntity() (*entity.SongBatchScheduleSetting, error) {
	return entity.RestoreSongBatchScheduleSetting(m.ID, m.Paused, m.UpdatedByUserID, m.UpdatedAt)
}

// FromSongBatchScheduleSettingEntity はドメインエンティティをデータベースモデルへ変換します。
func FromSongBatchScheduleSettingEntity(setting *entity.SongBatchScheduleSetting) *SongBatchScheduleSettingModel {
	return &SongBatchScheduleSettingModel{
		ID:              setting.ID,
		Paused:          setting.Paused,
		UpdatedByUserID: setting.UpdatedByUserID,
		UpdatedAt:       setting.UpdatedAt,
	}
}
