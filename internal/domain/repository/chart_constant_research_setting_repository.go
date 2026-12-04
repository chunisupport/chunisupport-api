package repository

import (
	"context"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
)

// ChartConstantResearchSettingRepository は譜面定数調査の送信設定を集約単位で永続化します。
type ChartConstantResearchSettingRepository interface {
	Find(ctx context.Context) (*entity.ChartConstantResearchSetting, error)
	Save(ctx context.Context, setting *entity.ChartConstantResearchSetting) error
}
