package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/info"
)

// chunirecDateRepository は、chunirec の記録日時補正に必要な最小限の状態を読み書きします。
type chunirecDateRepository struct{}

// SQLの別名を専用の行モデルへ束ねてからドメインへ変換する。
// ドメインエンティティへ db タグを持ち込むと、永続化の都合が内側へ漏れるため。
type chunirecDateChartRow struct {
	ChartID    int    `db:"chart_id"`
	Worldsend  bool   `db:"worldsend"`
	ID         string `db:"id"`
	Title      string `db:"title"`
	Difficulty string `db:"difficulty"`
	Attribute  string `db:"attribute"`
	Notes      int    `db:"notes"`
}

type chunirecDateRecordRow struct {
	ChartID   int       `db:"chart_id"`
	Worldsend bool      `db:"worldsend"`
	History   bool      `db:"is_history"`
	Score     int       `db:"score"`
	ClearLamp string    `db:"clear_lamp"`
	ComboLamp string    `db:"combo_lamp"`
	FullChain string    `db:"full_chain"`
	UpdatedAt time.Time `db:"updated_at"`
}

// NewChunirecDateRepository は chunirec 記録日時補正リポジトリを生成します。
func NewChunirecDateRepository() domainrepo.ChunirecDateRepository {
	return &chunirecDateRepository{}
}

func (r *chunirecDateRepository) Load(ctx context.Context, exec domainrepo.Executor, playerID int) (entity.ChunirecDateSnapshot, error) {
	var marker struct {
		InitialSyncAt sql.NullTime `db:"initial_sync_at"`
	}
	if err := exec.GetContext(ctx, &marker, `SELECT initial_sync_at FROM chunirec_date_corrections WHERE player_id = ?`, playerID); err != nil && err != sql.ErrNoRows {
		return entity.ChunirecDateSnapshot{}, fmt.Errorf("failed to load chunirec date correction marker: %w", err)
	}

	charts, err := loadChunirecDateCharts(ctx, exec)
	if err != nil {
		return entity.ChunirecDateSnapshot{}, err
	}
	records, err := loadChunirecDateRecords(ctx, exec, playerID)
	if err != nil {
		return entity.ChunirecDateSnapshot{}, err
	}
	var initialSyncAt *time.Time
	if marker.InitialSyncAt.Valid {
		initialSyncAt = &marker.InitialSyncAt.Time
	}
	return entity.ChunirecDateSnapshot{InitialSyncAt: initialSyncAt, Charts: charts, Records: records}, nil
}

func loadChunirecDateCharts(ctx context.Context, exec domainrepo.Executor) ([]entity.ChunirecDateChart, error) {
	const standardQuery = `
SELECT c.id AS chart_id, 0 AS worldsend, s.display_id AS id, s.title, diff.name AS difficulty,
       '' AS attribute, COALESCE(c.notes, 0) AS notes
FROM charts AS c
INNER JOIN songs AS s ON s.id = c.song_id
INNER JOIN difficulties AS diff ON diff.id = c.difficulty_id
WHERE s.is_deleted = 0
`
	var standard []chunirecDateChartRow
	if err := exec.SelectContext(ctx, &standard, standardQuery); err != nil {
		return nil, fmt.Errorf("failed to load standard charts for chunirec date correction: %w", err)
	}

	const worldsendQuery = `
SELECT wc.id AS chart_id, 1 AS worldsend, s.display_id AS id, s.title, 'WORLD''S END' AS difficulty,
       COALESCE(wc.attribute, '') AS attribute, COALESCE(wc.notes, 0) AS notes
FROM worldsend_charts AS wc
INNER JOIN songs AS s ON s.id = wc.song_id
WHERE s.is_deleted = 0
`
	var worldsend []chunirecDateChartRow
	if err := exec.SelectContext(ctx, &worldsend, worldsendQuery); err != nil {
		return nil, fmt.Errorf("failed to load WORLD'S END charts for chunirec date correction: %w", err)
	}

	charts := make([]entity.ChunirecDateChart, 0, len(standard)+len(worldsend))
	for _, row := range append(standard, worldsend...) {
		charts = append(charts, entity.ChunirecDateChart{
			ChartID: row.ChartID, Worldsend: row.Worldsend, ID: row.ID, Title: row.Title,
			Difficulty: row.Difficulty, Attribute: row.Attribute, Notes: row.Notes,
		})
	}
	return charts, nil
}

