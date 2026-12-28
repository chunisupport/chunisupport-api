package songchart

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/songbatch"
	"github.com/chunisupport/chunisupport-api/internal/infra/songbatch/songchart/songcharttest"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

func TestBulkSyncSongUnlockRequired(t *testing.T) {
	ctx := context.Background()
	ws, err := NewSongChartWorkspace(ctx, Config{Genres: songcharttest.Genres(), Difficulties: songcharttest.Difficulties(), DSN: "file:" + t.Name() + "?mode=memory&cache=shared&_pragma=foreign_keys(ON)"})
	require.NoError(t, err)
	defer ws.Close()
	_, err = ws.DB().ExecContext(ctx, `ALTER TABLE songs ADD COLUMN name_folder_id INTEGER NOT NULL DEFAULT 17`)
	require.NoError(t, err)

	base := songInsertRecord{DisplayID: "disp-001", Title: "Song", Artist: "Artist", GenreID: sql.NullInt64{Int64: 1, Valid: true}, OfficialIdx: "OFF001", NameFolderID: 1}
	require.NoError(t, bulkInsertMySQLSongs(ctx, ws.DB(), []songInsertRecord{base}, 1))
	var value int
	require.NoError(t, ws.DB().GetContext(ctx, &value, `SELECT unlock_required FROM songs WHERE id = 1`))
	assert.Zero(t, value)

	// 解禁済みの楽曲が要解禁に戻ることはないため、既存楽曲の false→true はデータソースの値でも反映しない
	base.UnlockRequired = sql.NullInt64{Int64: 1, Valid: true}
	require.NoError(t, bulkUpdateMySQLSongs(ctx, ws.DB(), []songUpdateRecord{{ID: 1, record: base}}, 1))
	require.NoError(t, ws.DB().GetContext(ctx, &value, `SELECT unlock_required FROM songs WHERE id = 1`))
	assert.Zero(t, value)

	_, err = ws.DB().ExecContext(ctx, `UPDATE songs SET unlock_required = 1 WHERE id = 1`)
	require.NoError(t, err)

	base.UnlockRequired = sql.NullInt64{}
	require.NoError(t, bulkUpdateMySQLSongs(ctx, ws.DB(), []songUpdateRecord{{ID: 1, record: base}}, 1))
	require.NoError(t, ws.DB().GetContext(ctx, &value, `SELECT unlock_required FROM songs WHERE id = 1`))
	assert.Equal(t, 1, value)

	base.UnlockRequired = sql.NullInt64{Int64: 0, Valid: true}
	require.NoError(t, bulkUpdateMySQLSongs(ctx, ws.DB(), []songUpdateRecord{{ID: 1, record: base}}, 1))
	require.NoError(t, ws.DB().GetContext(ctx, &value, `SELECT unlock_required FROM songs WHERE id = 1`))
	assert.Zero(t, value)
}

// TestChartKey はチャートキーの生成を確認
func TestChartKey(t *testing.T) {
	t.Parallel()

	tests := []struct {
		songID       int
		difficultyID int
		expected     string
	}{
		{1, 1, "1:1"},
		{100, 5, "100:5"},
		{0, 0, "0:0"},
	}

	for _, tt := range tests {
		result := chartKey(tt.songID, tt.difficultyID)
		if result != tt.expected {
			t.Errorf("chartKey(%d, %d) = %s, expected %s", tt.songID, tt.difficultyID, result, tt.expected)
		}
	}
}

// TestNullableInt は sql.NullInt64 から適切な値を返すことを確認
func TestNullableInt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		value    sql.NullInt64
		expected any
	}{
		{"valid value", sql.NullInt64{Int64: 100, Valid: true}, int64(100)},
		{"null value", sql.NullInt64{Valid: false}, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := nullableInt(tt.value)
			if result != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}

// TestNullableString は sql.NullString から適切な値を返すことを確認
func TestNullableString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		value    sql.NullString
		expected any
	}{
		{"valid value", sql.NullString{String: "test", Valid: true}, "test"},
		{"null value", sql.NullString{Valid: false}, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := nullableString(tt.value)
			if result != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}

// TestParseSQLStatements は SQL 文を正しく分割することを確認
func TestParseSQLStatements(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "single statement",
			input:    "CREATE TABLE test (id INT);",
			expected: []string{"CREATE TABLE test (id INT)"},
		},
		{
			name:     "multiple statements",
			input:    "CREATE TABLE a (id INT); CREATE TABLE b (id INT);",
			expected: []string{"CREATE TABLE a (id INT)", "CREATE TABLE b (id INT)"},
		},
		{
			name:     "with whitespace",
			input:    "  SELECT 1;  \n  SELECT 2;  ",
			expected: []string{"SELECT 1", "SELECT 2"},
		},
		{
			name:     "empty statements ignored",
			input:    "SELECT 1;; ; SELECT 2;",
			expected: []string{"SELECT 1", "SELECT 2"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result := parseSQLStatements(tt.input)
			if len(result) != len(tt.expected) {
				t.Fatalf("expected %d statements, got %d", len(tt.expected), len(result))
			}
			for i, stmt := range result {
				if stmt != tt.expected[i] {
					t.Errorf("statement %d: expected %q, got %q", i, tt.expected[i], stmt)
				}
			}
		})
	}
}

// TestNewSongChartWorkspace はワークスペースの作成を確認
func TestNewSongChartWorkspace(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	ws, err := NewSongChartWorkspace(ctx, Config{
		Genres:       songcharttest.Genres(),
		Difficulties: songcharttest.Difficulties(),
		DSN:          "file:" + t.Name() + "?mode=memory&cache=shared&_pragma=foreign_keys(ON)",
	})
	if err != nil {
		t.Fatalf("failed to create workspace: %v", err)
	}
	defer ws.Close()
	assert.Equal(t, 1, ws.DB().Stats().MaxOpenConnections)

	// スキーマが正しく作成されていることを確認
	var count int

	// genres テーブルが存在することを確認
	err = ws.DB().GetContext(ctx, &count, "SELECT COUNT(*) FROM genres")
	if err != nil {
		t.Fatalf("genres table not created: %v", err)
	}
	if count == 0 {
		t.Errorf("expected genres to be populated")
	}

	// difficulties テーブルが存在することを確認
	err = ws.DB().GetContext(ctx, &count, "SELECT COUNT(*) FROM difficulties")
	if err != nil {
		t.Fatalf("difficulties table not created: %v", err)
	}
	if count == 0 {
		t.Errorf("expected difficulties to be populated")
	}

	// songs テーブルが存在することを確認
	_, err = ws.DB().ExecContext(ctx, "SELECT * FROM songs LIMIT 1")
	if err != nil {
		t.Fatalf("songs table not created: %v", err)
	}

	// charts テーブルが存在することを確認
	_, err = ws.DB().ExecContext(ctx, "SELECT * FROM charts LIMIT 1")
	if err != nil {
		t.Fatalf("charts table not created: %v", err)
	}

	// worldsend_charts テーブルが存在することを確認
	_, err = ws.DB().ExecContext(ctx, "SELECT * FROM worldsend_charts LIMIT 1")
	if err != nil {
		t.Fatalf("worldsend_charts table not created: %v", err)
	}
}

