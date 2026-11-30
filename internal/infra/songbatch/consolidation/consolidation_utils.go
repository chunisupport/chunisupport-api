package consolidation

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/jmoiron/sqlx"
)

// ChartNotesRecord は notes の一括更新に使用される内部レコードです。
type ChartNotesRecord struct {
	SongID       int `db:"song_id"`
	DifficultyID int `db:"difficulty_id"`
	Notes        int `db:"notes"`
}

// ChartNotesDesignerRecord は notes_designer の一括更新に使用される内部レコードです。
type ChartNotesDesignerRecord struct {
	SongID        int    `db:"song_id"`
	DifficultyID  int    `db:"difficulty_id"`
	NotesDesigner string `db:"notes_designer"`
}

type SongBPMRecord struct {
	ID  int `db:"id"`
	BPM int `db:"bpm"`
}

type songUnlockRequiredRecord struct {
	ID             int
	UnlockRequired int
}

// SongWikiPageTitleRecord は songs.wiki_page_title の一括更新に使用される内部レコードです。
type SongWikiPageTitleRecord struct {
	ID            int    `db:"id"`
	WikiPageTitle string `db:"wiki_page_title"`
}

// WorldsendChartNotesRecord は worldsend_charts.notes の一括更新に使用される内部レコードです。
type WorldsendChartNotesRecord struct {
	SongID int `db:"song_id"`
	Notes  int `db:"notes"`
}

// WorldsendChartNotesDesignerRecord は worldsend_charts.notes_designer の一括更新に使用される内部レコードです。
type WorldsendChartNotesDesignerRecord struct {
	SongID        int    `db:"song_id"`
	NotesDesigner string `db:"notes_designer"`
}

// bulkCaseUpdate は CASE 式で行ごとに値を差し替える一括 UPDATE の定義です。
// 外部データ由来の文字列を SQL に埋め込まないよう、値はすべてプレースホルダー(?) で渡します。
type bulkCaseUpdate struct {
	table   string
	column  string
	keyCols []string
	// cond は既存値を壊さないための追加条件です（空なら条件なし）。
	cond string
}

// buildSQL は rowCount 行分の UPDATE 文を組み立てます。
func (u bulkCaseUpdate) buildSQL(rowCount int) string {
	var sb strings.Builder
	sb.WriteString("UPDATE " + u.table + " SET " + u.column + " = CASE")
	when := " WHEN " + strings.Join(u.keyCols, " = ? AND ") + " = ? THEN ?"
	for range rowCount {
		sb.WriteString(when)
	}
	sb.WriteString(" ELSE " + u.column + " END WHERE (" + strings.Join(u.keyCols, ", ") + ") IN (")
	tuple := "(" + strings.TrimSuffix(strings.Repeat("?,", len(u.keyCols)), ",") + ")"
	for i := range rowCount {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(tuple)
	}
	sb.WriteByte(')')
	if u.cond != "" {
		sb.WriteString(" AND " + u.cond)
	}
	return sb.String()
}

// exec は rows（各要素は キー列の値..., 新しい値）を1文で更新し、更新行数を返します。
func (u bulkCaseUpdate) exec(ctx context.Context, db sqlx.ExecerContext, rows [][]any) (int64, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	args := make([]any, 0, len(rows)*(len(u.keyCols)*2+1))
	for _, row := range rows {
		args = append(args, row...)
	}
	for _, row := range rows {
		args = append(args, row[:len(u.keyCols)]...)
	}
	result, err := db.ExecContext(ctx, u.buildSQL(len(rows)), args...)
	if err != nil {
		return 0, fmt.Errorf("failed to bulk update %s.%s: %w", u.table, u.column, err)
	}
	return result.RowsAffected()
}

