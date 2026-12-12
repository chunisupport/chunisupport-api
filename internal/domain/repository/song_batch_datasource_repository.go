package repository

import (
	"context"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/songbatch"
)

// SongBatchDatasourceRepository は楽曲バッチのデータソース設定をデータソース単位で永続化します。
type SongBatchDatasourceRepository interface {
	// FindAll は全データソースの設定を、統合順（songbatch.SupportedDataSources の順）に返します。
	FindAll(ctx context.Context) ([]*entity.SongBatchDatasource, error)
	// FindByType は指定したデータソースの設定だけを返します。
	// 他のデータソースの行が壊れていても、対象の参照・更新を妨げないために使います。
	FindByType(ctx context.Context, sourceType songbatch.DataSourceType) (*entity.SongBatchDatasource, error)
	Save(ctx context.Context, datasource *entity.SongBatchDatasource) error
}
