package api_internal

import (
	"time"

	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
)

// worldsendReportDifficulty は WORLD'S END 譜面への報告で返す難易度名です。同名の通常譜面と区別します。
const worldsendReportDifficulty = "WORLDSEND"

// SongReportRequest は通常楽曲への報告リクエストです。
// difficulty は譜面の項目（notes / notes_designer）でだけ指定し、title では省略します。
// value は項目によらず文字列で受け取ります。
type SongReportRequest struct {
	Field      string  `json:"field"`
	Difficulty *string `json:"difficulty"`
	Value      string  `json:"value"`
}

// WorldsendSongReportRequest は WORLD'S END 楽曲への報告リクエストです。1曲1譜面のため難易度は受け取りません。
type WorldsendSongReportRequest struct {
	Field string `json:"field"`
	Value string `json:"value"`
}

// SongReportCreatedResponse は受け付けた報告のIDです。
type SongReportCreatedResponse struct {
	ID string `json:"id"`
}

// SongReportSongResponse は報告対象の楽曲です。
type SongReportSongResponse struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	IsWorldsend bool   `json:"is_worldsend"`
}

// SongReportResponse は審査画面に表示する未処理の報告1件です。
// difficulty は楽曲の項目では null、WORLD'S END 譜面では "WORLDSEND" です。
// reporter_username はシステムからの報告では null です。
type SongReportResponse struct {
	ID               string                 `json:"id"`
	Song             SongReportSongResponse `json:"song"`
	Difficulty       *string                `json:"difficulty"`
	Field            string                 `json:"field"`
	ReportedValue    *string                `json:"reported_value"`
	CurrentValue     *string                `json:"current_value"`
	ProposedValue    string                 `json:"proposed_value"`
	ReporterUsername *string                `json:"reporter_username"`
	CreatedAt        time.Time              `json:"created_at"`
}

// SongReportsResponse は未処理の報告一覧のレスポンスです。
type SongReportsResponse struct {
	Reports []*SongReportResponse `json:"reports"`
}

// ToSongReportsResponse は未処理の報告一覧をレスポンスへ変換します。
func ToSongReportsResponse(summaries []*domainrepo.SongReportSummary) *SongReportsResponse {
	reports := make([]*SongReportResponse, 0, len(summaries))
	for _, summary := range summaries {
		report := summary.Report
		difficulty := summary.Difficulty
		if report.WorldsendChartID != nil {
			difficulty = new(worldsendReportDifficulty)
		}
		reports = append(reports, &SongReportResponse{
			ID:               report.DisplayID.String(),
			Song:             SongReportSongResponse{ID: report.SongDisplayID, Title: summary.SongTitle, IsWorldsend: report.IsWorldsend},
			Difficulty:       difficulty,
			Field:            string(report.Field),
			ReportedValue:    report.ReportedValue,
			CurrentValue:     summary.CurrentValue,
			ProposedValue:    report.ProposedValue,
			ReporterUsername: summary.ReporterUsername,
			CreatedAt:        report.CreatedAt,
		})
	}
	return &SongReportsResponse{Reports: reports}
}