var (
	// 差分検知により、既存の notes を 0 や null で上書きしないようにします。
	bulkUpdateChartNotes = bulkCaseUpdate{table: "charts", column: "notes", keyCols: []string{"song_id", "difficulty_id"}, cond: "(notes IS NULL OR notes = 0)"}
	// 未設定(null)のレコードにのみ譜面製作者を補完します。
	bulkUpdateChartNotesDesigner = bulkCaseUpdate{table: "charts", column: "notes_designer", keyCols: []string{"song_id", "difficulty_id"}, cond: "notes_designer IS NULL"}
	bulkUpdateSongBPMs           = bulkCaseUpdate{table: "songs", column: "bpm", keyCols: []string{"id"}, cond: "(bpm IS NULL OR bpm = 0)"}
	bulkUpdateSongUnlockRequired = bulkCaseUpdate{table: "songs", column: "unlock_required", keyCols: []string{"id"}}
	// 他のデータソースで設定済みの値を壊さないよう、未設定(nullまたは空文字)のレコードにのみ補完します。
	bulkUpdateSongWikiPageTitles          = bulkCaseUpdate{table: "songs", column: "wiki_page_title", keyCols: []string{"id"}, cond: "(wiki_page_title IS NULL OR wiki_page_title = '')"}
	bulkUpdateWorldsendChartNotes         = bulkCaseUpdate{table: "worldsend_charts", column: "notes", keyCols: []string{"song_id"}, cond: "(notes IS NULL OR notes = 0)"}
	bulkUpdateWorldsendChartNotesDesigner = bulkCaseUpdate{table: "worldsend_charts", column: "notes_designer", keyCols: []string{"song_id"}, cond: "(notes_designer IS NULL OR notes_designer = '')"}
)

func bulkUpdateSongUnlockRequiredInBatches(ctx context.Context, db sqlx.ExtContext, records []songUnlockRequiredRecord) (int64, error) {
	var totalAffected int64
	for chunk := range slices.Chunk(records, info.SongBatchSQLiteCompoundSelectLimit) {
		if err := ctx.Err(); err != nil {
			return totalAffected, err
		}
		rows := make([][]any, len(chunk))
		for i, r := range chunk {
			rows[i] = []any{r.ID, r.UnlockRequired}
		}
		affected, err := bulkUpdateSongUnlockRequired.exec(ctx, db, rows)
		if err != nil {
			return totalAffected, err
		}
		totalAffected += affected
	}
	return totalAffected, nil
}

// LookupGenreID はジャンル名からジャンルIDを検索します。
// genreIDByKey マップが空の場合は 0 を返します。
func LookupGenreID(genreIDByKey map[string]int, genre string) int {
	if len(genreIDByKey) == 0 {
		return 0
	}
	key := strings.TrimSpace(strings.ToUpper(genre))
	return genreIDByKey[key]
}

// songIDRecord は official_idx から song_id を取得する際の内部型です
type songIDRecord struct {
	ID          int    `db:"id"`
	OfficialIdx string `db:"official_idx"`
}

// FetchSongIDsByOfficialIdx は指定された official_idx のセットに対応する song_id のマップを返します。
// 主にバルク処理でUPSERT後のIDを取得する際に使用します。
func FetchSongIDsByOfficialIdx(ctx context.Context, db sqlx.QueryerContext, officialIdxs map[string]struct{}) (map[string]int, error) {
	if len(officialIdxs) == 0 {
		return make(map[string]int), nil
	}

	idxList := make([]string, 0, len(officialIdxs))
	for idx := range officialIdxs {
		idxList = append(idxList, idx)
	}

	query, args, err := sqlx.In(`SELECT id, official_idx FROM songs WHERE official_idx IN (?)`, idxList)
	if err != nil {
		return nil, fmt.Errorf("failed to build query for fetching song IDs: %w", err)
	}

	var records []songIDRecord
	if err := sqlx.SelectContext(ctx, db, &records, query, args...); err != nil {
		return nil, fmt.Errorf("failed to fetch song IDs by official_idx: %w", err)
	}

	result := make(map[string]int, len(records))
	for _, r := range records {
		result[r.OfficialIdx] = r.ID
	}
	return result, nil
}

// BuildOfficialIndexMap は全ての official_idx と song_id のマップを返します。
// natua等で全件取得が必要な場合に使用します。
func BuildOfficialIndexMap(ctx context.Context, db sqlx.QueryerContext) (map[string]int, error) {
	var rows []songIDRecord
	if err := sqlx.SelectContext(ctx, db, &rows, `SELECT id, official_idx FROM songs WHERE official_idx IS NOT NULL`); err != nil {
		return nil, fmt.Errorf("failed to build workspace official_idx map: %w", err)
	}

	result := make(map[string]int, len(rows))
	for _, row := range rows {
		result[row.OfficialIdx] = row.ID
	}
	return result, nil
}

