package models

import (
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChartConstantResearchSettingModel_相互変換する(t *testing.T) {
	// Given
	model := &ChartConstantResearchSettingModel{
		ID:              entity.ChartConstantResearchSettingID,
		Enabled:         true,
		UpdatedByUserID: new(10),
		UpdatedAt:       time.Date(2026, 12, 4, 0, 0, 0, 123000000, time.UTC),
	}

	// When
	setting, err := model.ToEntity()
	require.NoError(t, err)
	restored := FromChartConstantResearchSettingEntity(setting)

	// Then
	assert.Equal(t, model, restored)
}

func TestChartConstantResearchSettingModel_ToEntity_不正な永続状態を拒否する(t *testing.T) {
	// Given
	model := &ChartConstantResearchSettingModel{ID: 2, UpdatedAt: time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)}

	// When
	_, err := model.ToEntity()

	// Then
	assert.ErrorIs(t, err, entity.ErrChartConstantResearchSettingIDInvalid)
}
