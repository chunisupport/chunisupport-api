package entity

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRestoreChartConstantResearchSetting(t *testing.T) {
	updatedAt := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name      string
		id        int
		updatedBy *int
		updatedAt time.Time
		wantErr   error
	}{
		{name: "更新者なしの初期状態を復元する", id: ChartConstantResearchSettingID, updatedAt: updatedAt},
		{name: "更新者ありの状態を復元する", id: ChartConstantResearchSettingID, updatedBy: new(10), updatedAt: updatedAt},
		{name: "固定ID以外は拒否する", id: 2, updatedAt: updatedAt, wantErr: ErrChartConstantResearchSettingIDInvalid},
		{name: "更新者IDが0以下なら拒否する", id: ChartConstantResearchSettingID, updatedBy: new(0), updatedAt: updatedAt, wantErr: ErrChartConstantResearchSettingUpdaterIDInvalid},
		{name: "更新日時がなければ拒否する", id: ChartConstantResearchSettingID, wantErr: ErrChartConstantResearchSettingUpdatedAtRequired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			setting, err := RestoreChartConstantResearchSetting(tt.id, true, tt.updatedBy, tt.updatedAt)

			// Then
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.True(t, setting.Enabled)
			assert.Equal(t, tt.updatedBy, setting.UpdatedByUserID)
			assert.Equal(t, tt.updatedAt, setting.UpdatedAt)
		})
	}
}

func TestChartConstantResearchSetting_SetEnabled(t *testing.T) {
	now := time.Date(2026, 12, 4, 1, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		updater int
		now     time.Time
		wantErr error
	}{
		{name: "有効状態と更新者・更新日時を記録する", updater: 10, now: now},
		{name: "更新者IDが0以下なら状態を変えない", updater: 0, now: now, wantErr: ErrChartConstantResearchSettingUpdaterIDInvalid},
		{name: "更新日時がなければ状態を変えない", updater: 10, wantErr: ErrChartConstantResearchSettingUpdatedAtRequired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			before := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
			setting, err := RestoreChartConstantResearchSetting(ChartConstantResearchSettingID, false, nil, before)
			require.NoError(t, err)

			// When
			err = setting.SetEnabled(true, tt.updater, tt.now)

			// Then
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				assert.False(t, setting.Enabled)
				assert.Nil(t, setting.UpdatedByUserID)
				assert.Equal(t, before, setting.UpdatedAt)
				return
			}
			require.NoError(t, err)
			assert.True(t, setting.Enabled)
			assert.Equal(t, new(tt.updater), setting.UpdatedByUserID)
			assert.Equal(t, tt.now, setting.UpdatedAt)
		})
	}
}