// ExecuteBulkUpdateChartNotes は charts テーブルの notes を1バッチ分まとめて更新します。
func ExecuteBulkUpdateChartNotes(ctx context.Context, db sqlx.ExtContext, records []ChartNotesRecord) (int64, error) {
	// 0 以下の値で既存値を上書きしないよう、補完に使える値だけを渡します。
	rows := make([][]any, 0, len(records))
	for _, r := range records {
		if r.Notes > 0 {
			rows = append(rows, []any{r.SongID, r.DifficultyID, r.Notes})
		}
	}
	return bulkUpdateChartNotes.exec(ctx, db, rows)
}

// BulkUpdateChartNotesInBatches は notes をバッチに分割して一括更新します。
func BulkUpdateChartNotesInBatches(ctx context.Context, db sqlx.ExtContext, records []ChartNotesRecord) (int64, error) {
	if len(records) == 0 {
		return 0, nil
	}

	var totalAffected int64
	for i := 0; i < len(records); i += info.SongBatchSQLiteCompoundSelectLimit {
		if err := ctx.Err(); err != nil {
			return totalAffected, err
		}

		end := min(i+info.SongBatchSQLiteCompoundSelectLimit, len(records))
		batch := records[i:end]

		affected, err := ExecuteBulkUpdateChartNotes(ctx, db, batch)
		if err != nil {
			return totalAffected, fmt.Errorf("failed to execute bulk update for batch range [%d:%d): %w", i, end, err)
		}
		totalAffected += affected
	}

	return totalAffected, nil
}

// ExecuteBulkUpdateChartNotesDesigner は charts テーブルの notes_designer を1バッチ分まとめて更新します。
func ExecuteBulkUpdateChartNotesDesigner(ctx context.Context, db sqlx.ExtContext, records []ChartNotesDesignerRecord) (int64, error) {
	rows := make([][]any, 0, len(records))
	for _, r := range records {
		if r.NotesDesigner != "" {
			rows = append(rows, []any{r.SongID, r.DifficultyID, r.NotesDesigner})
		}
	}
	return bulkUpdateChartNotesDesigner.exec(ctx, db, rows)
}

// BulkUpdateChartNotesDesignerInBatches は notes_designer をバッチに分割して一括更新します。
func BulkUpdateChartNotesDesignerInBatches(ctx context.Context, db sqlx.ExtContext, records []ChartNotesDesignerRecord) (int64, error) {
	if len(records) == 0 {
		return 0, nil
	}

	var totalAffected int64
	for i := 0; i < len(records); i += info.SongBatchSQLiteCompoundSelectLimit {
		if err := ctx.Err(); err != nil {
			return totalAffected, err
		}

		end := min(i+info.SongBatchSQLiteCompoundSelectLimit, len(records))
		batch := records[i:end]

		affected, err := ExecuteBulkUpdateChartNotesDesigner(ctx, db, batch)
		if err != nil {
			return totalAffected, fmt.Errorf("failed to execute bulk update notes_designer for batch range [%d:%d): %w", i, end, err)
		}
		totalAffected += affected
	}

	return totalAffected, nil
}

func ExecuteBulkUpdateSongBPMs(ctx context.Context, db sqlx.ExtContext, records []SongBPMRecord) (int64, error) {
	var totalAffected int64
	for chunk := range slices.Chunk(records, info.SongBatchBulkInsertChunkSize) {
		rows := make([][]any, len(chunk))
		for i, r := range chunk {
			rows[i] = []any{r.ID, r.BPM}
		}
		affected, err := bulkUpdateSongBPMs.exec(ctx, db, rows)
		if err != nil {
			return totalAffected, err
		}
		totalAffected += affected
	}
	return totalAffected, nil
}

// ExecuteBulkUpdateWorldsendChartNotes は worldsend_charts テーブルの notes を1バッチ分まとめて更新します。
func ExecuteBulkUpdateWorldsendChartNotes(ctx context.Context, db sqlx.ExtContext, records []WorldsendChartNotesRecord) (int64, error) {
	rows := make([][]any, len(records))
	for i, r := range records {
		rows[i] = []any{r.SongID, r.Notes}
	}
	return bulkUpdateWorldsendChartNotes.exec(ctx, db, rows)
}

