package repository

import (
	"context"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
)

// SongBatchScheduleSettingRepository は楽曲バッチの定期実行設定を集約単位で永続化します。
type SongBatchScheduleSettingRepository interface {
	Find(ctx context.Context) (*entity.SongBatchScheduleSetting, error)
	Save(ctx context.Context, setting *entity.SongBatchScheduleSetting) error
}
