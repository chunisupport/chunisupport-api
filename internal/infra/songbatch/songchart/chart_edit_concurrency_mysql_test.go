package songchart_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	infrarepo "github.com/chunisupport/chunisupport-api/internal/infra/repository"
	"github.com/chunisupport/chunisupport-api/internal/infra/songbatch/songchart"
	"github.com/chunisupport/chunisupport-api/internal/infra/songbatch/songchart/songcharttest"
	"github.com/chunisupport/chunisupport-api/internal/infra/transaction"
	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// afterChartsLoadedExecutor は同期が譜面を読み終えた直後に処理を差し込み、編集と確実に重なる状況を作ります。
type afterChartsLoadedExecutor struct {
	*sqlx.Tx
	afterChartsLoaded func()
}

func (e *afterChartsLoadedExecutor) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	// 譜面の次に読むWORLD'S END譜面の取得を、譜面を読み終えた合図に使います。
	if strings.Contains(query, "FROM worldsend_charts") {
		e.afterChartsLoaded()
	}
	return e.Tx.QueryContext(ctx, query, args...)
}

func TestSyncToMySQL_同期中に編集者が保存した譜面定数を上書きしない(t *testing.T) {
	// Given: 定数14.5（未確定）の譜面と、ノーツ数だけを補うデータソース
	const displayID = "0000000000000001"
	db := mysqltest.NewDatabase(t, "")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, err := db.ExecContext(ctx, `INSERT INTO songs (id, display_id, title, artist, genre_id, official_idx) VALUES (1, ?, '楽曲', '作曲者', 1, '100')`, displayID)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO charts (song_id, difficulty_id, const, is_const_unknown) VALUES (1, 4, 14.5, 1)`)
	require.NoError(t, err)
	source, err := songchart.NewSongChartWorkspace(ctx, songchart.Config{Genres: songcharttest.Genres(), Difficulties: songcharttest.Difficulties(), DSN: "file:" + t.Name() + "?mode=memory&cache=shared&_pragma=foreign_keys(ON)"})
	require.NoError(t, err)
	defer source.Close()
	_, err = source.DB().ExecContext(ctx, `INSERT INTO songs (id, display_id, title, artist, genre_id, official_idx, is_worldsend, is_deleted) VALUES (1, ?, '楽曲', '作曲者', 1, '100', 0, 0)`, displayID)
	require.NoError(t, err)
	_, err = source.DB().ExecContext(ctx, `INSERT INTO charts (song_id, difficulty_id, const, is_const_unknown, notes) VALUES (1, 4, 14.5, 1, 1234)`)
	require.NoError(t, err)

	tm := transaction.NewTransactionManager(db)
	songRepo := infrarepo.NewSongRepository(db)
	edited := make(chan error, 1)
	editConstant := func() {
		edited <- tm.Transactional(ctx, func(tx repository.Executor) error {
			if _, err := songRepo.FindByDisplayIDForChange(ctx, tx, displayID); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `UPDATE charts SET const = 14.8, is_const_unknown = 0 WHERE song_id = 1`)
			return err
		})
	}

	// When: 同期が譜面を読み終えてから書き込むまでの間に、編集者が定数を14.8（確定）で保存する
	syncTx, err := db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = syncTx.Rollback() }()
	executor := &afterChartsLoadedExecutor{Tx: syncTx, afterChartsLoaded: func() {
		go editConstant()
		select {
		case err := <-edited:
			edited <- err
		case <-time.After(time.Second):
			// 同期のロックを待っているため、同期を先に進めます。
		}
	}}
	require.NoError(t, source.SyncToMySQL(ctx, executor, songchart.SyncOptions{}))
	require.NoError(t, syncTx.Commit())
	require.NoError(t, <-edited)

	// Then: 編集者の定数が残り、データソースのノーツ数も反映される
	var chart struct {
		Const          float64 `db:"const"`
		IsConstUnknown bool    `db:"is_const_unknown"`
		Notes          int     `db:"notes"`
	}
	require.NoError(t, db.GetContext(ctx, &chart, `SELECT const, is_const_unknown, notes FROM charts WHERE song_id = 1`))
	assert.InDelta(t, 14.8, chart.Const, 0.001)
	assert.False(t, chart.IsConstUnknown)
	assert.Equal(t, 1234, chart.Notes)
}