// BulkUpdateWorldsendChartNotesInBatches は worldsend_charts.notes をバッチに分割して一括更新します。
func BulkUpdateWorldsendChartNotesInBatches(ctx context.Context, db sqlx.ExtContext, records []WorldsendChartNotesRecord) (int64, error) {
	if len(records) == 0 {
		return 0, nil
	}

	var totalAffected int64
	for i := 0; i < len(records); i += info.SongBatchSQLiteCompoundSelectLimit {
		if err := ctx.Err(); err != nil {
			return totalAffected, err
		}

		end := min(i+info.SongBatchSQLiteCompoundSelectLimit, len(records))
		batch := records[i:end]

		affected, err := ExecuteBulkUpdateWorldsendChartNotes(ctx, db, batch)
		if err != nil {
			return totalAffected, fmt.Errorf("failed to execute bulk update worldsend chart notes for batch range [%d:%d): %w", i, end, err)
		}
		totalAffected += affected
	}

	return totalAffected, nil
}

// ExecuteBulkUpdateWorldsendChartNotesDesigner は worldsend_charts テーブルの notes_designer を1バッチ分まとめて更新します。
func ExecuteBulkUpdateWorldsendChartNotesDesigner(ctx context.Context, db sqlx.ExtContext, records []WorldsendChartNotesDesignerRecord) (int64, error) {
	rows := make([][]any, len(records))
	for i, r := range records {
		rows[i] = []any{r.SongID, r.NotesDesigner}
	}
	return bulkUpdateWorldsendChartNotesDesigner.exec(ctx, db, rows)
}

// BulkUpdateWorldsendChartNotesDesignerInBatches は worldsend_charts.notes_designer をバッチに分割して一括更新します。
func BulkUpdateWorldsendChartNotesDesignerInBatches(ctx context.Context, db sqlx.ExtContext, records []WorldsendChartNotesDesignerRecord) (int64, error) {
	if len(records) == 0 {
		return 0, nil
	}

	var totalAffected int64
	for i := 0; i < len(records); i += info.SongBatchSQLiteCompoundSelectLimit {
		if err := ctx.Err(); err != nil {
			return totalAffected, err
		}

		end := min(i+info.SongBatchSQLiteCompoundSelectLimit, len(records))
		batch := records[i:end]

		affected, err := ExecuteBulkUpdateWorldsendChartNotesDesigner(ctx, db, batch)
		if err != nil {
			return totalAffected, fmt.Errorf("failed to execute bulk update worldsend chart notes_designer for batch range [%d:%d): %w", i, end, err)
		}
		totalAffected += affected
	}

	return totalAffected, nil
}

// ExecuteBulkUpdateSongWikiPageTitles は songs テーブルの wiki_page_title を1バッチ分まとめて更新します。
func ExecuteBulkUpdateSongWikiPageTitles(ctx context.Context, db sqlx.ExtContext, records []SongWikiPageTitleRecord) (int64, error) {
	rows := make([][]any, len(records))
	for i, r := range records {
		rows[i] = []any{r.ID, r.WikiPageTitle}
	}
	return bulkUpdateSongWikiPageTitles.exec(ctx, db, rows)
}

// BulkUpdateSongWikiPageTitlesInBatches は songs.wiki_page_title をバッチに分割して一括更新します。
func BulkUpdateSongWikiPageTitlesInBatches(ctx context.Context, db sqlx.ExtContext, records []SongWikiPageTitleRecord) (int64, error) {
	if len(records) == 0 {
		return 0, nil
	}

	var totalAffected int64
	for i := 0; i < len(records); i += info.SongBatchSQLiteCompoundSelectLimit {
		if err := ctx.Err(); err != nil {
			return totalAffected, err
		}

		end := min(i+info.SongBatchSQLiteCompoundSelectLimit, len(records))
		batch := records[i:end]

		affected, err := ExecuteBulkUpdateSongWikiPageTitles(ctx, db, batch)
		if err != nil {
			return totalAffected, fmt.Errorf("failed to execute bulk update wiki_page_title for batch range [%d:%d): %w", i, end, err)
		}
		totalAffected += affected
	}

	return totalAffected, nil
}