func TestNewSongChartWorkspace_デフォルトDSNも接続数を1に制限する(t *testing.T) {
	// Given
	ctx := context.Background()

	// When
	ws, err := NewSongChartWorkspace(ctx, Config{Genres: songcharttest.Genres(), Difficulties: songcharttest.Difficulties()})
	require.NoError(t, err)
	defer ws.Close()

	// Then
	assert.Equal(t, 1, ws.DB().Stats().MaxOpenConnections)
	_, err = ws.DB().ExecContext(ctx, `INSERT INTO songs (display_id, title, artist, genre_id, official_idx) VALUES ('default', 'Title', 'Artist', 1, 'DEFAULT')`)
	assert.NoError(t, err)
}

func TestNewSongChartWorkspace_MySQLから渡したジャンルを外部キーの参照先にする(t *testing.T) {
	// Given: MySQL に新ジャンル（ID 8）が追加された状態
	ctx := context.Background()
	genres := append(songcharttest.Genres(), songbatch.Genre{ID: 8, Name: "新ジャンル"})

	// When
	ws, err := NewSongChartWorkspace(ctx, Config{Genres: genres, Difficulties: songcharttest.Difficulties()})
	require.NoError(t, err)
	defer ws.Close()
	_, err = ws.DB().ExecContext(ctx, `INSERT INTO songs (display_id, title, artist, genre_id, official_idx) VALUES ('new-genre', 'Title', 'Artist', 8, 'NEW')`)

	// Then: 新ジャンルの楽曲も外部キー違反にならない
	assert.NoError(t, err)
}

// TestLoadWorkspaceSongs はワークスペースからの楽曲読み込みを確認
func TestLoadWorkspaceSongs(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	ws, err := NewSongChartWorkspace(ctx, Config{
		Genres:       songcharttest.Genres(),
		Difficulties: songcharttest.Difficulties(),
		DSN:          "file:" + t.Name() + "?mode=memory&cache=shared&_pragma=foreign_keys(ON)",
	})
	if err != nil {
		t.Fatalf("failed to create workspace: %v", err)
	}
	defer ws.Close()

	// テストデータ挿入
	_, err = ws.DB().ExecContext(ctx, `
		INSERT INTO songs (display_id, title, reading, artist, genre_id, official_idx, is_worldsend, is_deleted)
		VALUES 
			('disp-001', 'Song 1', 'そんぐ1', 'Artist 1', 1, 'OFF001', 0, 0),
			('disp-002', 'Song 2', NULL, 'Artist 2', 2, 'OFF002', 0, 0)
	`)
	if err != nil {
		t.Fatalf("failed to insert test songs: %v", err)
	}

	songs, err := ws.loadWorkspaceSongs(ctx)
	if err != nil {
		t.Fatalf("loadWorkspaceSongs returned error: %v", err)
	}

	if len(songs) != 2 {
		t.Errorf("expected 2 songs, got %d", len(songs))
	}

	// 順序を確認（ORDER BY id）
	if songs[0].Title != "Song 1" || songs[1].Title != "Song 2" {
		t.Errorf("songs not in expected order")
	}
	if !songs[0].Reading.Valid || songs[0].Reading.String != "そんぐ1" {
		t.Errorf("expected reading 'そんぐ1', got %+v", songs[0].Reading)
	}
	if songs[1].Reading.Valid {
		t.Errorf("expected null reading, got %+v", songs[1].Reading)
	}
}

// TestLoadWorkspaceCharts はワークスペースからの譜面読み込みを確認
func TestLoadWorkspaceCharts(t *testing.T) {
	t.Parallel()

	// Given: NULL・0・実際の値が区別できる3件の譜面を用意する
	ctx := context.Background()
	ws, err := NewSongChartWorkspace(ctx, Config{
		Genres:       songcharttest.Genres(),
		Difficulties: songcharttest.Difficulties(),
		DSN:          "file:" + t.Name() + "?mode=memory&cache=shared&_pragma=foreign_keys(ON)",
	})
	require.NoError(t, err)
	defer ws.Close()

	_, err = ws.DB().ExecContext(ctx, `
		INSERT INTO songs (id, display_id, title, artist, genre_id, official_idx, is_worldsend, is_deleted)
		VALUES
			(1, 'disp-001', 'Song 1', 'Artist 1', 1, 'OFF001', 0, 0),
			(2, 'disp-002', 'Song 2', 'Artist 2', 1, 'OFF002', 0, 0)
	`)
	require.NoError(t, err)

	_, err = ws.DB().ExecContext(ctx, `
		INSERT INTO charts (song_id, difficulty_id, const, is_const_unknown, notes, notes_designer)
		VALUES
			(1, 1, 5.0, 0, 0, 'Designer A'),
			(1, 2, 8.5, 1, 750, NULL),
			(2, 3, 12.5, 0, NULL, 'Designer C')
	`)
	require.NoError(t, err)

	// When: ワークスペースから譜面を読み込む
	charts, err := ws.loadWorkspaceCharts(ctx)
	require.NoError(t, err)

	// Then: 3件すべての列が固定の期待値と一致する
	expected := []workspaceChart{
		{ID: 1, SongID: 1, DifficultyID: 1, Const: 5.0, IsConstUnknown: false, Notes: sql.NullInt64{Int64: 0, Valid: true}, NotesDesigner: sql.NullString{String: "Designer A", Valid: true}},
		{ID: 2, SongID: 1, DifficultyID: 2, Const: 8.5, IsConstUnknown: true, Notes: sql.NullInt64{Int64: 750, Valid: true}, NotesDesigner: sql.NullString{}},
		{ID: 3, SongID: 2, DifficultyID: 3, Const: 12.5, IsConstUnknown: false, Notes: sql.NullInt64{}, NotesDesigner: sql.NullString{String: "Designer C", Valid: true}},
	}
	assert.Equal(t, expected, charts)
}

