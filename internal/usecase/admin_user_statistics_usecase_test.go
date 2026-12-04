package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type adminUserStatisticsQueryServiceStub struct {
	result          repository.AdminUserStatistics
	err             error
	cutoff          time.Time
	registeredSince time.Time
}

func (s *adminUserStatisticsQueryServiceStub) Get(_ context.Context, cutoff, registeredSince time.Time) (repository.AdminUserStatistics, error) {
	s.cutoff = cutoff
	s.registeredSince = registeredSince
	return s.result, s.err
}

func TestAdminUserStatisticsUsecase_Get(t *testing.T) {
	// Given
	now := time.Date(2026, 8, 1, 15, 0, 0, 0, time.FixedZone("JST", 9*60*60))
	queryService := &adminUserStatisticsQueryServiceStub{result: repository.AdminUserStatistics{
		TotalUsers:                 100,
		UsersWithPlayerData:        80,
		ActivePlayerDataLast30Days: 50,
	}}
	uc := newAdminUserStatisticsUsecase(queryService, func() time.Time { return now })

	// When
	result, err := uc.Get(context.Background())

	// Then
	require.NoError(t, err)
	assert.Equal(t, now.Add(-30*24*time.Hour), queryService.cutoff)
	assert.Equal(t, 100, result.TotalUsers)
	assert.Equal(t, 80, result.UsersWithPlayerData)
	assert.Equal(t, 50, result.ActivePlayerDataLast30Days)
}

func TestAdminUserStatisticsUsecase_Get_日別新規登録者数を直近30日分の日本時間の日付で0件の日も埋めて返す(t *testing.T) {
	// Given: 日本時間 2026-08-01 08:00（UTCでは前日）
	jst := time.FixedZone("Asia/Tokyo", 9*60*60)
	now := time.Date(2026, 7, 31, 23, 0, 0, 0, time.UTC)
	queryService := &adminUserStatisticsQueryServiceStub{result: repository.AdminUserStatistics{
		DailyRegistrations: []repository.AdminUserDailyRegistration{
			{Date: time.Date(2026, 7, 3, 0, 0, 0, 0, time.UTC), Count: 2},
			{Date: time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC), Count: 5},
		},
	}}
	uc := newAdminUserStatisticsUsecase(queryService, func() time.Time { return now })

	// When
	result, err := uc.Get(context.Background())

	// Then
	require.NoError(t, err)
	assert.True(t, time.Date(2026, 7, 3, 0, 0, 0, 0, jst).Equal(queryService.registeredSince))
	require.Len(t, result.DailyRegistrations, 30)
	assert.Equal(t, "2026-07-03", result.DailyRegistrations[0].Date.Format(time.DateOnly))
	assert.Equal(t, 2, result.DailyRegistrations[0].Count)
	assert.Equal(t, "2026-07-04", result.DailyRegistrations[1].Date.Format(time.DateOnly))
	assert.Zero(t, result.DailyRegistrations[1].Count)
	assert.Equal(t, "2026-08-01", result.DailyRegistrations[29].Date.Format(time.DateOnly))
	assert.Equal(t, 5, result.DailyRegistrations[29].Count)
}

func TestAdminUserStatisticsUsecase_Get_取得失敗を返す(t *testing.T) {
	// Given
	wantErr := errors.New("query failed")
	queryService := &adminUserStatisticsQueryServiceStub{err: wantErr}
	uc := newAdminUserStatisticsUsecase(queryService, time.Now)

	// When
	_, err := uc.Get(context.Background())

	// Then
	assert.ErrorIs(t, err, wantErr)
}
