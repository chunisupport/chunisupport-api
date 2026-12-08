package repository

import (
	"context"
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
		datasource, err := rows[i].ToEntity()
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

// Save はデータソース設定を既存の行へ保存します。
// 値が変わらない更新では影響行数が0になるため、行の存在を確かめてから不在を判定します。
func (r *songBatchDatasourceRepository) Save(ctx context.Context, datasource *entity.SongBatchDatasource) error {
	model := models.FromSongBatchDatasourceEntity(datasource)
	result, err := r.db.ExecContext(ctx, `
UPDATE song_batch_datasources
SET enabled = ?, location = ?, updated_by_user_id = ?, updated_at = ?
WHERE source_type = ?
`, model.Enabled, model.Location, model.UpdatedByUserID, model.UpdatedAt, model.SourceType)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected > 0 {
		return nil
	}

	var exists int
	if err := r.db.GetContext(ctx, &exists, `SELECT COUNT(*) FROM song_batch_datasources WHERE source_type = ?`, model.SourceType); err != nil {
		return err
	}
	if exists == 0 {
		return domainrepo.ErrSongBatchDatasourceNotFound
	}
	return nil
}

var _ domainrepo.SongBatchDatasourceRepository = (*songBatchDatasourceRepository)(nil)