// TestResolveChartUpdate はSQLのnullable値を介しても、通常・大型更新の保存方針と定数・ノーツ数が維持されることを検証します。
func TestResolveChartUpdate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		existing        mysqlChart
		exists          bool
		chart           workspaceChart
		opts            SyncOptions
		expectedAction  songbatch.ChartUpdateAction
		expectedConst   float64
		expectedUnknown bool
		expectedNotes   sql.NullInt64
	}{
		{
			name:            "競合譜面は他ソースの定数を反映せずノーツ数は補完する",
			existing:        mysqlChart{Const: 14.5, IsConstUnknown: true},
			exists:          true,
			chart:           workspaceChart{Const: 14.8, PreserveConstant: true, Notes: sql.NullInt64{Valid: true, Int64: 500}},
			expectedAction:  songbatch.ChartUpdate,
			expectedConst:   14.5,
			expectedUnknown: true,
			expectedNotes:   sql.NullInt64{Valid: true, Int64: 500},
		},
		// 挿入ケース
		{
			name:            "Insert Standard",
			exists:          false,
			chart:           workspaceChart{Const: 10.5, IsConstUnknown: true, Notes: sql.NullInt64{Valid: true, Int64: 500}},
			opts:            SyncOptions{},
			expectedAction:  songbatch.ChartInsert,
			expectedConst:   10.5,
			expectedUnknown: true,
			expectedNotes:   sql.NullInt64{Valid: true, Int64: 500},
		},
		{
			name:            "Insert MajorUpdate Low Level",
			exists:          false,
			chart:           workspaceChart{Const: 5.0, IsConstUnknown: true, Notes: sql.NullInt64{Valid: true, Int64: 300}},
			opts:            SyncOptions{MajorUpdate: true},
			expectedAction:  songbatch.ChartInsert,
			expectedConst:   5.0,
			expectedUnknown: false, // 既知に強制
			expectedNotes:   sql.NullInt64{Valid: true, Int64: 300},
		},
		{
			name:            "Insert MajorUpdate High Level",
			exists:          false,
			chart:           workspaceChart{Const: 12.0, IsConstUnknown: false, Notes: sql.NullInt64{Valid: false}},
			opts:            SyncOptions{MajorUpdate: true},
			expectedAction:  songbatch.ChartInsert,
			expectedConst:   12.0,
			expectedUnknown: true, // 不明に強制
			expectedNotes:   sql.NullInt64{Valid: false},
		},

		// 標準更新ケース
		{
			name:            "Standard Const Mismatch",
			existing:        mysqlChart{Const: 10.0, IsConstUnknown: false, Notes: sql.NullInt64{Valid: true, Int64: 400}},
			exists:          true,
			chart:           workspaceChart{Const: 10.5, IsConstUnknown: false, Notes: sql.NullInt64{Valid: false}},
			opts:            SyncOptions{},
			expectedAction:  songbatch.ChartSkip,
			expectedConst:   10.0, // 既存値を維持
			expectedUnknown: false,
			expectedNotes:   sql.NullInt64{Valid: true, Int64: 400}, // 既存ノーツを維持
		},
		{
			name:            "Standard Const Match Notes Update",
			existing:        mysqlChart{Const: 10.0, IsConstUnknown: false, Notes: sql.NullInt64{Valid: false}},
			exists:          true,
			chart:           workspaceChart{Const: 10.0, IsConstUnknown: false, Notes: sql.NullInt64{Valid: true, Int64: 100}},
			opts:            SyncOptions{},
			expectedAction:  songbatch.ChartUpdate,
			expectedConst:   10.0,
			expectedUnknown: false,
			expectedNotes:   sql.NullInt64{Valid: true, Int64: 100},
		},
		{
			name:            "Standard Unknown to Known (Value Change)",
			existing:        mysqlChart{Const: 14.0, IsConstUnknown: true, Notes: sql.NullInt64{Valid: true, Int64: 600}},
			exists:          true,
			chart:           workspaceChart{Const: 14.2, IsConstUnknown: false, Notes: sql.NullInt64{Valid: false}},
			opts:            SyncOptions{},
			expectedAction:  songbatch.ChartUpdate,
			expectedConst:   14.2,
			expectedUnknown: false,
			expectedNotes:   sql.NullInt64{Valid: true, Int64: 600}, // 既存ノーツを維持
		},
		{
			name:            "Standard Unknown to Known",
			existing:        mysqlChart{Const: 10.0, IsConstUnknown: true, Notes: sql.NullInt64{Valid: false}},
			exists:          true,
			chart:           workspaceChart{Const: 10.0, IsConstUnknown: false, Notes: sql.NullInt64{Valid: true, Int64: 200}},
			opts:            SyncOptions{},
			expectedAction:  songbatch.ChartUpdate,
			expectedConst:   10.0,
			expectedUnknown: false,
			expectedNotes:   sql.NullInt64{Valid: true, Int64: 200},
		},
		{
			name:            "Standard Known to Unknown",
			existing:        mysqlChart{Const: 10.0, IsConstUnknown: false, Notes: sql.NullInt64{Valid: true, Int64: 350}},
			exists:          true,
			chart:           workspaceChart{Const: 10.0, IsConstUnknown: true, Notes: sql.NullInt64{Valid: false}},
			opts:            SyncOptions{},
			expectedAction:  songbatch.ChartSkip, // ブロック
			expectedConst:   10.0,
			expectedUnknown: false,
			expectedNotes:   sql.NullInt64{Valid: true, Int64: 350}, // 既存ノーツを維持
		},

		// MajorUpdate ケース
		{
			name:            "MajorUpdate Low Level Force Update",
			existing:        mysqlChart{Const: 5.5, IsConstUnknown: true, Notes: sql.NullInt64{Valid: true, Int64: 450}},
			exists:          true,
			chart:           workspaceChart{Const: 5.0, IsConstUnknown: false, Notes: sql.NullInt64{Valid: false}}, // 公式値 5.0
			opts:            SyncOptions{MajorUpdate: true},
			expectedAction:  songbatch.ChartUpdate,
			expectedConst:   5.0,
			expectedUnknown: false,
			expectedNotes:   sql.NullInt64{Valid: true, Int64: 450}, // 既存ノーツを維持
		},
		{
			name:            "MajorUpdate High Level No Contradiction",
			existing:        mysqlChart{Const: 14.2, IsConstUnknown: false, Notes: sql.NullInt64{Valid: true, Int64: 700}},
			exists:          true,
			chart:           workspaceChart{Const: 14.0, IsConstUnknown: true, Notes: sql.NullInt64{Valid: false}}, // レベル14
			opts:            SyncOptions{MajorUpdate: true},
			expectedAction:  songbatch.ChartUpdate, // Unknown=true に設定するため更新
			expectedConst:   14.2,                  // 既存値を維持
			expectedUnknown: true,
			expectedNotes:   sql.NullInt64{Valid: true, Int64: 700}, // 既存ノーツを維持
		},
		{
			name:            "MajorUpdate High Level Contradiction (Low)",
			existing:        mysqlChart{Const: 13.9, IsConstUnknown: false, Notes: sql.NullInt64{Valid: true, Int64: 800}},
			exists:          true,
			chart:           workspaceChart{Const: 14.0, IsConstUnknown: true, Notes: sql.NullInt64{Valid: false}}, // レベル14
			opts:            SyncOptions{MajorUpdate: true},
			expectedAction:  songbatch.ChartUpdate,
			expectedConst:   14.0, // 上書き
			expectedUnknown: true,
			expectedNotes:   sql.NullInt64{Valid: true, Int64: 800}, // 既存ノーツを維持
		},
		{
			name:            "MajorUpdate High Level Contradiction (High)",
			existing:        mysqlChart{Const: 14.6, IsConstUnknown: false, Notes: sql.NullInt64{Valid: true, Int64: 900}},
			exists:          true,
			chart:           workspaceChart{Const: 14.0, IsConstUnknown: true, Notes: sql.NullInt64{Valid: false}}, // レベル14
			opts:            SyncOptions{MajorUpdate: true},
			expectedAction:  songbatch.ChartUpdate,
			expectedConst:   14.0, // 上書き
			expectedUnknown: true,
			expectedNotes:   sql.NullInt64{Valid: true, Int64: 900}, // 既存ノーツを維持
		},
		// ノーツ数のNULL上書き防止テスト
		{
			name:            "Prevent NULL Overwrite - Existing Notes",
			existing:        mysqlChart{Const: 10.0, IsConstUnknown: false, Notes: sql.NullInt64{Valid: true, Int64: 500}},
			exists:          true,
			chart:           workspaceChart{Const: 10.0, IsConstUnknown: false, Notes: sql.NullInt64{Valid: false}},
			opts:            SyncOptions{},
			expectedAction:  songbatch.ChartSkip,
			expectedConst:   10.0,
			expectedUnknown: false,
			expectedNotes:   sql.NullInt64{Valid: true, Int64: 500}, // 既存ノーツを保持
		},
		{
			name:            "Allow Notes Update - NULL to Value",
			existing:        mysqlChart{Const: 10.0, IsConstUnknown: false, Notes: sql.NullInt64{Valid: false}},
			exists:          true,
			chart:           workspaceChart{Const: 10.0, IsConstUnknown: false, Notes: sql.NullInt64{Valid: true, Int64: 250}},
			opts:            SyncOptions{},
			expectedAction:  songbatch.ChartUpdate,
			expectedConst:   10.0,
			expectedUnknown: false,
			expectedNotes:   sql.NullInt64{Valid: true, Int64: 250}, // 新しいノーツを設定
		},
		{
			name:            "MajorUpdate Prevent NULL Overwrite",
			existing:        mysqlChart{Const: 12.0, IsConstUnknown: false, Notes: sql.NullInt64{Valid: true, Int64: 650}},
			exists:          true,
			chart:           workspaceChart{Const: 12.0, IsConstUnknown: false, Notes: sql.NullInt64{Valid: false}},
			opts:            SyncOptions{MajorUpdate: true},
			expectedAction:  songbatch.ChartUpdate, // Unknown=trueに変更されるため更新
			expectedConst:   12.0,
			expectedUnknown: true,
			expectedNotes:   sql.NullInt64{Valid: true, Int64: 650}, // 既存ノーツを保持
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, u, n, _, a := resolveChartUpdate(tt.existing, tt.exists, tt.chart, tt.opts)
			if c != tt.expectedConst {
				t.Errorf("const mismatch: got %v, want %v", c, tt.expectedConst)
			}
			if u != tt.expectedUnknown {
				t.Errorf("unknown mismatch: got %v, want %v", u, tt.expectedUnknown)
			}
			if n.Valid != tt.expectedNotes.Valid || (n.Valid && n.Int64 != tt.expectedNotes.Int64) {
				t.Errorf("notes mismatch: got %+v, want %+v", n, tt.expectedNotes)
			}
			if a != tt.expectedAction {
				t.Errorf("action mismatch: got %v, want %v", a, tt.expectedAction)
			}
		})
	}
}

