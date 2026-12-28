package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/displayid"
	"github.com/chunisupport/chunisupport-api/internal/infra/models"
	"github.com/jmoiron/sqlx"
)

type songReportRepository struct {
	db *sqlx.DB
}

// NewSongReportRepository は報告リポジトリを生成します。
func NewSongReportRepository(db *sqlx.DB) domainrepo.SongReportRepository {
	return &songReportRepository{db: db}
}

const selectSongReportColumns = `
SELECT r.id, r.song_id, s.display_id AS song_display_id, s.is_worldsend,
       r.chart_id, r.worldsend_chart_id, r.field, r.reported_value, r.proposed_value, r.reporter_user_id, r.created_at`

// FindAllSummaries は未処理の報告だけを保持するテーブルのため、件数を絞らずに取得します。
// 現在の登録値は列の型が項目ごとに異なるため、SQLで1列にまとめずモデル側で選びます。
func (r *songReportRepository) FindAllSummaries(ctx context.Context) ([]*domainrepo.SongReportSummary, error) {
	var rows []models.SongReportSummaryModel
	if err := r.db.SelectContext(ctx, &rows, selectSongReportColumns+`,
       s.title AS song_title, d.name AS difficulty,
       c.notes AS chart_notes, c.notes_designer AS chart_notes_designer,
       wc.notes AS worldsend_notes, wc.notes_designer AS worldsend_notes_designer,
       u.username AS reporter_username
FROM song_reports r
JOIN songs s ON s.id = r.song_id
LEFT JOIN charts c ON c.id = r.chart_id
LEFT JOIN difficulties d ON d.id = c.difficulty_id
LEFT JOIN worldsend_charts wc ON wc.id = r.worldsend_chart_id
LEFT JOIN users u ON u.id = r.reporter_user_id
ORDER BY r.created_at, r.id
`); err != nil {
		return nil, fmt.Errorf("%w: find song report summaries: %w", domainrepo.ErrRepositoryOperationFailed, err)
	}
	summaries := make([]*domainrepo.SongReportSummary, 0, len(rows))
	for i := range rows {
		summary, err := rows[i].ToSummary()
		if err != nil {
			return nil, fmt.Errorf("%w: restore song report %s: %w", domainrepo.ErrRepositoryOperationFailed, rows[i].ID, err)
		}
		summaries = append(summaries, summary)
	}
	return summaries, nil
}

// FindByDisplayIDForUpdate は報告の行だけをロックします。
// 楽曲の行は採用処理が楽曲リポジトリで改めてロックするため、ここでは結合して読むだけにします。
func (r *songReportRepository) FindByDisplayIDForUpdate(ctx context.Context, exec domainrepo.Executor, displayID displayid.DisplayID) (*entity.SongReport, error) {
	var row models.SongReportModel
	if err := exec.GetContext(ctx, &row, selectSongReportColumns+`
FROM song_reports r
JOIN songs s ON s.id = r.song_id
WHERE r.id = ?
FOR UPDATE OF r
`, displayID.String()); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domainrepo.ErrSongReportNotFound
		}
		return nil, fmt.Errorf("%w: find song report: %w", domainrepo.ErrRepositoryOperationFailed, err)
	}
	report, err := row.ToEntity()
	if err != nil {
		return nil, fmt.Errorf("%w: restore song report %s: %w", domainrepo.ErrRepositoryOperationFailed, row.ID, err)
	}
	return report, nil
}

// Create は報告を1行追加します。主キーは乱数のためAUTO_INCREMENTを消費しません。
func (r *songReportRepository) Create(ctx context.Context, report *entity.SongReport) error {
	if _, err := r.db.ExecContext(ctx, `
INSERT INTO song_reports (id, song_id, chart_id, worldsend_chart_id, field, reported_value, proposed_value, reporter_user_id)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
`, report.DisplayID.String(), report.SongID, report.ChartID, report.WorldsendChartID, string(report.Field),
		report.ReportedValue, report.ProposedValue, report.ReporterUserID); err != nil {
		return fmt.Errorf("%w: create song report: %w", domainrepo.ErrRepositoryOperationFailed, err)
	}
	return nil
}

// Delete は報告を削除します。採用・却下のどちらでも報告は残しません。
func (r *songReportRepository) Delete(ctx context.Context, exec domainrepo.Executor, displayID displayid.DisplayID) error {
	result, err := exec.ExecContext(ctx, `DELETE FROM song_reports WHERE id = ?`, displayID.String())
	if err != nil {
		return fmt.Errorf("%w: delete song report: %w", domainrepo.ErrRepositoryOperationFailed, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("%w: delete song report rows affected: %w", domainrepo.ErrRepositoryOperationFailed, err)
	}
	if affected == 0 {
		return domainrepo.ErrSongReportNotFound
	}
	return nil
}

var _ domainrepo.SongReportRepository = (*songReportRepository)(nil)
