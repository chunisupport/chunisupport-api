package info

import "time"

const (
	ChunirecDateMinimumSyncCharts = 10
	ChunirecDateMaxTokenLength    = 256
	// ChunirecDateMusicCacheTTL は利用者に依存しない楽曲一覧を使い回す期間。
	ChunirecDateMusicCacheTTL = 6 * time.Hour
	// ChunirecDateRecordsCacheTTL はプレビューから確定までの再取得を避けるため記録を使い回す期間。
	ChunirecDateRecordsCacheTTL = 15 * time.Minute
	// ChunirecAPIRateLimitWindow は chunirec API の上限（120回/15分）および自主規制の集計期間。
	// 429 にリセット時刻が付かない場合や、リセット時刻が不自然な場合も、この期間を基準に再試行時刻を決める。
	ChunirecAPIRateLimitWindow = 15 * time.Minute
	// ChunirecAPIGlobalMaxRequests は ChuniSupport 全体で集計期間内に chunirec API へ送信する自主上限。
	// 利用者自身のトークンを使う場合でも、サーバー側で総流量を絞って相手サーバーへの負荷集中を防ぐ。
	ChunirecAPIGlobalMaxRequests = 60
	// ChunirecAPIRequestInterval は chunirec API への連続送信を避けるための最小間隔。
	ChunirecAPIRequestInterval = time.Second
	// ChunirecAPIUserAgent は chunirec API 呼び出し時に名乗る User-Agent。
	ChunirecAPIUserAgent = "chunisupport-api/1.0"
	// ChunirecDateRateLimitRequests と ChunirecDateRateLimitWindow は補正APIの利用者ごとの上限。
	// 全体の自主上限を1人で使い切れないよう制限する（1回の補正はプレビューと確定の2回）。
	ChunirecDateRateLimitRequests = 6
	ChunirecDateRateLimitWindow   = 15 * time.Minute
	// ChunirecDateConcurrencyPerClient と ChunirecDateConcurrencyGlobal は補正API専用の同時実行上限。
	// 外部の chunirec API 遅延時に他の重い処理の同時実行枠を枯渇させないよう独立させる。
	ChunirecDateConcurrencyPerClient = 2
	ChunirecDateConcurrencyGlobal    = 2
)
