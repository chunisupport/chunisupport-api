package models

import (
	"cmp"
	"strconv"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
)

// SongReportModel は song_reports の行に、採用時に使う songs の値を結合したモデルです。
type SongReportModel struct {
	ID               string    `db:"id"`
	SongID           int       `db:"song_id"`
	SongDisplayID    string    `db:"song_display_id"`
	IsWorldsend      bool      `db:"is_worldsend"`
	ChartID          *int      `db:"chart_id"`
	WorldsendChartID *int      `db:"worldsend_chart_id"`
	Field            string    `db:"field"`
	ReportedValue    *string   `db:"reported_value"`
	ProposedValue    string    `db:"proposed_value"`
	ReporterUserID   *int      `db:"reporter_user_id"`
	CreatedAt        time.Time `db:"created_at"`
}

// ToEntity は永続化モデルを検証済みの報告へ変換します。
func (m *SongReportModel) ToEntity() (*entity.SongReport, error) {
	report, err := entity.RestoreSongReport(m.ID, m.SongID, m.ChartID, m.WorldsendChartID, m.Field, m.ReportedValue, m.ProposedValue, m.ReporterUserID)
	if err != nil {
		return nil, err
	}
	report.SongDisplayID = m.SongDisplayID
	report.IsWorldsend = m.IsWorldsend
	report.CreatedAt = m.CreatedAt
	return report, nil
}

// SongReportSummaryModel は審査画面向けに、報告と対象の楽曲名・難易度・現在の登録値・報告者のユーザー名を結合したモデルです。
// 通常譜面と WORLD'S END 譜面は片方だけが結合されます。
type SongReportSummaryModel struct {
	SongReportModel
	SongTitle              string  `db:"song_title"`
	Difficulty             *string `db:"difficulty"`
	ChartNotes             *int    `db:"chart_notes"`
	ChartNotesDesigner     *string `db:"chart_notes_designer"`
	WorldsendNotes         *int    `db:"worldsend_notes"`
	WorldsendNotesDesigner *string `db:"worldsend_notes_designer"`
	ReporterUsername       *string `db:"reporter_username"`
}

// ToSummary は報告を復元し、項目に対応する現在の登録値を選びます。
func (m *SongReportSummaryModel) ToSummary() (*domainrepo.SongReportSummary, error) {
	report, err := m.ToEntity()
	if err != nil {
		return nil, err
	}
	summary := &domainrepo.SongReportSummary{Report: report, SongTitle: m.SongTitle, Difficulty: m.Difficulty, ReporterUsername: m.ReporterUsername}
	switch report.Field {
	case entity.SongReportFieldTitle:
		summary.CurrentValue = new(m.SongTitle)
	case entity.SongReportFieldNotes:
		// 0 は報告時の登録値と同じく未登録として扱います。
		if count := cmp.Or(m.ChartNotes, m.WorldsendNotes); count != nil && *count > 0 {
			summary.CurrentValue = new(strconv.Itoa(*count))
		}
	default:
		summary.CurrentValue = cmp.Or(m.ChartNotesDesigner, m.WorldsendNotesDesigner)
	}
	return summary, nil
}
