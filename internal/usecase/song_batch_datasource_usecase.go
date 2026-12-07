package usecase

import (
	"context"
	"fmt"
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
func (u *SongBatchDatasourceUsecase) Update(ctx context.Context, actorUserID int, sourceType songbatch.DataSourceType, enabled bool, location string) (*entity.SongBatchDatasource, error) {
	datasources, err := u.repo.FindAll(ctx)
	if err != nil {
		return nil, err
	}
	var target *entity.SongBatchDatasource
	for _, ds := range datasources {
		if ds.Type == sourceType {
			target = ds
		}
	}
	if target == nil {
		return nil, fmt.Errorf("%w: %s", repository.ErrSongBatchDatasourceNotFound, sourceType)
	}
	// 未設定の取得先に空文字が送られた場合は、内容が同じでも検証に回して拒否します。
	if target.Location != "" && target.Enabled == enabled && target.Location == location {
		return target, nil
	}

	// DBのDATETIME(6)と応答の日時を一致させるため、UTCのマイクロ秒精度へ揃えます。
	now := u.clock.Now().UTC().Truncate(time.Microsecond)
	if err := target.Update(enabled, location, actorUserID, now); err != nil {
		return nil, err
	}
	if err := u.repo.Save(ctx, target); err != nil {
		return nil, err
	}
	u.logger.InfoContext(ctx, "楽曲バッチのデータソース設定を更新しました",
		"actor_user_id", actorUserID, "source", sourceType, "enabled", enabled, "location", location)
	return target, nil
}
