package entity

import (
	"errors"
	"time"
)

var (
	ErrChunirecDateUserName      = errors.New("invalid chunirec user name")
	ErrChunirecDateUserNotFound  = errors.New("chunirec user not found")
	ErrChunirecDateUserProtected = errors.New("chunirec user is protected")
	ErrChunirecDateUnavailable   = errors.New("chunirec api token is not configured")
	ErrChunirecDateSource        = errors.New("chunirec records unavailable")
)

// ChunirecDateRateLimitError は chunirec API のリクエスト上限に達したことを表す。
// 上限は運営者のトークンを使う全利用者で共有するため、利用者に再試行できる時刻を伝える。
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
