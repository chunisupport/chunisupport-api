package entity

import (
	"strings"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/songbatch"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRestoreSongBatchDatasource(t *testing.T) {
	updatedAt := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name       string
		sourceType songbatch.DataSourceType
		enabled    bool
		location   string
		updatedBy  *int
		updatedAt  time.Time
		wantErr    error
	}{
		{name: "取得先が未設定の初期状態を復元する", sourceType: songbatch.DataSourceOfficial, enabled: true, updatedAt: updatedAt},
		{name: "止めた補完データソースを復元する", sourceType: songbatch.DataSourceOtogeDb, location: "https://example.com/a.json", updatedBy: new(10), updatedAt: updatedAt},
		{name: "未定義のデータソースは拒否する", sourceType: "unknown", enabled: true, updatedAt: updatedAt, wantErr: songbatch.ErrInvalidDataSourceType},
		{name: "止められないデータソースが止まっていれば拒否する", sourceType: songbatch.DataSourceOfficial, updatedAt: updatedAt, wantErr: ErrSongBatchDatasourceCannotBeDisabled},
		{name: "形式の合わない取得先は拒否する", sourceType: songbatch.DataSourceMainframe, enabled: true, location: "https://example.com", updatedAt: updatedAt, wantErr: ErrSongBatchDatasourceLocationInvalid},
		{name: "更新者IDが0以下なら拒否する", sourceType: songbatch.DataSourceOfficial, enabled: true, updatedBy: new(0), updatedAt: updatedAt, wantErr: ErrSongBatchDatasourceUpdaterIDInvalid},
		{name: "更新日時がなければ拒否する", sourceType: songbatch.DataSourceOfficial, enabled: true, wantErr: ErrSongBatchDatasourceUpdatedAtRequired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			ds, err := RestoreSongBatchDatasource(tt.sourceType, tt.enabled, tt.location, tt.updatedBy, tt.updatedAt)

			// Then
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, &SongBatchDatasource{Type: tt.sourceType, Enabled: tt.enabled, Location: tt.location, UpdatedByUserID: tt.updatedBy, UpdatedAt: tt.updatedAt}, ds)
		})
	}
}

func TestSongBatchDatasource_Update(t *testing.T) {
	now := time.Date(2026, 12, 7, 1, 0, 0, 0, time.UTC)
	tests := []struct {
		name       string
		sourceType songbatch.DataSourceType
		enabled    bool
		location   string
		updater    int
		now        time.Time
		wantErr    error
	}{
		{name: "URLの取得先を設定する", sourceType: songbatch.DataSourceOfficial, enabled: true, location: "https://example.com/music.json", updater: 10, now: now},
		{name: "HTTPのURLも受け付ける", sourceType: songbatch.DataSourceSt1027, enabled: true, location: "http://localhost:8080/a.json", updater: 10, now: now},
		{name: "スプレッドシートIDを設定して止める", sourceType: songbatch.DataSourceMainframe, enabled: false, location: "1AbC-d_E", updater: 10, now: now},
		{name: "止められないデータソースは止められない", sourceType: songbatch.DataSourceOfficial, enabled: false, location: "https://example.com/music.json", updater: 10, now: now, wantErr: ErrSongBatchDatasourceCannotBeDisabled},
		{name: "取得先を空にはできない", sourceType: songbatch.DataSourceOfficial, enabled: true, updater: 10, now: now, wantErr: ErrSongBatchDatasourceLocationInvalid},
		{name: "HTTP以外のスキームは拒否する", sourceType: songbatch.DataSourceOfficial, enabled: true, location: "file:///etc/passwd", updater: 10, now: now, wantErr: ErrSongBatchDatasourceLocationInvalid},
		{name: "ホストのないURLは拒否する", sourceType: songbatch.DataSourceOfficial, enabled: true, location: "https:///a.json", updater: 10, now: now, wantErr: ErrSongBatchDatasourceLocationInvalid},
		{name: "シートIDが未設定でも追加楽曲を止められる", sourceType: songbatch.DataSourceAdditionalSongs, enabled: false, updater: 10, now: now},
		{name: "取得先が未設定でも追加楽曲以外の止められるデータソースを止められる", sourceType: songbatch.DataSourceMainframe, enabled: false, updater: 10, now: now},
		{name: "追加楽曲を有効にするにはシートIDが必要", sourceType: songbatch.DataSourceAdditionalSongs, enabled: true, updater: 10, now: now, wantErr: ErrSongBatchDatasourceLocationInvalid},
		{name: "スプレッドシートIDに区切り文字は使えない", sourceType: songbatch.DataSourceAdditionalSongs, enabled: true, location: "abc/def", updater: 10, now: now, wantErr: ErrSongBatchDatasourceLocationInvalid},
		{name: "最大文字数ちょうどの取得先は受け付ける", sourceType: songbatch.DataSourceMainframe, enabled: true, location: strings.Repeat("a", SongBatchDatasourceLocationMaxLength), updater: 10, now: now},
		{name: "ホスト名のないURLは拒否する", sourceType: songbatch.DataSourceOfficial, enabled: true, location: "https://:8080/a.json", updater: 10, now: now, wantErr: ErrSongBatchDatasourceLocationInvalid},
		{name: "空白を含むURLは拒否する", sourceType: songbatch.DataSourceOfficial, enabled: true, location: "https://example.com/music.json ", updater: 10, now: now, wantErr: ErrSongBatchDatasourceLocationInvalid},
		{name: "認証情報を含むURLは拒否する", sourceType: songbatch.DataSourceOfficial, enabled: true, location: "https://user:pass@example.com/music.json", updater: 10, now: now, wantErr: ErrSongBatchDatasourceLocationInvalid},
		{name: "最大文字数を超える取得先は拒否する", sourceType: songbatch.DataSourceMainframe, enabled: true, location: strings.Repeat("a", SongBatchDatasourceLocationMaxLength+1), updater: 10, now: now, wantErr: ErrSongBatchDatasourceLocationInvalid},
		{name: "更新者IDが0以下なら拒否する", sourceType: songbatch.DataSourceOfficial, enabled: true, location: "https://example.com/music.json", updater: 0, now: now, wantErr: ErrSongBatchDatasourceUpdaterIDInvalid},
		{name: "更新日時がなければ拒否する", sourceType: songbatch.DataSourceOfficial, enabled: true, location: "https://example.com/music.json", updater: 10, wantErr: ErrSongBatchDatasourceUpdatedAtRequired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			before := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
			ds, err := RestoreSongBatchDatasource(tt.sourceType, true, "", nil, before)
			require.NoError(t, err)

			// When
			err = ds.Update(tt.enabled, tt.location, tt.updater, tt.now)

			// Then
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				assert.Equal(t, &SongBatchDatasource{Type: tt.sourceType, Enabled: true, UpdatedAt: before}, ds)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, &SongBatchDatasource{Type: tt.sourceType, Enabled: tt.enabled, Location: tt.location, UpdatedByUserID: new(tt.updater), UpdatedAt: tt.now}, ds)
		})
	}
}