// TestResolveChartUpdatePreservesComplementaryValuesWhileApplyingValidUpdate は定数を確定する更新で補完値が欠落していても、既存のノーツ数と製作者を保持することを検証します。
func TestResolveChartUpdatePreservesComplementaryValuesWhileApplyingValidUpdate(t *testing.T) {
	t.Parallel()

	existing := mysqlChart{
		Const:          14.0,
		IsConstUnknown: true,
		Notes:          sql.NullInt64{Int64: 700, Valid: true},
		NotesDesigner:  sql.NullString{String: "Existing Designer", Valid: true},
	}
	incoming := workspaceChart{
		Const:          14.2,
		IsConstUnknown: false,
	}

	finalConst, finalUnknown, finalNotes, finalDesigner, action := resolveChartUpdate(existing, true, incoming, SyncOptions{})
	if action != songbatch.ChartUpdate || finalConst != 14.2 || finalUnknown {
		t.Fatalf("valid update was not applied: action=%v const=%v unknown=%v", action, finalConst, finalUnknown)
	}
	if !finalNotes.Valid || finalNotes.Int64 != 700 {
		t.Fatalf("existing notes were not preserved: %+v", finalNotes)
	}
	if !finalDesigner.Valid || finalDesigner.String != "Existing Designer" {
		t.Fatalf("existing notes designer was not preserved: %+v", finalDesigner)
	}
}

func TestBulkUpdateMySQLSongs_PreservesExistingReadingWhenSourceIsEmpty(t *testing.T) {
	// Given
	ctx := context.Background()
	ws, err := NewSongChartWorkspace(ctx, Config{Genres: songcharttest.Genres(), Difficulties: songcharttest.Difficulties(), DSN: "file:" + t.Name() + "?mode=memory&cache=shared&_pragma=foreign_keys(ON)"})
	require.NoError(t, err)
	defer ws.Close()
	_, err = ws.DB().ExecContext(ctx, `
		INSERT INTO songs (id, display_id, title, reading, artist, genre_id, official_idx, is_worldsend, is_deleted)
		VALUES (1, 'disp-001', 'Song', '手動読み', 'Artist', 1, 'OFF001', 0, 0)
	`)
	require.NoError(t, err)

	// When
	err = bulkUpdateMySQLSongs(ctx, ws.DB(), []songUpdateRecord{{
		ID: 1,
		record: songInsertRecord{
			DisplayID:   "disp-001",
			Title:       "Song",
			Reading:     sql.NullString{},
			Artist:      "Artist",
			GenreID:     sql.NullInt64{Int64: 1, Valid: true},
			OfficialIdx: "OFF001",
			IsWorldsend: 0,
			IsNew:       0,
		},
	}}, 1)
	require.NoError(t, err)

	// Then
	var reading sql.NullString
	require.NoError(t, ws.DB().GetContext(ctx, &reading, `SELECT reading FROM songs WHERE id = 1`))
	assert.Equal(t, sql.NullString{String: "手動読み", Valid: true}, reading)
}

// TestBuildBulkUpdateSongsSQL は生成 SQL の構造を確認します。
func TestBuildBulkUpdateSongsSQL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		n              int
		wantWhenCount  int
		wantWhereCount int
	}{
		{"1件", 1, 1, 1},
		{"3件", 3, 3, 3},
		{"10件", 10, 10, 10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			sql := buildBulkUpdateSongsSQL(tt.n)

			if !strings.Contains(sql, "UPDATE songs") {
				t.Error("UPDATE songs が含まれていません")
			}

			for _, col := range []string{"display_id", "title", "wiki_page_title", "reading", "artist", "genre_id", "bpm", "released_at", "jacket", "is_worldsend", "is_new", "unlock_required"} {
				if !strings.Contains(sql, col+" = CASE") {
					t.Errorf("列 %s の CASE ブロックが含まれていません", col)
				}
			}

			gotWhen := strings.Count(sql, "WHEN id = ?")
			wantWhen := 12 * tt.wantWhenCount
			if gotWhen != wantWhen {
				t.Errorf("WHEN 節の数: got %d, want %d", gotWhen, wantWhen)
			}

			whereStart := strings.Index(sql, "WHERE id IN (")
			if whereStart == -1 {
				t.Fatal("WHERE id IN が含まれていません")
			}
			gotWhere := strings.Count(sql[whereStart:], "?")
			if gotWhere != tt.wantWhereCount {
				t.Errorf("WHERE IN の ? の数: got %d, want %d", gotWhere, tt.wantWhereCount)
			}
		})
	}
}

