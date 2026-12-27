package repository

import (
	"context"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/infra/masterdata"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// preloadRecordMasters は本番の起動時と同じ経路で、テストDBのマスタを読み込みます。
func preloadRecordMasters(t testing.TB, db *sqlx.DB) *masterdata.Cache {
	t.Helper()
	cache, err := masterdata.Preload(context.Background(), db)
	require.NoError(t, err)
	return cache
}

// joinedRecordNames は、マスタ表のJOINで得られる名称と並びの期待値です。
type joinedRecordNames struct {
	ChartID    int    `db:"chart_id"`
	ClearLamp  string `db:"clear_lamp"`
	ComboLamp  string `db:"combo_lamp"`
	FullChain  string `db:"full_chain"`
	Slot       string `db:"slot"`
	Difficulty string `db:"difficulty"`
	Genre      string `db:"genre"`
}

const joinedRecordNamesQuery = `
	SELECT pr.chart_id, cl.name AS clear_lamp, co.name AS combo_lamp, fc.name AS full_chain,
		sl.name AS slot, d.name AS difficulty, g.name AS genre
	FROM player_records pr
	INNER JOIN charts c ON c.id = pr.chart_id
	INNER JOIN songs s ON s.id = c.song_id
	INNER JOIN clear_lamp_types cl ON cl.id = pr.clear_lamp_id
	INNER JOIN combo_lamp_types co ON co.id = pr.combo_lamp_id
	INNER JOIN full_chain_types fc ON fc.id = pr.full_chain_id
	INNER JOIN slots sl ON sl.id = pr.slot_id
	INNER JOIN difficulties d ON d.id = c.difficulty_id
	INNER JOIN genres g ON g.id = s.genre_id
	WHERE pr.player_id = 10 AND s.is_deleted = 0 `

// setupRecordMastersDB は全ランプ・全枠・全難易度・全ジャンルを含むレコードを登録します。
// 難易度の表示順はIDの降順へ変え、IDの順で代用した並べ替えを検出できるようにします。
func setupRecordMastersDB(t *testing.T) *sqlx.DB {
	t.Helper()
	db := setupTestDB(t)
	seedPlayers(t, db, 10)
	_, err := db.Exec(`
		UPDATE difficulties SET sort_order = 10 - id;
		INSERT INTO songs (id, display_id, title, artist, genre_id, official_idx, is_deleted)
			SELECT id, CONCAT('SONG', id), CONCAT('曲', id), '作者', id, id, 0 FROM genres;
		INSERT INTO songs (id, display_id, title, artist, genre_id, official_idx, is_deleted)
			VALUES (100, 'DELETED', '削除曲', '作者', 1, '100', 1);
		INSERT INTO charts (id, song_id, difficulty_id, const)
			SELECT s.id * 10 + d.id, s.id, d.id, 10.0 FROM songs s CROSS JOIN difficulties d;
		INSERT INTO player_records (player_id, chart_id, score, clear_lamp_id, combo_lamp_id, full_chain_id, slot_id, slot_order, updated_at)
			SELECT 10, id, 1000000, 1 + id % 6, 1 + id % 3, 1 + id % 4, 1 + id % 5,
				IF(id % 5 = 0 OR id % 7 = 0, NULL, 1 + id * 7 % 11), '2026-11-01 00:00:00' + INTERVAL id * 37 % 101 MINUTE
			FROM charts;
	`)
	require.NoError(t, err)
	return db
}

func playerRecordNames(records []*entity.PlayerRecord, genreNamesByID map[int]string) []joinedRecordNames {
	names := make([]joinedRecordNames, 0, len(records))
	for _, record := range records {
		names = append(names, joinedRecordNames{
			ChartID: record.ChartID, ClearLamp: record.ClearLamp.Name, ComboLamp: record.ComboLamp.Name,
			FullChain: record.FullChain.Name, Slot: record.Slot.Name, Difficulty: record.ChartDifficulty.Name,
			Genre: genreNamesByID[*record.Song.GenreID],
		})
	}
	return names
}

func TestPlayerRecordRepository_名称と並び順がマスタ表のJOINと一致する(t *testing.T) {
	// Given
	db := setupRecordMastersDB(t)
	masters := preloadRecordMasters(t, db)
	repo := NewPlayerRecordRepository(db, masters)
	const slotOrder = ` ORDER BY sl.id, pr.slot_order IS NULL, pr.slot_order, pr.updated_at DESC`

	tests := []struct {
		name      string
		condition string
		find      func(ctx context.Context) ([]*entity.PlayerRecord, error)
	}{
		{
			name:      "全レコード",
			condition: slotOrder,
			find: func(ctx context.Context) ([]*entity.PlayerRecord, error) {
				return repo.FindByPlayerID(ctx, db, 10)
			},
		},
		{
			name:      "指定楽曲",
			condition: `AND s.display_id = 'SONG3' ORDER BY d.sort_order, pr.updated_at DESC`,
			find: func(ctx context.Context) ([]*entity.PlayerRecord, error) {
				return repo.FindByPlayerIDAndSongDisplayID(ctx, db, 10, "SONG3")
			},
		},
		{
			name:      "レーティング対象",
			condition: `AND sl.name IN ('best', 'best_candidate', 'new', 'new_candidate')` + slotOrder,
			find: func(ctx context.Context) ([]*entity.PlayerRecord, error) {
				return repo.FindByPlayerIDForRating(ctx, db, 10)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var want []joinedRecordNames
			require.NoError(t, db.Select(&want, joinedRecordNamesQuery+tt.condition))
			require.NotEmpty(t, want)

			// When
			records, err := tt.find(context.Background())

			// Then
			require.NoError(t, err)
			assert.Equal(t, want, playerRecordNames(records, masters.GenreNamesByID))
		})
	}
}

func TestChunirecQueryService_ListRecordsByPlayerID_名称と並び順がマスタ表のJOINと一致する(t *testing.T) {
	// Given
	db := setupRecordMastersDB(t)
	var joined []joinedRecordNames
	require.NoError(t, db.Select(&joined, joinedRecordNamesQuery+`ORDER BY s.id, d.sort_order`))
	require.NotEmpty(t, joined)

	type chunirecNames struct {
		ID, Difficulty, Genre           string
		ClearLamp, ComboLamp, FullChain *string
	}
	// NONEは互換レスポンスでは未取得として扱う。
	optional := func(name string) *string {
		if name == "NONE" {
			return nil
		}
		return &name
	}
	displayIDs := make(map[int]string)
	var charts []struct {
		ID        int    `db:"id"`
		DisplayID string `db:"display_id"`
	}
	require.NoError(t, db.Select(&charts, `SELECT c.id, s.display_id FROM charts c INNER JOIN songs s ON s.id = c.song_id`))
	for _, chart := range charts {
		displayIDs[chart.ID] = chart.DisplayID
	}
	want := make([]chunirecNames, 0, len(joined))
	for _, row := range joined {
		want = append(want, chunirecNames{
			ID: displayIDs[row.ChartID], Difficulty: row.Difficulty, Genre: row.Genre,
			ClearLamp: optional(row.ClearLamp), ComboLamp: optional(row.ComboLamp), FullChain: optional(row.FullChain),
		})
	}

	// When
	records, err := NewChunirecQueryService(db, preloadRecordMasters(t, db)).ListRecordsByPlayerID(context.Background(), 10)

	// Then
	require.NoError(t, err)
	got := make([]chunirecNames, 0, len(records))
	for _, record := range records {
		got = append(got, chunirecNames{
			ID: record.ID, Difficulty: record.Difficulty, Genre: record.Genre,
			ClearLamp: record.ClearLamp, ComboLamp: record.ComboLamp, FullChain: record.FullChain,
		})
	}
	assert.Equal(t, want, got)
}

func TestRecordQueries_プリロード後に追加された難易度のレコードはエラーになる(t *testing.T) {
	// Given: 起動後にマスタへ難易度が追加され、APIのプリロード済みマスタが古い状態にする
	db := setupRecordMastersDB(t)
	masters := preloadRecordMasters(t, db)
	_, err := db.Exec(`
		INSERT INTO difficulties (id, name, sort_order) VALUES (6, 'ADDED', 20);
		INSERT INTO charts (id, song_id, difficulty_id, const) VALUES (900, 1, 6, 10.0);
		INSERT INTO player_records (player_id, chart_id, score, slot_id) VALUES (10, 900, 1000000, 1);
	`)
	require.NoError(t, err)

	// When
	_, recordErr := NewPlayerRecordRepository(db, masters).FindByPlayerID(context.Background(), db, 10)
	_, chunirecErr := NewChunirecQueryService(db, masters).ListRecordsByPlayerID(context.Background(), 10)

	// Then: 名称の欠けたレコードを正常な応答として返さない
	assert.ErrorContains(t, recordErr, "difficulties id=6")
	assert.ErrorContains(t, chunirecErr, "difficulties id=6")
	assert.ErrorIs(t, chunirecErr, domainrepo.ErrRepositoryOperationFailed)
}

func TestWorldsendRecordRepository_名称と並び順がマスタ表のJOINと一致する(t *testing.T) {
	// Given: 全ランプを含み、NULLを許す列に値のある行とない行を混在させる
	db := setupTestDB(t)
	seedPlayers(t, db, 10)
	_, err := db.Exec(`
		INSERT INTO songs (id, display_id, title, artist, genre_id, bpm, released_at, official_idx, jacket, is_worldsend)
			SELECT id * 10 + n, CONCAT('WE', id * 10 + n), '曲', '作者', id, IF(n = 0, NULL, 180),
				IF(n = 0, NULL, '2026-01-01'), id * 10 + n, IF(n = 0, NULL, 'we.png'), 1
			FROM genres CROSS JOIN (SELECT 0 AS n UNION ALL SELECT 1) AS variants;
		INSERT INTO worldsend_charts (id, song_id, level_star, attribute, notes)
			SELECT id + 100, id, IF(bpm IS NULL, NULL, 5), IF(bpm IS NULL, NULL, '狂'), IF(bpm IS NULL, NULL, 1200) FROM songs;
		INSERT INTO player_worldsend_records (player_id, worldsend_chart_id, score, clear_lamp_id, combo_lamp_id, full_chain_id, updated_at)
			SELECT 10, id, 900000 + id, 1 + id % 6, 1 + id % 3, 1 + id % 4, '2026-11-01 00:00:00' + INTERVAL id * 37 % 101 MINUTE
			FROM worldsend_charts;
	`)
	require.NoError(t, err)
	repo := NewWorldsendRecordRepository(db, preloadRecordMasters(t, db))

	type names struct {
		ChartID   int     `db:"worldsend_chart_id"`
		ClearLamp string  `db:"clear_lamp"`
		ComboLamp string  `db:"combo_lamp"`
		FullChain string  `db:"full_chain"`
		BPM       *int    `db:"bpm"`
		Jacket    *string `db:"jacket"`
		LevelStar *int    `db:"level_star"`
		Attribute *string `db:"attribute"`
	}
	const joinedQuery = `
		SELECT pwr.worldsend_chart_id, cl.name AS clear_lamp, co.name AS combo_lamp, fc.name AS full_chain,
			s.bpm, s.jacket, wc.level_star, wc.attribute
		FROM player_worldsend_records pwr
		INNER JOIN worldsend_charts wc ON wc.id = pwr.worldsend_chart_id
		INNER JOIN songs s ON s.id = wc.song_id
		INNER JOIN clear_lamp_types cl ON cl.id = pwr.clear_lamp_id
		INNER JOIN combo_lamp_types co ON co.id = pwr.combo_lamp_id
		INNER JOIN full_chain_types fc ON fc.id = pwr.full_chain_id
		WHERE pwr.player_id = 10 `

	tests := []struct {
		name      string
		condition string
		find      func(ctx context.Context) ([]*entity.PlayerWorldsendRecord, error)
	}{
		{
			name:      "全レコード",
			condition: `ORDER BY pwr.updated_at DESC`,
			find: func(ctx context.Context) ([]*entity.PlayerWorldsendRecord, error) {
				return repo.FindByPlayerID(ctx, db, 10)
			},
		},
		{
			name:      "指定楽曲",
			condition: `AND s.display_id = 'WE30'`,
			find: func(ctx context.Context) ([]*entity.PlayerWorldsendRecord, error) {
				return repo.FindByPlayerIDAndSongDisplayID(ctx, db, 10, "WE30")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var want []names
			require.NoError(t, db.Select(&want, joinedQuery+tt.condition))
			require.NotEmpty(t, want)

			// When
			records, err := tt.find(context.Background())

			// Then
			require.NoError(t, err)
			got := make([]names, 0, len(records))
			for _, record := range records {
				row := names{
					ChartID: record.WorldsendChartID, ClearLamp: record.ClearLamp.Name, ComboLamp: record.ComboLamp.Name,
					FullChain: record.FullChain.Name, BPM: record.Song.BPM, Jacket: record.Song.Jacket,
					Attribute: record.WorldsendChart.Attribute,
				}
				if record.WorldsendChart.LevelStar != nil {
					row.LevelStar = new(record.WorldsendChart.LevelStar.Int())
				}
				got = append(got, row)
			}
			assert.Equal(t, want, got)
		})
	}
}
