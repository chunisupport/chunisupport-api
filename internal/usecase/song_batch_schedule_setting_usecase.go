package usecase

import (
	"context"
	"log/slog"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/songbatch"
)

// SongBatchScheduleSettingUsecase は楽曲バッチの定期実行設定の参照、ADMINによる切り替え、CLI起動時の判定を扱います。
// CLI は実行のたびに別プロセスで起動し、切り替え直後の実行にも反映させるため、メモリに保持せず毎回DBから読みます。
type SongBatchScheduleSettingUsecase struct {
	repo   repository.SongBatchScheduleSettingRepository
	clock  clock
	logger *slog.Logger
}

// NewSongBatchScheduleSettingUsecase は SongBatchScheduleSettingUsecase を生成します。
func NewSongBatchScheduleSettingUsecase(repo repository.SongBatchScheduleSettingRepository) *SongBatchScheduleSettingUsecase {
	return &SongBatchScheduleSettingUsecase{repo: repo, clock: systemClock{}, logger: slog.Default()}
}

// Get は現在の定期実行設定を返します。
func (u *SongBatchScheduleSettingUsecase) Get(ctx context.Context) (*entity.SongBatchScheduleSetting, error) {
	return u.repo.Find(ctx)
}

// Update はADMINが指定した定期実行の停止・再開を保存します。
// 状態が変わらない場合は、最後に切り替えた管理者・日時を残すため保存しません。
func (u *SongBatchScheduleSettingUsecase) Update(ctx context.Context, actorUserID int, paused bool) (*entity.SongBatchScheduleSetting, error) {
	setting, err := u.repo.Find(ctx)
	if err != nil {
		return nil, err
	}
	if setting.Paused == paused {
		return setting, nil
	}

	// DBのDATETIME(6)と応答の日時を一致させるため、UTCのマイクロ秒精度へ揃えます。
	now := u.clock.Now().UTC().Truncate(time.Microsecond)
	if err := setting.SetPaused(paused, actorUserID, now); err != nil {
		return nil, err
	}
	if err := u.repo.Save(ctx, setting); err != nil {
		return nil, err
	}
	u.logger.InfoContext(ctx, "楽曲バッチの定期実行設定を更新しました", "actor_user_id", actorUserID, "paused", paused)
	return setting, nil
}

// ShouldSkipCLIRun は CLI から起動した楽曲バッチを、定期実行の停止中のため実行せずに終えるべきかを返します。
// 設定を読めない場合は、停止中に実行してしまわないようエラーを返して実行させません。
func (u *SongBatchScheduleSettingUsecase) ShouldSkipCLIRun(ctx context.Context, req songbatch.RunRequest) (bool, error) {
	setting, err := u.repo.Find(ctx)
	if err != nil {
		return false, err
	}
	return setting.SkipsCLIRun(req), nil
}