// TestBuildBulkInsertSongsSQL は新規楽曲のINSERTが既存楽曲を更新しないことを確認します。
func TestBuildBulkInsertSongsSQL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		n    int
	}{
		{name: "1件", n: 1},
		{name: "3件", n: 3},
		{name: "500件", n: 500},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			query := buildBulkInsertSongsSQL(tt.n)
			if !strings.Contains(query, "INSERT INTO songs") {
				t.Error("INSERT INTO songs が含まれていません")
			}
			if strings.Contains(query, "ON DUPLICATE KEY UPDATE") {
				t.Error("既存楽曲を暗黙更新するUPSERT句が含まれています")
			}

			if got, want := strings.Count(query, "?"), tt.n*songInsertColumnCount; got != want {
				t.Errorf("プレースホルダー数: got %d, want %d", got, want)
			}
		})
	}
}

// TestBuildBulkInsertChartsSQL は新規譜面のINSERTがAUTO_INCREMENTを浪費するUPSERT句を含まないことを確認します。
func TestBuildBulkInsertChartsSQL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		build       func(n int) string
		n           int
		wantTable   string
		columnCount int
	}{
		{name: "charts 1件", build: buildBulkInsertChartsSQL, n: 1, wantTable: "INSERT INTO charts", columnCount: chartInsertColumnCount},
		{name: "charts 3件", build: buildBulkInsertChartsSQL, n: 3, wantTable: "INSERT INTO charts", columnCount: chartInsertColumnCount},
		{name: "worldsend_charts 1件", build: buildBulkInsertWorldsendChartsSQL, n: 1, wantTable: "INSERT INTO worldsend_charts", columnCount: worldsendChartInsertColumnCount},
		{name: "worldsend_charts 3件", build: buildBulkInsertWorldsendChartsSQL, n: 3, wantTable: "INSERT INTO worldsend_charts", columnCount: worldsendChartInsertColumnCount},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// When
			query := tt.build(tt.n)

			// Then
			assert.Contains(t, query, tt.wantTable)
			assert.NotContains(t, query, "ON DUPLICATE KEY UPDATE")
			assert.Equal(t, tt.n*tt.columnCount, strings.Count(query, "?"))
		})
	}
}

// TestBuildBulkUpdateChartsSQL は生成 SQL の構造を確認します。
// データ値はすべてプレースホルダー(?) であり、SQL 文字列にリテラル値が埋め込まれないことを保証します。
func TestBuildBulkUpdateChartsSQL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		n              int
		wantWhenCount  int // 各 CASE ブロックあたりの WHEN 節の数
		wantWhereCount int // WHERE IN の (?,?) の数
	}{
		{"1件", 1, 1, 1},
		{"3件", 3, 3, 3},
		{"10件", 10, 10, 10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			sql := buildBulkUpdateChartsSQL(tt.n)

			// UPDATE 文の対象テーブルを確認
			if !strings.Contains(sql, "UPDATE charts") {
				t.Error("UPDATE charts が含まれていません")
			}

			// 4列分の CASE ブロックが存在することを確認
			for _, col := range []string{"const", "is_const_unknown", "notes", "notes_designer"} {
				if !strings.Contains(sql, col+" = CASE") {
					t.Errorf("列 %s の CASE ブロックが含まれていません", col)
				}
			}

			// WHEN 節の数を確認 (4列 × n件)
			gotWhen := strings.Count(sql, "WHEN song_id = ? AND difficulty_id = ?")
			wantWhen := 4 * tt.wantWhenCount
			if gotWhen != wantWhen {
				t.Errorf("WHEN 節の数: got %d, want %d", gotWhen, wantWhen)
			}

			// WHERE IN の (?,?) の数を確認
			gotWhere := strings.Count(sql, "(?,?)")
			if gotWhere != tt.wantWhereCount {
				t.Errorf("WHERE IN の (?,?) の数: got %d, want %d", gotWhere, tt.wantWhereCount)
			}
		})
	}
}

// TestBuildBulkUpdateWorldsendChartsSQL は生成 SQL の構造を確認します。
// データ値はすべてプレースホルダー(?) であり、SQL 文字列にリテラル値が埋め込まれないことを保証します。
func TestBuildBulkUpdateWorldsendChartsSQL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		n              int
		wantWhenCount  int // 各 CASE ブロックあたりの WHEN 節の数
		wantWhereCount int // WHERE IN の ? の数
	}{
		{"1件", 1, 1, 1},
		{"3件", 3, 3, 3},
		{"10件", 10, 10, 10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			sql := buildBulkUpdateWorldsendChartsSQL(tt.n)

			// UPDATE 文の対象テーブルを確認
			if !strings.Contains(sql, "UPDATE worldsend_charts") {
				t.Error("UPDATE worldsend_charts が含まれていません")
			}

			// 4列分の CASE ブロックが存在することを確認
			for _, col := range []string{"level_star", "attribute", "notes", "notes_designer"} {
				if !strings.Contains(sql, col+" = CASE") {
					t.Errorf("列 %s の CASE ブロックが含まれていません", col)
				}
			}

			// WHEN 節の数を確認 (4列 × n件)
			gotWhen := strings.Count(sql, "WHEN song_id = ?")
			wantWhen := 4 * tt.wantWhenCount
			if gotWhen != wantWhen {
				t.Errorf("WHEN 節の数: got %d, want %d", gotWhen, wantWhen)
			}

			if got, want := strings.Count(sql, "COALESCE(?"), 2*tt.n; got != want {
				t.Errorf("入力値優先のCOALESCE数: got %d, want %d", got, want)
			}
			assert.Equal(t, tt.n, strings.Count(sql, "COALESCE(NULLIF(notes, 0), ?, notes)"), "既存ノーツ数優先のCOALESCE数")
			if got, want := strings.Count(sql, "COALESCE(notes_designer, ?)"), tt.n; got != want {
				t.Errorf("既存譜面製作者優先のCOALESCE数: got %d, want %d", got, want)
			}

			// WHERE IN の ? の数を確認
			whereStart := strings.Index(sql, "WHERE song_id IN (")
			if whereStart == -1 {
				t.Fatal("WHERE song_id IN が含まれていません")
			}
			gotWhere := strings.Count(sql[whereStart:], "?")
			if gotWhere != tt.wantWhereCount {
				t.Errorf("WHERE IN の ? の数: got %d, want %d", gotWhere, tt.wantWhereCount)
			}
		})
	}
}

