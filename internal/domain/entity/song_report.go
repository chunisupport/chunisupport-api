package entity

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/chunisupport/chunisupport-api/internal/domain/vo/displayid"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/notes"
)

// SongReportField は報告できる楽曲・譜面データの項目です。
type SongReportField string

const (
	// SongReportFieldTitle は楽曲名です。楽曲単位の項目のため譜面を持ちません。
	SongReportFieldTitle SongReportField = "title"
	// SongReportFieldNotes はノーツ数です。
	SongReportFieldNotes SongReportField = "notes"
	// SongReportFieldNotesDesigner は譜面製作者です。
	SongReportFieldNotesDesigner SongReportField = "notes_designer"
)

// songs.title・charts.notes_designer の列の長さに収まる上限です。
const (
	SongReportTitleMaxLength         = 300
	SongReportNotesDesignerMaxLength = 100
)

var (
	ErrSongReportFieldInvalid   = errors.New("song report field is invalid")
	ErrSongReportTargetInvalid  = errors.New("song report target does not match the field")
	ErrSongReportValueInvalid   = errors.New("song report value is invalid")
	ErrSongReportValueUnchanged = errors.New("song report value is the same as the current value")
)

// SongReport は楽曲・譜面データの誤りや不足の報告です。
// 採用・却下した報告は削除するため、未処理の報告だけを表します。
// 楽曲の項目は ChartID・WorldsendChartID をともに持たず、譜面の項目はどちらか片方だけを持ちます。
type SongReport struct {
	DisplayID        displayid.DisplayID
	SongID           int
	ChartID          *int
	WorldsendChartID *int
	Field            SongReportField
	// ReportedValue は報告時の登録値です。NULL は未登録を表します。
	ReportedValue *string
	ProposedValue string
	// ReporterUserID が nil の報告は、楽曲バッチなどシステムからの報告です。
	ReporterUserID *int
	// 以下は songs から結合して復元する値で、保存時には使いません。
	// 採用時に楽曲集約を表示用IDで取得し、通常楽曲と WORLD'S END のどちらとして扱うかを決めるために持ちます。
	SongDisplayID string
	IsWorldsend   bool
	CreatedAt     time.Time
}

// NewSongReportForSong は通常楽曲への報告を生成します。
// 譜面の項目では difficultyID で対象譜面を指定し、報告時の登録値は楽曲集約から読み取ります。
func NewSongReportForSong(displayID string, song *Song, field string, difficultyID *int, value string, reporterUserID *int) (*SongReport, error) {
	reportField, err := parseSongReportField(field)
	if err != nil {
		return nil, err
	}
	var chart *Chart
	if reportField.isChartField() {
		if difficultyID == nil {
			return nil, ErrSongReportTargetInvalid
		}
		chart = song.chartByDifficultyID(*difficultyID)
		if chart == nil {
			return nil, ErrChartNotFound
		}
	} else if difficultyID != nil {
		return nil, ErrSongReportTargetInvalid
	}

	report := &SongReport{SongID: song.ID, Field: reportField, ReporterUserID: reporterUserID}
	switch reportField {
	case SongReportFieldTitle:
		report.ReportedValue = new(song.Title)
	case SongReportFieldNotes:
		report.ChartID = new(chart.ID)
		report.ReportedValue = formatNotes(chart.Notes)
	default:
		// BASIC / ADVANCED の譜面には譜面製作者が公開されていないため、報告の対象にしない。
		if chart.DifficultyID == DifficultyIDBasic || chart.DifficultyID == DifficultyIDAdvanced {
			return nil, ErrSongReportTargetInvalid
		}
		report.ChartID = new(chart.ID)
		report.ReportedValue = clonePointer(chart.NotesDesigner)
	}
	return report.withProposedValue(displayID, value)
}

// NewSongReportForWorldsend は WORLD'S END 楽曲への報告を生成します。1曲1譜面のため難易度は指定しません。
func NewSongReportForWorldsend(displayID string, ws *WorldsendSongWithChart, field string, value string, reporterUserID *int) (*SongReport, error) {
	reportField, err := parseSongReportField(field)
	if err != nil {
		return nil, err
	}
	if reportField.isChartField() && ws.Chart == nil {
		return nil, ErrChartNotFound
	}

	report := &SongReport{SongID: ws.Song.ID, Field: reportField, ReporterUserID: reporterUserID, IsWorldsend: true}
	switch reportField {
	case SongReportFieldTitle:
		report.ReportedValue = new(ws.Song.Title)
	case SongReportFieldNotes:
		report.WorldsendChartID = new(ws.Chart.ID)
		report.ReportedValue = formatNotes(ws.Chart.Notes)
	default:
		report.WorldsendChartID = new(ws.Chart.ID)
		report.ReportedValue = clonePointer(ws.Chart.NotesDesigner)
	}
	return report.withProposedValue(displayID, value)
}

