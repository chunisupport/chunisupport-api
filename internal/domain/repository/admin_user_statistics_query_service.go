package repository

import (
	"context"
	"time"
)

// AdminUserStatistics は管理者画面に表示するユーザー集計値です。
type AdminUserStatistics struct {
	TotalUsers                 int
	UsersWithPlayerData        int
	ActivePlayerDataLast30Days int
	// DailyRegistrations は登録者がいた日だけを日付の古い順に持ちます。
	DailyRegistrations []AdminUserDailyRegistration
}

// AdminUserDailyRegistration は日本時間の1日あたりの新規登録者数です。
// Date は年月日だけが意味を持ちます。
type AdminUserDailyRegistration struct {
	Date  time.Time
	Count int
}

// AdminUserStatisticsQueryService は管理者向けユーザー集計の読み取りを提供します。
type AdminUserStatisticsQueryService interface {
	// Get は activeSince 以降に更新されたプレイヤーデータ数と、registeredSince 以降の日別新規登録者数を含めて集計します。
	Get(ctx context.Context, activeSince, registeredSince time.Time) (AdminUserStatistics, error)
}
