package entity

import (
	"errors"
	"time"
)

var (
	ErrChunirecDateToken  = errors.New("invalid chunirec token")
	ErrChunirecDateSource = errors.New("chunirec records unavailable")
)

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
