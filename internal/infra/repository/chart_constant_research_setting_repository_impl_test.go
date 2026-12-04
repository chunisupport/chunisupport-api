package repository

import (
	"context"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChartConstantResearchSettingRepository_Find_初期状態は無効(t *testing.T) {
	// Given
	db := mysqltest.NewDatabase(t, "")
	repo := NewChartConstantResearchSettingRepository(db)

	// When
	setting, err := repo.Find(context.Background())

	// Then
	require.NoError(t, err)
	assert.Equal(t, entity.ChartConstantResearchSettingID, setting.ID)
	assert.False(t, setting.Enabled)
	assert.Nil(t, setting.UpdatedByUserID)
}

func TestChartConstantResearchSettingRepository_Find_行が存在しない場合は専用エラーを返す(t *testing.T) {
	// Given
	db := mysqltest.NewDatabase(t, "")
	_, err := db.Exec(`DELETE FROM chart_constant_research_setting`)
	require.NoError(t, err)
	repo := NewChartConstantResearchSettingRepository(db)

	// When
	_, err = repo.Find(context.Background())

	// Then
	assert.ErrorIs(t, err, domainrepo.ErrChartConstantResearchSettingNotFound)
}

func TestChartConstantResearchSettingRepository_Save(t *testing.T) {
	// Given
	db := mysqltest.NewDatabase(t, "")
	seedUsers(t, db, 10)
	repo := NewChartConstantResearchSettingRepository(db)
	setting, err := repo.Find(context.Background())
	require.NoError(t, err)
	updatedAt := time.Date(2026, 12, 4, 1, 2, 3, 456000000, time.UTC)
	require.NoError(t, setting.SetEnabled(true, 10, updatedAt))

	// When
	err = repo.Save(context.Background(), setting)

	// Then
	require.NoError(t, err)
	saved, err := repo.Find(context.Background())
	require.NoError(t, err)
	assert.True(t, saved.Enabled)
	assert.Equal(t, new(10), saved.UpdatedByUserID)
	assert.Equal(t, updatedAt, saved.UpdatedAt)
}

func TestChartConstantResearchSettingRepository_Save_行が存在しない場合は専用エラーを返す(t *testing.T) {
	// Given
	db := mysqltest.NewDatabase(t, "")
	repo := NewChartConstantResearchSettingRepository(db)
	setting, err := repo.Find(context.Background())
	require.NoError(t, err)
	_, err = db.Exec(`DELETE FROM chart_constant_research_setting`)
	require.NoError(t, err)

	// When
	err = repo.Save(context.Background(), setting)

	// Then
	assert.ErrorIs(t, err, domainrepo.ErrChartConstantResearchSettingNotFound)
}