func loadChunirecDateRecords(ctx context.Context, exec domainrepo.Executor, playerID int) ([]entity.ChunirecDateStored, error) {
	const standardCurrentQuery = `
SELECT pr.chart_id, 0 AS worldsend, 0 AS is_history, pr.score, cl.name AS clear_lamp,
       co.name AS combo_lamp, fc.name AS full_chain, pr.updated_at
FROM player_records AS pr
INNER JOIN clear_lamp_types AS cl ON cl.id = pr.clear_lamp_id
INNER JOIN combo_lamp_types AS co ON co.id = pr.combo_lamp_id
INNER JOIN full_chain_types AS fc ON fc.id = pr.full_chain_id
WHERE pr.player_id = ?
`
	const standardHistoryQuery = `
SELECT h.chart_id, 1 AS is_history, h.score, cl.name AS clear_lamp,
       co.name AS combo_lamp, fc.name AS full_chain, h.updated_at
FROM player_record_histories AS h
INNER JOIN clear_lamp_types AS cl ON cl.id = h.clear_lamp_id
INNER JOIN combo_lamp_types AS co ON co.id = h.combo_lamp_id
INNER JOIN full_chain_types AS fc ON fc.id = h.full_chain_id
WHERE h.player_id = ?
`
	const worldsendCurrentQuery = `
SELECT pr.worldsend_chart_id AS chart_id, 1 AS worldsend, 0 AS is_history,
       pr.score, cl.name AS clear_lamp, co.name AS combo_lamp,
       fc.name AS full_chain, pr.updated_at
FROM player_worldsend_records AS pr
INNER JOIN clear_lamp_types AS cl ON cl.id = pr.clear_lamp_id
INNER JOIN combo_lamp_types AS co ON co.id = pr.combo_lamp_id
INNER JOIN full_chain_types AS fc ON fc.id = pr.full_chain_id
WHERE pr.player_id = ?
`
	const worldsendHistoryQuery = `
SELECT h.worldsend_chart_id AS chart_id, 1 AS worldsend, 1 AS is_history,
       h.score, cl.name AS clear_lamp, co.name AS combo_lamp,
       fc.name AS full_chain, h.updated_at
FROM player_worldsend_record_histories AS h
INNER JOIN clear_lamp_types AS cl ON cl.id = h.clear_lamp_id
INNER JOIN combo_lamp_types AS co ON co.id = h.combo_lamp_id
INNER JOIN full_chain_types AS fc ON fc.id = h.full_chain_id
WHERE h.player_id = ?
`
	queries := []string{standardCurrentQuery, standardHistoryQuery, worldsendCurrentQuery, worldsendHistoryQuery}
	rows := make([]entity.ChunirecDateStored, 0)
	for _, query := range queries {
		var batch []chunirecDateRecordRow
		if err := exec.SelectContext(ctx, &batch, query, playerID); err != nil {
			return nil, fmt.Errorf("failed to load player records for chunirec date correction: %w", err)
		}
		for _, row := range batch {
			rows = append(rows, entity.ChunirecDateStored{
				ChartID: row.ChartID, Worldsend: row.Worldsend, History: row.History,
				Score: row.Score, ClearLamp: row.ClearLamp, ComboLamp: row.ComboLamp,
				FullChain: row.FullChain, UpdatedAt: row.UpdatedAt,
			})
		}
	}
	return rows, nil
}

func (r *chunirecDateRepository) Apply(ctx context.Context, exec domainrepo.Executor, playerID int, plan entity.ChunirecDatePlan) error {
	if plan.InitialSyncAt == nil || len(plan.Changes)+len(plan.Histories) == 0 {
		return fmt.Errorf("chunirec date correction requires initial sync and at least one change")
	}
	groups := make(map[chunirecDateUpdateGroup][]entity.ChunirecDateChange)
	for _, change := range plan.Changes {
		group := chunirecDateUpdateGroup{worldsend: change.Worldsend, history: change.History}
		groups[group] = append(groups[group], change)
	}
	for group, groupChanges := range groups {
		if err := applyChunirecDateGroup(ctx, exec, playerID, group, groupChanges); err != nil {
			return err
		}
	}
	if err := insertChunirecDateHistories(ctx, exec, playerID, plan.Histories); err != nil {
		return err
	}
	if _, err := exec.ExecContext(ctx, `
INSERT INTO chunirec_date_corrections (player_id, initial_sync_at)
VALUES (?, ?)
ON DUPLICATE KEY UPDATE applied_at = CURRENT_TIMESTAMP`, playerID, *plan.InitialSyncAt); err != nil {
		return fmt.Errorf("failed to mark chunirec date correction: %w", err)
	}
	return nil
}

type chunirecDateUpdateGroup struct {
	worldsend bool
	history   bool
}

