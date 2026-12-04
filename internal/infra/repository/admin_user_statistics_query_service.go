package repository

import (
	"context"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/gamedate"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/jmoiron/sqlx"
)

type adminUserStatisticsQueryService struct {
	db *sqlx.DB
}

// NewAdminUserStatisticsQueryService は管理者向けユーザー集計の読み取りサービスを生成します。
func NewAdminUserStatisticsQueryService(db *sqlx.DB) domainrepo.AdminUserStatisticsQueryService {
	return &adminUserStatisticsQueryService{db: db}
}

// Get はユーザー数、プレイヤーデータ連携数、期間内のデータ取得数を1回で、日別新規登録者数をもう1回のDBアクセスで集計します。
func (s *adminUserStatisticsQueryService) Get(ctx context.Context, activeSince, registeredSince time.Time) (domainrepo.AdminUserStatistics, error) {
	const query = `
		SELECT
			(SELECT COUNT(*) FROM users) AS total_users,
			(SELECT COUNT(*) FROM users WHERE player_id IS NOT NULL) AS users_with_player_data,
			(SELECT COUNT(*) FROM players WHERE data_collected_at >= ?) AS active_player_data_last_30_days
	`

	var row struct {
		TotalUsers                 int `db:"total_users"`
		UsersWithPlayerData        int `db:"users_with_player_data"`
		ActivePlayerDataLast30Days int `db:"active_player_data_last_30_days"`
	}
	if err := s.db.GetContext(ctx, &row, query, activeSince); err != nil {
		return domainrepo.AdminUserStatistics{}, err
	}

	dailyRegistrations, err := s.dailyRegistrations(ctx, registeredSince)
	if err != nil {
		return domainrepo.AdminUserStatistics{}, err
	}

	return domainrepo.AdminUserStatistics{
		TotalUsers:                 row.TotalUsers,
		UsersWithPlayerData:        row.UsersWithPlayerData,
		ActivePlayerDataLast30Days: row.ActivePlayerDataLast30Days,
		DailyRegistrations:         dailyRegistrations,
	}, nil
}

// dailyRegistrations は registeredSince 以降の新規登録者数を日本時間の日付ごとに集計します。
// DBセッションはUTCなので、日本時間の時差を足してから日付を取ります。
func (s *adminUserStatisticsQueryService) dailyRegistrations(ctx context.Context, registeredSince time.Time) ([]domainrepo.AdminUserDailyRegistration, error) {
	const query = `
		SELECT DATE(created_at + INTERVAL ? SECOND) AS registered_on, COUNT(*) AS registrations
		FROM users
		WHERE created_at >= ?
		GROUP BY registered_on
		ORDER BY registered_on
	`

	_, offset := registeredSince.In(gamedate.Location()).Zone()
	var rows []struct {
		RegisteredOn  time.Time `db:"registered_on"`
		Registrations int       `db:"registrations"`
	}
	if err := s.db.SelectContext(ctx, &rows, query, offset, registeredSince); err != nil {
		return nil, err
	}

	registrations := make([]domainrepo.AdminUserDailyRegistration, len(rows))
	for i, row := range rows {
		registrations[i] = domainrepo.AdminUserDailyRegistration{Date: row.RegisteredOn, Count: row.Registrations}
	}
	return registrations, nil
}
