package entity

import (
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/songbatch"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRestoreSongBatchScheduleSetting(t *testing.T) {
	updatedAt := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name      string
		id        int
		updatedBy *int
		updatedAt time.Time
		wantErr   error
	}{
		{name: "更新者なしの初期状態を復元する", id: SongBatchScheduleSettingID, updatedAt: updatedAt},
		{name: "更新者ありの状態を復元する", id: SongBatchScheduleSettingID, updatedBy: new(10), updatedAt: updatedAt},
		{name: "固定ID以外は拒否する", id: 2, updatedAt: updatedAt, wantErr: ErrSongBatchScheduleSettingIDInvalid},
		{name: "更新者IDが0以下なら拒否する", id: SongBatchScheduleSettingID, updatedBy: new(0), updatedAt: updatedAt, wantErr: ErrSongBatchScheduleSettingUpdaterIDInvalid},
		{name: "更新日時がなければ拒否する", id: SongBatchScheduleSettingID, wantErr: ErrSongBatchScheduleSettingUpdatedAtRequired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			setting, err := RestoreSongBatchScheduleSetting(tt.id, true, tt.updatedBy, tt.updatedAt)

			// Then
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.True(t, setting.Paused)
			assert.Equal(t, tt.updatedBy, setting.UpdatedByUserID)
			assert.Equal(t, tt.updatedAt, setting.UpdatedAt)
		})
	}
}

func TestSongBatchScheduleSetting_SetPaused(t *testing.T) {
	now := time.Date(2026, 12, 7, 1, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		updater int
		now     time.Time
		wantErr error
	}{
		{name: "停止状態と更新者・更新日時を記録する", updater: 10, now: now},
		{name: "更新者IDが0以下なら状態を変えない", updater: 0, now: now, wantErr: ErrSongBatchScheduleSettingUpdaterIDInvalid},
		{name: "更新日時がなければ状態を変えない", updater: 10, wantErr: ErrSongBatchScheduleSettingUpdatedAtRequired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			before := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
			setting, err := RestoreSongBatchScheduleSetting(SongBatchScheduleSettingID, false, nil, before)
			require.NoError(t, err)

			// When
			err = setting.SetPaused(true, tt.updater, tt.now)

			// Then
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				assert.False(t, setting.Paused)
				assert.Nil(t, setting.UpdatedByUserID)
				assert.Equal(t, before, setting.UpdatedAt)
				return
			}
			require.NoError(t, err)
			assert.True(t, setting.Paused)
			assert.Equal(t, new(tt.updater), setting.UpdatedByUserID)
			assert.Equal(t, tt.now, setting.UpdatedAt)
		})
	}
}

func TestSongBatchScheduleSetting_SkipsCLIRun(t *testing.T) {
	tests := []struct {
		name   string
		paused bool
		req    songbatch.RunRequest
		want   bool
	}{
		{name: "停止中は通常実行をスキップする", paused: true, req: songbatch.NewRunRequest(false, false), want: true},
		{name: "停止中はリリース日補完もスキップする", paused: true, req: songbatch.NewRunRequest(false, true), want: true},
		{name: "停止中でも大型アップデートは実行する", paused: true, req: songbatch.NewRunRequest(true, false), want: false},
		{name: "停止していなければ通常実行を実行する", paused: false, req: songbatch.NewRunRequest(false, false), want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			setting, err := RestoreSongBatchScheduleSetting(SongBatchScheduleSettingID, tt.paused, nil, time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC))
			require.NoError(t, err)

			// When
			got := setting.SkipsCLIRun(tt.req)

			// Then
			assert.Equal(t, tt.want, got)
		})
	}
}