func applyChunirecDateGroup(ctx context.Context, exec domainrepo.Executor, playerID int, group chunirecDateUpdateGroup, changes []entity.ChunirecDateChange) error {
	table, column := "player_records", "chart_id"
	if group.worldsend {
		table, column = "player_worldsend_records", "worldsend_chart_id"
	}
	if group.history {
		if group.worldsend {
			table = "player_worldsend_record_histories"
		} else {
			table = "player_record_histories"
		}
	}

	// 変更数が多いため、譜面ごとの UPDATE ではなく同一表をまとめて更新する。
	// before を CASE と WHERE の両方に含め、プレビュー後に変化した行を誤更新しない。
	const chunkSize = 200
	for start := 0; start < len(changes); start += chunkSize {
		end := min(start+chunkSize, len(changes))
		chunk := changes[start:end]
		query := fmt.Sprintf("UPDATE %s SET updated_at = CASE %s END WHERE player_id = ? AND (%s)", table, buildChunirecDateCase(column, len(chunk)), buildChunirecDatePredicate(column, len(chunk)))
		args := make([]any, 0, len(chunk)*5+1)
		for _, change := range chunk {
			args = append(args, change.ChartID, change.Before, change.After)
		}
		args = append(args, playerID)
		for _, change := range chunk {
			args = append(args, change.ChartID, change.Before)
		}
		result, err := exec.ExecContext(ctx, query, args...)
		if err != nil {
			return fmt.Errorf("failed to apply chunirec date correction: %w", err)
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("failed to inspect chunirec date correction: %w", err)
		}
		if affected != int64(len(chunk)) {
			return fmt.Errorf("chunirec date correction matched %d rows, want %d", affected, len(chunk))
		}
	}
	return nil
}

// insertChunirecDateHistories は chunirec の記録を履歴表へ追加する。
// 追加する行はその譜面の最古の記録より前の日時なので、主キー（プレイヤー・譜面・日時）は衝突しない。
func insertChunirecDateHistories(ctx context.Context, exec domainrepo.Executor, playerID int, histories []entity.ChunirecDateHistory) error {
	if len(histories) == 0 {
		return nil
	}
	var masters []struct {
		Kind string `db:"kind"`
		Name string `db:"name"`
		ID   int    `db:"id"`
	}
	if err := exec.SelectContext(ctx, &masters, `
SELECT 'clear' AS kind, name, id FROM clear_lamp_types
UNION ALL SELECT 'combo' AS kind, name, id FROM combo_lamp_types
UNION ALL SELECT 'chain' AS kind, name, id FROM full_chain_types`); err != nil {
		return fmt.Errorf("failed to load lamp masters for chunirec histories: %w", err)
	}
	ids := make(map[[2]string]int, len(masters))
	for _, master := range masters {
		ids[[2]string{master.Kind, master.Name}] = master.ID
	}

	byTable := make(map[bool][]any)
	for _, history := range histories {
		clearID, okClear := ids[[2]string{"clear", history.ClearLamp}]
		comboID, okCombo := ids[[2]string{"combo", history.ComboLamp}]
		chainID, okChain := ids[[2]string{"chain", history.FullChain}]
		if !okClear || !okCombo || !okChain {
			return fmt.Errorf("lamp master not found for chunirec history: chart_id=%d", history.ChartID)
		}
		byTable[history.Worldsend] = append(byTable[history.Worldsend], playerID, history.ChartID, history.Score, clearID, comboID, chainID, history.UpdatedAt)
	}

	const columns = 7
	for worldsend, args := range byTable {
		table, column := "player_record_histories", "chart_id"
		if worldsend {
			table, column = "player_worldsend_record_histories", "worldsend_chart_id"
		}
		for start := 0; start < len(args); start += info.BulkInsertChunkSize * columns {
			chunk := args[start:min(start+info.BulkInsertChunkSize*columns, len(args))]
			placeholders := strings.TrimSuffix(strings.Repeat("(?, ?, ?, ?, ?, ?, ?), ", len(chunk)/columns), ", ")
			query := fmt.Sprintf("INSERT INTO %s (player_id, %s, score, clear_lamp_id, combo_lamp_id, full_chain_id, updated_at) VALUES %s", table, column, placeholders)
			if _, err := exec.ExecContext(ctx, query, chunk...); err != nil {
				return fmt.Errorf("failed to insert chunirec histories: %w", err)
			}
		}
	}
	return nil
}

func buildChunirecDateCase(column string, count int) string {
	var query string
	for i := 0; i < count; i++ {
		query += fmt.Sprintf(" WHEN %s = ? AND updated_at = ? THEN ?", column)
	}
	return query
}

func buildChunirecDatePredicate(column string, count int) string {
	var query string
	for i := 0; i < count; i++ {
		if i > 0 {
			query += " OR "
		}
		query += fmt.Sprintf("(%s = ? AND updated_at = ?)", column)
	}
	return query
}