func TestBulkUpdateMySQLWorldsendCharts_PreservesExistingNotesDesigner(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	ws, err := NewSongChartWorkspace(ctx, Config{
		Genres:       songcharttest.Genres(),
		Difficulties: songcharttest.Difficulties(),
		DSN:          "file:" + t.Name() + "?mode=memory&cache=shared&_pragma=foreign_keys(ON)",
	})
	if err != nil {
		t.Fatalf("ワークスペースの作成に失敗しました: %v", err)
	}
	defer ws.Close()

	if _, err := ws.DB().ExecContext(ctx, `
		INSERT INTO songs (id, display_id, title, artist, genre_id, official_idx, is_worldsend, is_deleted)
		VALUES
			(1, 'existing', 'Existing', 'Artist', 1, '1', 1, 0),
			(2, 'missing', 'Missing', 'Artist', 1, '2', 1, 0)
	`); err != nil {
		t.Fatalf("楽曲の準備に失敗しました: %v", err)
	}
	if _, err := ws.DB().ExecContext(ctx, `
		INSERT INTO worldsend_charts (song_id, notes_designer)
		VALUES (1, 'Existing Designer'), (2, NULL)
	`); err != nil {
		t.Fatalf("譜面の準備に失敗しました: %v", err)
	}

	records := []worldsendChartUpdateRecord{
		{SongID: 1, NotesDesigner: sql.NullString{String: "Incoming Designer", Valid: true}},
		{SongID: 2, NotesDesigner: sql.NullString{String: "Incoming Designer", Valid: true}},
	}
	if err := bulkUpdateMySQLWorldsendCharts(ctx, ws.DB(), records, len(records)); err != nil {
		t.Fatalf("WORLD'S END譜面の更新に失敗しました: %v", err)
	}

	var designers []sql.NullString
	if err := ws.DB().SelectContext(ctx, &designers, `SELECT notes_designer FROM worldsend_charts ORDER BY song_id`); err != nil {
		t.Fatalf("譜面製作者の取得に失敗しました: %v", err)
	}
	if len(designers) != 2 {
		t.Fatalf("譜面製作者の件数: got %d, want 2", len(designers))
	}
	if got, want := designers[0].String, "Existing Designer"; got != want {
		t.Errorf("既存の譜面製作者: got %q, want %q", got, want)
	}
	if got, want := designers[1].String, "Incoming Designer"; got != want {
		t.Errorf("未設定の譜面製作者: got %q, want %q", got, want)
	}
}

