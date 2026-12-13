package info

import "time"

const (
	ChunirecDateMinimumSyncCharts = 10
	ChunirecDateMaxUserNameLength = 64
	// ChunirecDateMusicCacheTTL は利用者に依存しない楽曲一覧を使い回す期間。
	ChunirecDateMusicCacheTTL = 6 * time.Hour
	// ChunirecDateRecordsCacheTTL はプレビューから確定までの再取得を避けるため記録を使い回す期間。
	ChunirecDateRecordsCacheTTL = 15 * time.Minute
	// ChunirecAPIRateLimitWindow は chunirec API の上限（120回/15分）の集計期間。
	// 429 にリセット時刻が付かない場合や、リセット時刻が不自然な場合は、この期間を基準に呼び出しを止める。
	ChunirecAPIRateLimitWindow = 15 * time.Minute
	// ChunirecDateRateLimitRequests と ChunirecDateRateLimitWindow は補正APIの利用者ごとの上限。
	// chunirec API の上限は全利用者で共有するため、1人で使い切れないよう制限する（1回の補正はプレビューと確定の2回）。
	ChunirecDateRateLimitRequests = 6
	ChunirecDateRateLimitWindow   = 15 * time.Minute
)
