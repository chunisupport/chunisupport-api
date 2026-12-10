package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/songbatch"
	"github.com/chunisupport/chunisupport-api/internal/infra/models"
	"github.com/jmoiron/sqlx"
)

const songBatchDatasourceColumns = "source_type, enabled, location, updated_by_user_id, updated_at"

type songBatchDatasourceRepository struct {
	db *sqlx.DB
}

// NewSongBatchDatasourceRepository は楽曲バッチのデータソース設定リポジトリを生成します。
func NewSongBatchDatasourceRepository(db *sqlx.DB) domainrepo.SongBatchDatasourceRepository {
	return &songBatchDatasourceRepository{db: db}
}

// FindAll は全データソースの設定を統合順に返します。
// 行が欠けたまま実行すると、そのデータソースを黙って使わないことになるため、全種類がそろっていなければエラーにします。
func (r *songBatchDatasourceRepository) FindAll(ctx context.Context) ([]*entity.SongBatchDatasource, error) {
	var rows []models.SongBatchDatasourceModel
	if err := r.db.SelectContext(ctx, &rows, `SELECT `+songBatchDatasourceColumns+` FROM song_batch_datasources`); err != nil {
		return nil, err
	}
	bySourceType := make(map[songbatch.DataSourceType]*entity.SongBatchDatasource, len(rows))
	for i := range rows {
		datasource, err := restoreSongBatchDatasource(&rows[i])
		if err != nil {
			return nil, err
		}
		bySourceType[datasource.Type] = datasource
	}

	sourceTypes := songbatch.SupportedDataSources()
	datasources := make([]*entity.SongBatchDatasource, 0, len(sourceTypes))
	for _, sourceType := range sourceTypes {
		datasource, ok := bySourceType[sourceType]
		if !ok {
			return nil, fmt.Errorf("%w: %s", domainrepo.ErrSongBatchDatasourceNotFound, sourceType)
		}
		datasources = append(datasources, datasource)
	}
	return datasources, nil
}

// FindByType は指定したデータソースの設定だけを返します。
func (r *songBatchDatasourceRepository) FindByType(ctx context.Context, sourceType songbatch.DataSourceType) (*entity.SongBatchDatasource, error) {
	var row models.SongBatchDatasourceModel
	if err := r.db.GetContext(ctx, &row, `SELECT `+songBatchDatasourceColumns+` FROM song_batch_datasources WHERE source_type = ?`, string(sourceType)); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: %s", domainrepo.ErrSongBatchDatasourceNotFound, sourceType)
		}
		return nil, err
	}
	return restoreSongBatchDatasource(&row)
}

// restoreSongBatchDatasource は保存済みの行をエンティティへ復元します。
// 復元の失敗はDB側の異常のため、入力値の検証エラーと区別できるよう専用エラーで包みます。
func restoreSongBatchDatasource(row *models.SongBatchDatasourceModel) (*entity.SongBatchDatasource, error) {
	datasource, err := row.ToEntity()
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", domainrepo.ErrSongBatchDatasourceCorrupted, row.SourceType, err)
	}
	return datasource, nil
}

// Save はデータソース設定を既存の行へ保存します。
// 値が変わらない更新では影響行数が0になるため、行の存在を確かめてから不在を判定します。
func (r *songBatchDatasourceRepository) Save(ctx context.Context, datasource *entity.SongBatchDatasource) error {
	model := models.FromSongBatchDatasourceEntity(datasource)
	return updateExistingRow(ctx, r.db, `
UPDATE song_batch_datasources
SET enabled = ?, location = ?, updated_by_user_id = ?, updated_at = ?
WHERE source_type = ?
`, []any{model.Enabled, model.Location, model.UpdatedByUserID, model.UpdatedAt, model.SourceType},
		"song_batch_datasources", "source_type", model.SourceType, domainrepo.ErrSongBatchDatasourceNotFound)
}

var _ domainrepo.SongBatchDatasourceRepository = (*songBatchDatasourceRepository)(nil)
