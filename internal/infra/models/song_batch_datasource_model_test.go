package models

import (
	"database/sql"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/songbatch"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSongBatchDatasourceModel_相互変換する(t *testing.T) {
	tests := []struct {
		name  string
		model *SongBatchDatasourceModel
	}{
		{
			name: "取得先が設定済み",
			model: &SongBatchDatasourceModel{
				SourceType:      string(songbatch.DataSourceMainframe),
				Enabled:         false,
				Location:        sql.NullString{String: "sheet-id", Valid: true},
				UpdatedByUserID: new(10),
				UpdatedAt:       time.Date(2026, 12, 7, 0, 0, 0, 123000000, time.UTC),
			},
		},
		{
			name: "取得先が未設定のNULL",
			model: &SongBatchDatasourceModel{
				SourceType: string(songbatch.DataSourceOfficial),
				Enabled:    true,
				UpdatedAt:  time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC),
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			datasource, err := tt.model.ToEntity()
			require.NoError(t, err)
			restored := FromSongBatchDatasourceEntity(datasource)

			// Then
			assert.Equal(t, tt.model, restored)
		})
	}
}

func TestSongBatchDatasourceModel_ToEntity_不正な永続状態を拒否する(t *testing.T) {
	// Given
	model := &SongBatchDatasourceModel{SourceType: string(songbatch.DataSourceOfficial), Enabled: false, UpdatedAt: time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)}

	// When
	_, err := model.ToEntity()

	// Then
	assert.ErrorIs(t, err, entity.ErrSongBatchDatasourceCannotBeDisabled)
}