// TestBulkUpdateMySQLWorldsendCharts_PreservesExistingNotes は手動修正済みのノーツ数が
// データソースの値で上書きされず、未設定か0の譜面にのみ補完されることを確認します。
func TestBulkUpdateMySQLWorldsendCharts_PreservesExistingNotes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		existing any
		incoming sql.NullInt64
		want     sql.NullInt64
	}{
		{"設定済みなら既存値を維持する", 1500, sql.NullInt64{Int64: 1234, Valid: true}, sql.NullInt64{Int64: 1500, Valid: true}},
		{"未設定なら補完する", nil, sql.NullInt64{Int64: 1234, Valid: true}, sql.NullInt64{Int64: 1234, Valid: true}},
		{"0なら補完する", 0, sql.NullInt64{Int64: 1234, Valid: true}, sql.NullInt64{Int64: 1234, Valid: true}},
		{"0で取り込み値がなければ0を維持する", 0, sql.NullInt64{}, sql.NullInt64{Int64: 0, Valid: true}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Given
			ctx := context.Background()
			ws, err := NewSongChartWorkspace(ctx, Config{
				Genres:       songcharttest.Genres(),
				Difficulties: songcharttest.Difficulties(),
				DSN:          "file:" + t.Name() + "?mode=memory&cache=shared&_pragma=foreign_keys(ON)",
			})
			require.NoError(t, err)
			defer ws.Close()
			_, err = ws.DB().ExecContext(ctx, `
				INSERT INTO songs (id, display_id, title, artist, genre_id, official_idx, is_worldsend, is_deleted)
				VALUES (1, 'song', 'Song', 'Artist', 1, '1', 1, 0)
			`)
			require.NoError(t, err)
			_, err = ws.DB().ExecContext(ctx, `INSERT INTO worldsend_charts (song_id, notes) VALUES (1, ?)`, tt.existing)
			require.NoError(t, err)

			// When
			err = bulkUpdateMySQLWorldsendCharts(ctx, ws.DB(), []worldsendChartUpdateRecord{{SongID: 1, Notes: tt.incoming}}, 1)
			require.NoError(t, err)

			// Then
			var got sql.NullInt64
			require.NoError(t, ws.DB().GetContext(ctx, &got, `SELECT notes FROM worldsend_charts WHERE song_id = 1`))
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestBulkUpdateMySQLSongs_PreservesExistingBPM は手動修正済みのBPMが
// データソースの値で上書きされず、未設定の楽曲にのみ補完されることを確認します。
func TestBulkUpdateMySQLSongs_PreservesExistingBPM(t *testing.T) {
	t.Parallel()

	// Given
	ctx := context.Background()
	ws, err := NewSongChartWorkspace(ctx, Config{
		Genres:       songcharttest.Genres(),
		Difficulties: songcharttest.Difficulties(),
		DSN:          "file:" + t.Name() + "?mode=memory&cache=shared&_pragma=foreign_keys(ON)",
	})
	require.NoError(t, err)
	defer ws.Close()
	_, err = ws.DB().ExecContext(ctx, `ALTER TABLE songs ADD COLUMN name_folder_id INTEGER NOT NULL DEFAULT 17`)
	require.NoError(t, err)
	_, err = ws.DB().ExecContext(ctx, `
		INSERT INTO songs (id, display_id, title, artist, genre_id, bpm, official_idx, is_worldsend, is_deleted)
		VALUES
			(1, 'existing', 'Existing', 'Artist', 1, 200, '1', 0, 0),
			(2, 'missing', 'Missing', 'Artist', 1, NULL, '2', 0, 0)
	`)
	require.NoError(t, err)

	// When
	incoming := sql.NullInt64{Int64: 180, Valid: true}
	records := []songUpdateRecord{
		{ID: 1, record: songInsertRecord{DisplayID: "existing", Title: "Existing", Artist: "Artist", OfficialIdx: "1", BPM: incoming, NameFolderID: 1}},
		{ID: 2, record: songInsertRecord{DisplayID: "missing", Title: "Missing", Artist: "Artist", OfficialIdx: "2", BPM: incoming, NameFolderID: 1}},
	}
	require.NoError(t, bulkUpdateMySQLSongs(ctx, ws.DB(), records, len(records)))

	// Then
	var bpms []sql.NullInt64
	require.NoError(t, ws.DB().SelectContext(ctx, &bpms, `SELECT bpm FROM songs ORDER BY id`))
	assert.Equal(t, []sql.NullInt64{{Int64: 200, Valid: true}, {Int64: 180, Valid: true}}, bpms)
}

// TestBulkUpdateMySQLSongs_PreservesExistingWikiPageTitle は手動修正済みのWikiページタイトルが
// データソースの値で上書きされず、未設定の楽曲にのみ補完されることを確認します。
func TestBulkUpdateMySQLSongs_PreservesExistingWikiPageTitle(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	ws, err := NewSongChartWorkspace(ctx, Config{
		Genres:       songcharttest.Genres(),
		Difficulties: songcharttest.Difficulties(),
		DSN:          "file:" + t.Name() + "?mode=memory&cache=shared&_pragma=foreign_keys(ON)",
	})
	if err != nil {
		t.Fatalf("ワークスペースの作成に失敗しました: %v", err)
	}
	defer ws.Close()
	if _, err := ws.DB().ExecContext(ctx, `ALTER TABLE songs ADD COLUMN name_folder_id INTEGER NOT NULL DEFAULT 17`); err != nil {
		t.Fatalf("名前順フォルダ列の追加に失敗しました: %v", err)
	}

	if _, err := ws.DB().ExecContext(ctx, `
		INSERT INTO songs (id, display_id, title, wiki_page_title, artist, genre_id, official_idx, is_worldsend, is_deleted)
		VALUES
			(1, 'existing', 'Existing', 'Manually Fixed', 'Artist', 1, '1', 0, 0),
			(2, 'missing', 'Missing', NULL, 'Artist', 1, '2', 0, 0)
	`); err != nil {
		t.Fatalf("楽曲の準備に失敗しました: %v", err)
	}

	incoming := sql.NullString{String: "Incoming Title", Valid: true}
	records := []songUpdateRecord{
		{ID: 1, record: songInsertRecord{DisplayID: "existing", Title: "Existing", Artist: "Artist", OfficialIdx: "1", WikiPageTitle: incoming, NameFolderID: 1}},
		{ID: 2, record: songInsertRecord{DisplayID: "missing", Title: "Missing", Artist: "Artist", OfficialIdx: "2", WikiPageTitle: incoming, NameFolderID: 1}},
	}
	if err := bulkUpdateMySQLSongs(ctx, ws.DB(), records, len(records)); err != nil {
		t.Fatalf("楽曲の更新に失敗しました: %v", err)
	}

	var titles []sql.NullString
	if err := ws.DB().SelectContext(ctx, &titles, `SELECT wiki_page_title FROM songs ORDER BY id`); err != nil {
		t.Fatalf("Wikiページタイトルの取得に失敗しました: %v", err)
	}
	if got, want := titles[0].String, "Manually Fixed"; got != want {
		t.Errorf("既存のWikiページタイトル: got %q, want %q", got, want)
	}
	if got, want := titles[1].String, "Incoming Title"; got != want {
		t.Errorf("未設定のWikiページタイトル: got %q, want %q", got, want)
	}
}

func TestSyncToMySQLResolvesNameFolderIDsFromDatabase(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	source, err := NewSongChartWorkspace(ctx, Config{Genres: songcharttest.Genres(), Difficulties: songcharttest.Difficulties(), DSN: "file:" + t.Name() + "_source?mode=memory&cache=shared&_pragma=foreign_keys(ON)"})
	require.NoError(t, err)
	defer source.Close()

	target, err := NewSongChartWorkspace(ctx, Config{Genres: songcharttest.Genres(), Difficulties: songcharttest.Difficulties(), DSN: "file:" + t.Name() + "_target?mode=memory&cache=shared&_pragma=foreign_keys(ON)"})
	require.NoError(t, err)
	defer target.Close()

	_, err = target.DB().ExecContext(ctx, `ALTER TABLE songs ADD COLUMN name_folder_id INTEGER NOT NULL DEFAULT 17`)
	require.NoError(t, err)
	_, err = target.DB().ExecContext(ctx, `CREATE TABLE name_folders (id INTEGER PRIMARY KEY, code TEXT NOT NULL UNIQUE)`)
	require.NoError(t, err)
	_, err = target.DB().ExecContext(ctx, `INSERT INTO name_folders (id, code) VALUES (9, 'KA'), (1, 'ABCD'), (6, 'UVWXYZ'), (17, 'NUMBER')`)
	require.NoError(t, err)
	createSongCatalogRevisionTable(ctx, t, target.DB())
	_, err = target.DB().ExecContext(ctx, `
		INSERT INTO songs (display_id, title, reading, artist, genre_id, official_idx, is_worldsend, is_deleted)
		VALUES ('existing', 'Old title', NULL, 'Artist', 1, 'UPDATE-1', 0, 0);
	`)
	require.NoError(t, err)
	_, err = target.DB().ExecContext(ctx, `
		INSERT INTO songs (display_id, title, reading, artist, genre_id, official_idx, is_worldsend, is_deleted)
		VALUES ('deleted-we', 'Z song', NULL, 'Artist', 1, 'DELETED-WE', 1, 1);
	`)
	require.NoError(t, err)
	_, err = source.DB().ExecContext(ctx, `
		INSERT INTO songs (display_id, title, reading, artist, genre_id, official_idx, is_worldsend, is_deleted)
		VALUES
			('existing', 'BETA title', 'カキクケコ', 'Artist', 1, 'UPDATE-1', 0, 0),
			('new', 'A new song', NULL, 'Artist', 1, 'INSERT-1', 0, 0);
	`)
	require.NoError(t, err)

	err = source.SyncToMySQL(ctx, target.DB(), SyncOptions{})
	require.NoError(t, err)

	rows, err := target.DB().QueryContext(ctx, `SELECT official_idx, name_folder_id FROM songs`)
	require.NoError(t, err)
	defer rows.Close()
	got := make(map[string]int)
	for rows.Next() {
		var officialIdx string
		var nameFolderID int
		require.NoError(t, rows.Scan(&officialIdx, &nameFolderID))
		got[officialIdx] = nameFolderID
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, map[string]int{
		"UPDATE-1":   9,
		"INSERT-1":   1,
		"DELETED-WE": 6,
	}, got)
}

// TestSyncToMySQLFillMissingReleaseDate はリリース日補完フラグの分岐を最小テーブルで検証します。
// 仕様は docs/song_batch.md と docs/chunithm_specs/date_boundary.md に従い、
// フラグ有効かつデータソース・MySQLの両方に日付がない新規楽曲だけへ実行日(JST暦日)を補完します。
func TestSyncToMySQLFillMissingReleaseDate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// Given: 前提条件
		fill             bool
		sourceReleasedAt sql.NullString
		existsInMySQL    bool
		// Then: 期待する結果（wantExecutionDate が真の場合は呼出前後のいずれかの実行日と一致すること）
		wantExecutionDate bool
		wantDate          sql.NullString
	}{
		{
			name:              "フラグ無効の新規欠落はNULLのまま",
			fill:              false,
			sourceReleasedAt:  sql.NullString{},
			existsInMySQL:     false,
			wantExecutionDate: false,
			wantDate:          sql.NullString{},
		},
		{
			name:              "フラグ有効の新規欠落は実行日で補完",
			fill:              true,
			sourceReleasedAt:  sql.NullString{},
			existsInMySQL:     false,
			wantExecutionDate: true,
		},
		{
			name:              "フラグ有効でも既存欠落はNULLを維持",
			fill:              true,
			sourceReleasedAt:  sql.NullString{},
			existsInMySQL:     true,
			wantExecutionDate: false,
			wantDate:          sql.NullString{},
		},
		{
			name:              "フラグ有効の新規指定日は指定日を保持",
			fill:              true,
			sourceReleasedAt:  sql.NullString{String: "2024-01-01", Valid: true},
			existsInMySQL:     false,
			wantExecutionDate: false,
			wantDate:          sql.NullString{String: "2024-01-01", Valid: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			ctx := context.Background()
			source, err := NewSongChartWorkspace(ctx, Config{Genres: songcharttest.Genres(), Difficulties: songcharttest.Difficulties(), DSN: "file:" + strings.ReplaceAll(t.Name(), "/", "_") + "_source?mode=memory&cache=shared&_pragma=foreign_keys(ON)"})
			require.NoError(t, err)
			defer source.Close()

			target, err := NewSongChartWorkspace(ctx, Config{Genres: songcharttest.Genres(), Difficulties: songcharttest.Difficulties(), DSN: "file:" + strings.ReplaceAll(t.Name(), "/", "_") + "_target?mode=memory&cache=shared&_pragma=foreign_keys(ON)"})
			require.NoError(t, err)
			defer target.Close()

			_, err = target.DB().ExecContext(ctx, `ALTER TABLE songs ADD COLUMN name_folder_id INTEGER NOT NULL DEFAULT 17`)
			require.NoError(t, err)
			_, err = target.DB().ExecContext(ctx, `CREATE TABLE name_folders (id INTEGER PRIMARY KEY, code TEXT NOT NULL UNIQUE)`)
			require.NoError(t, err)
			_, err = target.DB().ExecContext(ctx, `INSERT INTO name_folders (id, code) VALUES (1, 'ABCD'), (17, 'NUMBER')`)
			require.NoError(t, err)
			createSongCatalogRevisionTable(ctx, t, target.DB())

			if tt.existsInMySQL {
				_, err = target.DB().ExecContext(ctx, `
					INSERT INTO songs (display_id, title, artist, genre_id, official_idx, released_at, is_worldsend, is_deleted)
					VALUES ('disp-001', 'Alpha Song', 'Artist', 1, 'OFF-1', NULL, 0, 0)
				`)
				require.NoError(t, err)
			}

			_, err = source.DB().ExecContext(ctx, `
				INSERT INTO songs (display_id, title, artist, genre_id, official_idx, released_at, is_worldsend, is_deleted)
				VALUES (?, ?, ?, ?, ?, ?, 0, 0)
			`, "disp-001", "Alpha Song", "Artist", 1, "OFF-1", nullableString(tt.sourceReleasedAt))
			require.NoError(t, err)

			// When
			jst := time.FixedZone("JST", 9*60*60)
			before := time.Now().In(jst).Format("2006-01-02")
			require.NoError(t, source.SyncToMySQL(ctx, target.DB(), SyncOptions{FillMissingReleaseDate: tt.fill}))
			after := time.Now().In(jst).Format("2006-01-02")

			// Then
			var got sql.NullString
			require.NoError(t, target.DB().GetContext(ctx, &got, `SELECT released_at FROM songs WHERE official_idx = ?`, "OFF-1"))
			if tt.wantExecutionDate {
				// 実行日の検証は非空や形式だけでは不十分なため、呼出前後のいずれかとの固定比較で日付切替にも耐える
				require.True(t, got.Valid, "実行日が補完されていません")
				assert.Contains(t, []string{before, after}, got.String)
				return
			}
			assert.Equal(t, tt.wantDate, got)
		})
	}
}

