package usecase

import (
	"context"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/gamedate"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/info"
)

// AdminUserStatisticsOutput は管理者画面に返すユーザー集計値です。
type AdminUserStatisticsOutput struct {
	TotalUsers                 int
	UsersWithPlayerData        int
	ActivePlayerDataLast30Days int
	// DailyRegistrations は直近の日別新規登録者数を、登録者がいない日も含めて古い日付順に持ちます。
	DailyRegistrations []AdminUserDailyRegistration
}

// AdminUserDailyRegistration は日本時間の1日あたりの新規登録者数です。
// Date はその日の日本時間0時です。
type AdminUserDailyRegistration struct {
	Date  time.Time
	Count int
}

// AdminUserStatisticsUsecase は管理者向けユーザー集計を取得します。
type AdminUserStatisticsUsecase interface {
	Get(ctx context.Context) (AdminUserStatisticsOutput, error)
}

type adminUserStatisticsUsecase struct {
	queryService repository.AdminUserStatisticsQueryService
	now          func() time.Time
}

// NewAdminUserStatisticsUsecase は管理者向けユーザー集計ユースケースを生成します。
func NewAdminUserStatisticsUsecase(queryService repository.AdminUserStatisticsQueryService) AdminUserStatisticsUsecase {
	return newAdminUserStatisticsUsecase(queryService, time.Now)
}

func newAdminUserStatisticsUsecase(queryService repository.AdminUserStatisticsQueryService, now func() time.Time) AdminUserStatisticsUsecase {
	return &adminUserStatisticsUsecase{queryService: queryService, now: now}
}

// Get は現在時刻から直近30日間を対象としてユーザー集計値を取得します。
// 日別新規登録者数は、今日を含む直近の日本時間の暦日を対象にします。
func (u *adminUserStatisticsUsecase) Get(ctx context.Context) (AdminUserStatisticsOutput, error) {
	now := u.now()
	activeSince := now.Add(-info.AdminUserStatisticsActivePeriod)
	today := now.In(gamedate.Location())
	registeredSince := time.Date(today.Year(), today.Month(), today.Day()-info.AdminUserStatisticsRegistrationDays+1, 0, 0, 0, 0, gamedate.Location())
	statistics, err := u.queryService.Get(ctx, activeSince, registeredSince)
	if err != nil {
		return AdminUserStatisticsOutput{}, err
	}

	return AdminUserStatisticsOutput{
		TotalUsers:                 statistics.TotalUsers,
		UsersWithPlayerData:        statistics.UsersWithPlayerData,
		ActivePlayerDataLast30Days: statistics.ActivePlayerDataLast30Days,
		DailyRegistrations:         fillDailyRegistrations(registeredSince, statistics.DailyRegistrations),
	}, nil
}

// fillDailyRegistrations は登録者がいない日を0件で補い、since から1日ずつ並べます。
// 集計結果には登録者がいた日しか無く、そのままでは推移のグラフで日付の間隔が崩れるためです。
func fillDailyRegistrations(since time.Time, registrations []repository.AdminUserDailyRegistration) []AdminUserDailyRegistration {
	counts := make(map[string]int, len(registrations))
	for _, registration := range registrations {
		counts[registration.Date.Format(time.DateOnly)] = registration.Count
	}

	filled := make([]AdminUserDailyRegistration, info.AdminUserStatisticsRegistrationDays)
	for i := range filled {
		date := since.AddDate(0, 0, i)
		filled[i] = AdminUserDailyRegistration{Date: date, Count: counts[date.Format(time.DateOnly)]}
	}
	return filled
}
