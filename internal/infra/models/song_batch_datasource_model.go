package models

import (
	"database/sql"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/songbatch"
)

// SongBatchDatasourceModel は楽曲バッチのデータソース設定のデータベースモデルです。
type SongBatchDatasourceModel struct {
	SourceType      string         `db:"source_type"`
	Enabled         bool           `db:"enabled"`
	Location        sql.NullString `db:"location"`
	UpdatedByUserID *int           `db:"updated_by_user_id"`
	UpdatedAt       time.Time      `db:"updated_at"`
}

// ToEntity は永続化モデルを不変条件が検証されたデータソース設定へ変換します。
// 未設定の取得先（NULL）はエンティティでは空文字として扱います。
func (m *SongBatchDatasourceModel) ToEntity() (*entity.SongBatchDatasource, error) {
	return entity.RestoreSongBatchDatasource(songbatch.DataSourceType(m.SourceType), m.Enabled, m.Location.String, m.UpdatedByUserID, m.UpdatedAt)
}

// FromSongBatchDatasourceEntity はドメインエンティティをデータベースモデルへ変換します。
func FromSongBatchDatasourceEntity(datasource *entity.SongBatchDatasource) *SongBatchDatasourceModel {
	return &SongBatchDatasourceModel{
		SourceType:      string(datasource.Type),
		Enabled:         datasource.Enabled,
		Location:        sql.NullString{String: datasource.Location, Valid: datasource.Location != ""},
		UpdatedByUserID: datasource.UpdatedByUserID,
		UpdatedAt:       datasource.UpdatedAt,
	}
}
