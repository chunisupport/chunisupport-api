package entity

import (
	"errors"
	"time"
)

var (
	ErrChunirecDateToken  = errors.New("invalid chunirec token")
	ErrChunirecDateSource = errors.New("chunirec records unavailable")
)

// ChunirecDateRateLimitError は chunirec API 向けの流量上限に達したことを表す。
// 全体の自主上限または chunirec 側の上限に達したため、利用者に再試行できる時刻を伝える。
type ChunirecDateRateLimitError struct {
	RetryAt time.Time
}

func (e *ChunirecDateRateLimitError) Error() string {
	return "chunirec api rate limit exceeded until " + e.RetryAt.UTC().Format(time.RFC3339)
}

type ChunirecDateRecord struct {
	Title, Difficulty, Attribute            string
	Notes, Score                            int
	Clear, FullCombo, AllJustice, FullChain bool
	UpdatedAt                               time.Time
}

type ChunirecDateChart struct {
	ChartID                          int
	Worldsend                        bool
	ID, Title, Difficulty, Attribute string
	Notes                            int
}

type ChunirecDateStored struct {
	ChartID                         int
	Worldsend, History              bool
	Score                           int
	ClearLamp, ComboLamp, FullChain string
	UpdatedAt                       time.Time
}

type ChunirecDateSnapshot struct {
	InitialSyncAt *time.Time
	Charts        []ChunirecDateChart
	Records       []ChunirecDateStored
}

type ChunirecDateChange struct {
	ChartID                          int
	Worldsend, History               bool
	ID, Title, Difficulty, Attribute string
	Score                            int
	Before, After                    time.Time
}

// ChunirecDateHistory は、ChuniSupport の最古の記録より前の chunirec の記録から追加する履歴行。
// chunirec はランプを真偽値でしか持たないため、確実に言える最低の段階（CLEAR・FULL CHAIN GOLD）で表す。
type ChunirecDateHistory struct {
	ChartID                          int
	Worldsend                        bool
	ID, Title, Difficulty, Attribute string
	Score                            int
	ClearLamp, ComboLamp, FullChain  string
	UpdatedAt                        time.Time
}
