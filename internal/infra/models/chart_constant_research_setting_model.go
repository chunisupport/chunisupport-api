package models

import (
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
)

// ChartConstantResearchSettingModel は譜面定数調査の送信設定のデータベースモデルです。
type ChartConstantResearchSettingModel struct {
	ID              int       `db:"id"`
	Enabled         bool      `db:"enabled"`
	UpdatedByUserID *int      `db:"updated_by_user_id"`
	UpdatedAt       time.Time `db:"updated_at"`
}

// ToEntity は永続化モデルを不変条件が検証された送信設定へ変換します。
func (m *ChartConstantResearchSettingModel) ToEntity() (*entity.ChartConstantResearchSetting, error) {
	return entity.RestoreChartConstantResearchSetting(m.ID, m.Enabled, m.UpdatedByUserID, m.UpdatedAt)
}

// FromChartConstantResearchSettingEntity はドメインエンティティをデータベースモデルへ変換します。
func FromChartConstantResearchSettingEntity(setting *entity.ChartConstantResearchSetting) *ChartConstantResearchSettingModel {
	return &ChartConstantResearchSettingModel{
		ID:              setting.ID,
		Enabled:         setting.Enabled,
		UpdatedByUserID: setting.UpdatedByUserID,
		UpdatedAt:       setting.UpdatedAt,
	}
}