// createSongCatalogRevisionTable は同期先に楽曲カタログの変更世代テーブルを用意します。
func createSongCatalogRevisionTable(ctx context.Context, t *testing.T, db *sqlx.DB) {
	t.Helper()
	_, err := db.ExecContext(ctx, `CREATE TABLE song_catalog_revision (id INTEGER PRIMARY KEY, revision INTEGER NOT NULL)`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO song_catalog_revision (id, revision) VALUES (1, 0)`)
	require.NoError(t, err)
}

func TestSyncToMySQL_同じトランザクションで楽曲カタログの世代を進める(t *testing.T) {
	// Given
	ctx := context.Background()
	source, err := NewSongChartWorkspace(ctx, Config{Genres: songcharttest.Genres(), Difficulties: songcharttest.Difficulties(), DSN: "file:" + t.Name() + "_source?mode=memory&cache=shared&_pragma=foreign_keys(ON)"})
	require.NoError(t, err)
	defer source.Close()
	target, err := NewSongChartWorkspace(ctx, Config{Genres: songcharttest.Genres(), Difficulties: songcharttest.Difficulties(), DSN: "file:" + t.Name() + "_target?mode=memory&cache=shared&_pragma=foreign_keys(ON)"})
	require.NoError(t, err)
	defer target.Close()
	_, err = target.DB().ExecContext(ctx, `ALTER TABLE songs ADD COLUMN name_folder_id INTEGER NOT NULL DEFAULT 17`)
	require.NoError(t, err)
	_, err = target.DB().ExecContext(ctx, `CREATE TABLE name_folders (id INTEGER PRIMARY KEY, code TEXT NOT NULL UNIQUE)`)
	require.NoError(t, err)
	_, err = target.DB().ExecContext(ctx, `INSERT INTO name_folders (id, code) VALUES (1, 'ABCD'), (17, 'NUMBER')`)
	require.NoError(t, err)
	createSongCatalogRevisionTable(ctx, t, target.DB())
	_, err = source.DB().ExecContext(ctx, `
		INSERT INTO songs (display_id, title, artist, genre_id, official_idx, released_at, is_worldsend, is_deleted)
		VALUES ('disp-001', 'Alpha Song', 'Artist', 1, 'OFF-1', '2024-01-01', 0, 0)
	`)
	require.NoError(t, err)
	tx, err := target.DB().BeginTxx(ctx, nil)
	require.NoError(t, err)

	// When
	err = source.SyncToMySQL(ctx, tx, SyncOptions{})

	// Then
	require.NoError(t, err)
	var revision int
	require.NoError(t, tx.GetContext(ctx, &revision, `SELECT revision FROM song_catalog_revision WHERE id = 1`))
	assert.Equal(t, 1, revision)
	require.NoError(t, tx.Rollback())
	require.NoError(t, target.DB().GetContext(ctx, &revision, `SELECT revision FROM song_catalog_revision WHERE id = 1`))
	assert.Equal(t, 0, revision, "ロールバックした同期では世代を進めない")
}
