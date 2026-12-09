package entity

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/vo/chartconstant"
)

var (
	ErrChartNotFound       = errors.New("chart not found")
	ErrSongInactive        = errors.New("song is inactive")
	ErrUltimaAlreadyExists = errors.New("ULTIMA chart already exists")
)

// Song は楽曲エンティティ（集約ルート）を表します。
// Charts フィールドは常に初期化された状態（最低でも空スライス）でなければなりません。
// nil は許容されません。Song を構築する際は必ず Charts: []*Chart{} 以上の値を設定してください。
type Song struct {
	ID                   int
	DisplayID            string
	Title                string
	WikiPageTitle        *string
	Reading              *string
	NameFolderCode       string
	Artist               string
	GenreID              *int
	BPM                  *int
	ReleasedAt           *time.Time
	OfficialIdx          string
	Jacket               *string
	Charts               []*Chart
	MaxChartConst        float64
	IsMaxOPUnknown       bool
	OpTargetDifficultyID int
	IsWorldsend          bool
	IsNew                bool
	UnlockRequired       bool
	IsDeleted            bool
	UpdatedAt            *time.Time
}

// NewSong は Charts を必ず非nilで初期化した Song を生成します。
func NewSong() *Song {
	return &Song{
		Charts: []*Chart{},
	}
}

// SetOfficialIdx は後続のバッチで十進数として扱える公式IDだけを設定します。
func (s *Song) SetOfficialIdx(officialIdx string) error {
	if len(officialIdx) > 10 {
		return fmt.Errorf("official_idx exceeds 10 digits")
	}
	if _, err := strconv.ParseUint(officialIdx, 10, 64); err != nil {
		return fmt.Errorf("official_idx must be a decimal string: %w", err)
	}
	s.OfficialIdx = officialIdx
	return nil
}

// IsActive は楽曲が有効（削除されていない）かを判定します。
func (s *Song) IsActive() bool {
	return !s.IsDeleted
}

// HasDifficultyChart は指定された難易度IDの譜面を持つかを判定します。
func (s *Song) HasDifficultyChart(difficultyID int) bool {
	for _, chart := range s.Charts {
		if chart.DifficultyID == difficultyID {
			return true
		}
	}
	return false
}

// AddUltimaChart は有効な楽曲に ULTIMA 譜面を一度だけ追加します。
func (s *Song) AddUltimaChart(chart *Chart) error {
	if !s.IsActive() {
		return ErrSongInactive
	}
	if chart == nil || chart.DifficultyID != DifficultyIDUltima {
		return fmt.Errorf("expected an ULTIMA chart")
	}
	if s.HasDifficultyChart(DifficultyIDUltima) {
		return ErrUltimaAlreadyExists
	}
	chart.SongID = s.ID
	s.Charts = append(s.Charts, chart)
	s.RecalculateChartAggregation()
	return nil
}

// ChangeChartConstant は指定難易度の既存譜面の定数と定数不明状態を変更します。
// 譜面の追加は行わず、対象譜面がない場合は ErrChartNotFound、
// 定数が公式表示レベル帯から外れる場合は ErrChartConstantOutOfLevel を返します。
func (s *Song) ChangeChartConstant(difficultyID int, constant chartconstant.ChartConstant, isConstUnknown bool) error {
	for _, chart := range s.Charts {
		if chart.DifficultyID == difficultyID {
			if err := chart.ChangeConstant(constant, isConstUnknown); err != nil {
				return err
			}
			s.RecalculateChartAggregation()
			return nil
		}
	}
	return ErrChartNotFound
}

// RecalculateChartAggregation は譜面の現在値から楽曲の派生値を再計算します。
func (s *Song) RecalculateChartAggregation() {
	var maxConst float64
	var opTargetDifficultyID int
	isMaxOPUnknown := false

	for _, chart := range s.Charts {
		constVal := chart.Const.Float64()
		if constVal > maxConst || (constVal == maxConst && chart.DifficultyID > opTargetDifficultyID) {
			maxConst = constVal
			opTargetDifficultyID = chart.DifficultyID
		}

		if (chart.DifficultyID == DifficultyIDMaster || chart.DifficultyID == DifficultyIDUltima) && chart.IsConstUnknown {
			isMaxOPUnknown = true
		}
	}

	s.MaxChartConst = maxConst
	s.IsMaxOPUnknown = isMaxOPUnknown
	s.OpTargetDifficultyID = opTargetDifficultyID
}

// Delete は楽曲を論理削除します。
func (s *Song) Delete() {
	s.IsDeleted = true
}

// Restore は楽曲を復活させます。
func (s *Song) Restore() {
	s.IsDeleted = false
}

// Clone は楽曲と譜面を深く複製します。
// 共有キャッシュから取り出した楽曲を呼び出し側が変更しても、他のリクエストへ影響させないためです。
func (s *Song) Clone() *Song {
	if s == nil {
		return nil
	}
	cloned := *s
	cloned.WikiPageTitle = clonePointer(s.WikiPageTitle)
	cloned.Reading = clonePointer(s.Reading)
	cloned.GenreID = clonePointer(s.GenreID)
	cloned.BPM = clonePointer(s.BPM)
	cloned.ReleasedAt = clonePointer(s.ReleasedAt)
	cloned.Jacket = clonePointer(s.Jacket)
	cloned.UpdatedAt = clonePointer(s.UpdatedAt)
	cloned.Charts = make([]*Chart, len(s.Charts))
	for i, chart := range s.Charts {
		cloned.Charts[i] = chart.Clone()
	}
	return &cloned
}

// clonePointer はポインタが指す値を複製します。nil はそのまま返します。
func clonePointer[T any](p *T) *T {
	if p == nil {
		return nil
	}
	return new(*p)
}
