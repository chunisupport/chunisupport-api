package usecase

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/songbatch"
)

// SongBatchDatasourceUsecase は楽曲バッチのデータソース設定の参照と、ADMINによる変更を扱います。
// 楽曲バッチは実行のたびにDBから設定を読むため、変更は再起動なしで次の実行から反映されます。
type SongBatchDatasourceUsecase struct {
	repo   repository.SongBatchDatasourceRepository
	clock  clock
	logger *slog.Logger
}

// NewSongBatchDatasourceUsecase は SongBatchDatasourceUsecase を生成します。
func NewSongBatchDatasourceUsecase(repo repository.SongBatchDatasourceRepository) *SongBatchDatasourceUsecase {
	return &SongBatchDatasourceUsecase{repo: repo, clock: systemClock{}, logger: slog.Default()}
}

// List は全データソースの設定を統合順に返します。
func (u *SongBatchDatasourceUsecase) List(ctx context.Context) ([]*entity.SongBatchDatasource, error) {
	return u.repo.FindAll(ctx)
}

// Update はADMINが指定したデータソースの利用有無と取得先を保存します。
// 内容が変わらない場合は、最後に変更した管理者・日時を残すため保存しません。
// 手動SQLなどで保存済みの行が壊れていても管理画面から直せるよう、対象の行だけを読み、
// 復元できない場合は初期状態から検証し直した値で上書きします。
func (u *SongBatchDatasourceUsecase) Update(ctx context.Context, actorUserID int, sourceType songbatch.DataSourceType, enabled bool, location string) (*entity.SongBatchDatasource, error) {
	// DBのDATETIME(6)と応答の日時を一致させるため、UTCのマイクロ秒精度へ揃えます。
	now := u.clock.Now().UTC().Truncate(time.Microsecond)
	target, err := u.repo.FindByType(ctx, sourceType)
	corrupted := errors.Is(err, repository.ErrSongBatchDatasourceCorrupted)
	if corrupted {
		u.logger.WarnContext(ctx, "復元できない楽曲バッチのデータソース設定を上書きします", "source", sourceType, "error", err)
		target, err = entity.RestoreSongBatchDatasource(sourceType, true, "", nil, now)
	}
	if err != nil {
		return nil, err
	}
	updated := *target
	if err := updated.Update(enabled, location, actorUserID, now); err != nil {
		return nil, err
	}
	if !corrupted && target.Enabled == updated.Enabled && target.Location == updated.Location {
		return target, nil
	}
	if err := u.repo.Save(ctx, &updated); err != nil {
		return nil, err
	}
	u.logger.InfoContext(ctx, "楽曲バッチのデータソース設定を更新しました",
		"actor_user_id", actorUserID, "source", sourceType, "enabled", enabled, "location", location)
	return &updated, nil
}