// RestoreSongReport は保存済みの報告を検証して復元します。
// SQLでも登録できるため、項目と対象の組み合わせ・提案値の形式を復元時にも検証します。
func RestoreSongReport(
	displayID string,
	songID int,
	chartID *int,
	worldsendChartID *int,
	field string,
	reportedValue *string,
	proposedValue string,
	reporterUserID *int,
) (*SongReport, error) {
	validatedID, err := displayid.NewDisplayID(displayID)
	if err != nil {
		return nil, err
	}
	reportField, err := parseSongReportField(field)
	if err != nil {
		return nil, err
	}
	hasChart := chartID != nil || worldsendChartID != nil
	if hasChart != reportField.isChartField() || (chartID != nil && worldsendChartID != nil) {
		return nil, ErrSongReportTargetInvalid
	}
	if _, err := normalizeSongReportValue(reportField, proposedValue); err != nil {
		return nil, err
	}
	return &SongReport{
		DisplayID:        validatedID,
		SongID:           songID,
		ChartID:          clonePointer(chartID),
		WorldsendChartID: clonePointer(worldsendChartID),
		Field:            reportField,
		ReportedValue:    clonePointer(reportedValue),
		ProposedValue:    proposedValue,
		ReporterUserID:   clonePointer(reporterUserID),
	}, nil
}

// ApplyToSong は提案値を通常楽曲の集約に反映します。永続化は呼び出し側で行います。
func (r *SongReport) ApplyToSong(song *Song) error {
	if song.ID != r.SongID || r.WorldsendChartID != nil {
		return ErrSongReportTargetInvalid
	}
	if r.Field == SongReportFieldTitle {
		song.Title = r.ProposedValue
		return nil
	}
	for _, chart := range song.Charts {
		if chart.ID == *r.ChartID {
			return r.applyToChartValues(&chart.Notes, &chart.NotesDesigner)
		}
	}
	return ErrChartNotFound
}

// ApplyToWorldsend は提案値を WORLD'S END 楽曲の集約に反映します。永続化は呼び出し側で行います。
func (r *SongReport) ApplyToWorldsend(ws *WorldsendSongWithChart) error {
	if ws.Song.ID != r.SongID || r.ChartID != nil {
		return ErrSongReportTargetInvalid
	}
	if r.Field == SongReportFieldTitle {
		ws.Song.Title = r.ProposedValue
		return nil
	}
	if ws.Chart == nil || ws.Chart.ID != *r.WorldsendChartID {
		return ErrChartNotFound
	}
	return r.applyToChartValues(&ws.Chart.Notes, &ws.Chart.NotesDesigner)
}

// applyToChartValues は通常譜面と WORLD'S END 譜面に共通する項目へ提案値を反映します。
func (r *SongReport) applyToChartValues(chartNotes **notes.Notes, notesDesigner **string) error {
	if r.Field == SongReportFieldNotesDesigner {
		*notesDesigner = new(r.ProposedValue)
		return nil
	}
	count, err := strconv.Atoi(r.ProposedValue)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrSongReportValueInvalid, err)
	}
	value, err := notes.NewNotes(count)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrSongReportValueInvalid, err)
	}
	*chartNotes = &value
	return nil
}

// withProposedValue は提案値を正規化して設定し、登録値と同じ提案を拒否します。
func (r *SongReport) withProposedValue(displayID string, value string) (*SongReport, error) {
	validatedID, err := displayid.NewDisplayID(displayID)
	if err != nil {
		return nil, err
	}
	normalized, err := normalizeSongReportValue(r.Field, value)
	if err != nil {
		return nil, err
	}
	// 登録値は手入力などで前後に空白を含みうるため、提案値と同じ正規化をしてから比べます。
	if r.ReportedValue != nil && strings.TrimSpace(*r.ReportedValue) == normalized {
		return nil, ErrSongReportValueUnchanged
	}
	r.DisplayID = validatedID
	r.ProposedValue = normalized
	return r, nil
}

func parseSongReportField(field string) (SongReportField, error) {
	switch reportField := SongReportField(field); reportField {
	case SongReportFieldTitle, SongReportFieldNotes, SongReportFieldNotesDesigner:
		return reportField, nil
	default:
		return "", ErrSongReportFieldInvalid
	}
}

func (f SongReportField) isChartField() bool {
	return f != SongReportFieldTitle
}

// normalizeSongReportValue は項目ごとに提案値を検証し、比較・保存に使う正規の表記を返します。
func normalizeSongReportValue(field SongReportField, value string) (string, error) {
	value = strings.TrimSpace(value)
	switch field {
	case SongReportFieldNotes:
		count, err := strconv.Atoi(value)
		// 0 はノーツ数不足の譜面一覧で未登録として扱う値のため、提案値として受け付けません。
		if err != nil || count <= 0 {
			return "", ErrSongReportValueInvalid
		}
		return strconv.Itoa(count), nil
	case SongReportFieldTitle:
		return validateSongReportText(value, SongReportTitleMaxLength)
	default:
		return validateSongReportText(value, SongReportNotesDesignerMaxLength)
	}
}

func validateSongReportText(value string, maxLength int) (string, error) {
	if value == "" || utf8.RuneCountInString(value) > maxLength {
		return "", ErrSongReportValueInvalid
	}
	return value, nil
}

// formatNotes はノーツ数を報告時の登録値として表します。0 はノーツ数不足の譜面一覧と同じく未登録として扱います。
func formatNotes(value *notes.Notes) *string {
	if value == nil || *value == 0 {
		return nil
	}
	return new(strconv.Itoa(int(*value)))
}

func (s *Song) chartByDifficultyID(difficultyID int) *Chart {
	for _, chart := range s.Charts {
		if chart.DifficultyID == difficultyID {
			return chart
		}
	}
	return nil
}
