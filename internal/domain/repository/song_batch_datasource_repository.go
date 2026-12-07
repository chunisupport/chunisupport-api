package repository

import (
	"context"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
)

// SongBatchDatasourceRepository は楽曲バッチのデータソース設定をデータソース単位で永続化します。
type SongBatchDatasourceRepository interface {
	// FindAll は全データソースの設定を、統合順（songbatch.SupportedDataSources の順）に返します。
	FindAll(ctx context.Context) ([]*entity.SongBatchDatasource, error)
	Save(ctx context.Context, datasource *entity.SongBatchDatasource) error
}
