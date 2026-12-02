package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/masterfingerprint"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/playername/playernametest"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func seedBatchPlayerWithRecord(t *testing.T, db *sqlx.DB) time.Time {
	t.Helper()
	seedUsers(t, db, 20)
	now := seedPlayerWithHonors(t, db, 1, false)
	seedCharts(t, db, 10)
	_, err := db.Exec(`INSERT INTO player_records (player_id, chart_id, score, combo_lamp_id, slot_id, slot_order, updated_at)
		VALUES (1, 10, 1000000, 1, 2, 1, '2026-09-01 10:00:00')`)
	require.NoError(t, err)
	return now
}

func TestPlayerDataBatchRepository_ProcessPlayer_最新集約を保存する(t *testing.T) {
	db := setupTestDB(t)
	now := seedBatchPlayerWithRecord(t, db)
	ctx := context.Background()
	repo := NewPlayerDataBatchRepository(db)
	keys, err := repo.ListPlayerKeys(ctx, 0, 1, 10, masterfingerprint.Compute([]byte("master")))
	require.NoError(t, err)
	require.Len(t, keys, 1)

	// 取得日時を変えない更新も、バッチのロック後に読み直す必要があります。
	seedSongs(t, db, 100)
	playerRepo := NewPlayerRepository()
	tx, err := db.Beginx()
	require.NoError(t, err)
	player, err := playerRepo.FindByUserIDForUpdate(ctx, tx, 20)
	require.NoError(t, err)
	require.NotNil(t, player)
	player.Name = playernametest.New(t, "最新の名前")
	require.NoError(t, playerRepo.Save(ctx, tx, player))
	_, err = tx.Exec(`INSERT INTO player_locked_songs (player_id, song_id, is_ultima) VALUES (1, 100, true)`)
	require.NoError(t, err)
	require.NoError(t, tx.Commit())

	build := func(data domainrepo.PlayerBatchData) (domainrepo.PlayerBatchUpdate, error) {
		assert.Equal(t, &now, data.DataCollectedAt)
		assert.Len(t, data.Records, 1)
		assert.Equal(t, []domainrepo.PlayerBatchLockedSong{{SongID: 100, IsUltima: true}}, data.LockedSongs)
		return domainrepo.PlayerBatchUpdate{PlayerRating: 16.5, BestAverage: 16.7, NewAverage: 16.2, Overpower: 12345, MasterFingerprint: masterfingerprint.Compute([]byte("master"))}, nil
	}
	for range 2 {
		status, err := repo.ProcessPlayer(ctx, keys[0], build)
		require.NoError(t, err)
		assert.Equal(t, domainrepo.PlayerBatchUpdated, status)
	}
	saved, err := playerRepo.FindByID(ctx, db, 1)
	require.NoError(t, err)
	assert.Equal(t, "最新の名前", saved.Name.String())
	assert.Equal(t, player.OfficialRating, saved.OfficialRating)
	assert.Equal(t, player.OfficialOverpower, saved.OfficialOverpower)
	assert.Equal(t, player.OfficialOverpowerPercent, saved.OfficialOverpowerPercent)
	assert.Equal(t, player.DataCollectedAt, saved.DataCollectedAt)
	assert.Equal(t, player.UpdatedAt, saved.UpdatedAt)
	assert.Equal(t, player.CreatedAt, saved.CreatedAt)
	require.NotNil(t, saved.CalculatedRating)
	assert.Equal(t, 16.5, *saved.CalculatedRating)
	require.NotNil(t, saved.BestAverageRating)
	assert.Equal(t, 16.7, *saved.BestAverageRating)
	require.NotNil(t, saved.NewAverageRating)
	assert.Equal(t, 16.2, *saved.NewAverageRating)
	require.NotNil(t, saved.OverpowerValue)
	assert.Equal(t, 12345.0, *saved.OverpowerValue)
	var count int
	require.NoError(t, db.Get(&count, `SELECT COUNT(*) FROM player_metric_histories`))
	assert.Zero(t, count)
}

func TestPlayerDataBatchRepository_ProcessPlayer_競合と削除を計算前に検出する(t *testing.T) {
	for _, deleted := range []bool{false, true} {
		name := "取得日時の競合"
		if deleted {
			name = "削除済み"
		}
		t.Run(name, func(t *testing.T) {
			db := setupTestDB(t)
			now := seedBatchPlayerWithRecord(t, db)
			if deleted {
				_, err := db.Exec(`DELETE FROM players WHERE id = 1`)
				require.NoError(t, err)
			}
			older := now.Add(-time.Hour)
			called := false
			status, err := NewPlayerDataBatchRepository(db).ProcessPlayer(context.Background(), domainrepo.PlayerBatchKey{ID: 1, DataCollectedAt: &older}, func(domainrepo.PlayerBatchData) (domainrepo.PlayerBatchUpdate, error) {
				called = true
				return domainrepo.PlayerBatchUpdate{}, nil
			})
			require.NoError(t, err)
			assert.False(t, called)
			expected := domainrepo.PlayerBatchConflict
			if deleted {
				expected = domainrepo.PlayerBatchDeleted
			}
			assert.Equal(t, expected, status)
			if deleted {
				return // プレイヤー削除時は外部キー制約で成績も削除されます。
			}
			var slot int
			require.NoError(t, db.Get(&slot, `SELECT slot_id FROM player_records WHERE player_id = 1`))
			assert.Equal(t, 2, slot)
		})
	}
}

func TestPlayerDataBatchRepository_ProcessPlayer_保存失敗時はスロットも戻す(t *testing.T) {
	db := setupTestDB(t)
	now := seedBatchPlayerWithRecord(t, db)
	_, err := db.Exec(`CREATE TRIGGER fail_player_save BEFORE UPDATE ON players FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'save failed'`)
	require.NoError(t, err)
	_, err = NewPlayerDataBatchRepository(db).ProcessPlayer(context.Background(), domainrepo.PlayerBatchKey{ID: 1, DataCollectedAt: &now}, func(domainrepo.PlayerBatchData) (domainrepo.PlayerBatchUpdate, error) {
		return domainrepo.PlayerBatchUpdate{ClearChartIDs: []int{10}, PlayerRating: 16.5, MasterFingerprint: masterfingerprint.Compute([]byte("master"))}, nil
	})
	require.ErrorContains(t, err, "save failed")
	var slot int
	require.NoError(t, db.Get(&slot, `SELECT slot_id FROM player_records WHERE player_id = 1`))
	assert.Equal(t, 2, slot)
}

func TestPlayerDataBatchRepository_ProcessPlayer_計算エラーを返す(t *testing.T) {
	db := setupTestDB(t)
	now := seedBatchPlayerWithRecord(t, db)
	expected := errors.New("計算失敗")
	_, err := NewPlayerDataBatchRepository(db).ProcessPlayer(context.Background(), domainrepo.PlayerBatchKey{ID: 1, DataCollectedAt: &now}, func(domainrepo.PlayerBatchData) (domainrepo.PlayerBatchUpdate, error) {
		return domainrepo.PlayerBatchUpdate{}, expected
	})
	assert.ErrorIs(t, err, expected)
	var count int
	require.NoError(t, db.Get(&count, `SELECT COUNT(*) FROM players`))
	assert.Equal(t, 1, count)
}

func TestPlayerDataBatchRepository_LoadSnapshot_運用日時点のマスタを取得する(t *testing.T) {
	// Given
	db := setupTestDB(t)
	_, err := db.Exec(`
		INSERT INTO songs (id, title, artist, display_id, genre_id, released_at, official_idx)
		VALUES (1, '楽曲', '作者', '0000000000000001', 1, '2025-07-16', '100');
		INSERT INTO charts (id, song_id, difficulty_id, const, is_const_unknown) VALUES (10, 1, 4, 14.5, 0);
	`)
	require.NoError(t, err)
	seedPlayerForBatchList(t, db, 3, nil)
	operationalDate := time.Date(2025, 11, 30, 0, 0, 0, 0, time.UTC)

	// When
	snapshot, err := NewPlayerDataBatchRepository(db).LoadSnapshot(context.Background(), operationalDate)

	// Then: 運用日時点で最新のバージョンと、楽曲・譜面・枠・プレイヤーID上限を返す
	require.NoError(t, err)
	songReleasedAt := time.Date(2025, 7, 16, 0, 0, 0, 0, time.UTC)
	assert.Equal(t, domainrepo.PlayerDataMasterSnapshot{
		Version:    domainrepo.BatchVersion{ID: 20, Name: "CHUNITHM X-VERSE", ReleasedAt: songReleasedAt},
		Songs:      []domainrepo.BatchSong{{ID: 1, ReleasedAt: &songReleasedAt, OfficialIndex: "100"}},
		Charts:     []domainrepo.BatchChart{{ID: 10, SongID: 1, DifficultyID: 4, DifficultyName: "MASTER", ChartConst: 14.5}},
		SlotIDs:    map[string]int{"none": 1, "best": 2, "best_candidate": 3, "new": 4, "new_candidate": 5},
		UpperBound: 3,
	}, snapshot)
}

func TestPlayerDataBatchRepository_ListPlayerKeys_再計算済みのプレイヤーを除外する(t *testing.T) {
	// Given
	db := setupTestDB(t)
	current := masterfingerprint.Compute([]byte("current"))
	for id, fingerprint := range map[int]any{1: nil, 2: current.String(), 3: masterfingerprint.Compute([]byte("old")).String()} {
		seedPlayerForBatchList(t, db, id, fingerprint)
	}

	// When
	keys, err := NewPlayerDataBatchRepository(db).ListPlayerKeys(context.Background(), 0, 3, 10, current)

	// Then
	require.NoError(t, err)
	ids := make([]int, 0, len(keys))
	for _, key := range keys {
		ids = append(ids, key.ID)
	}
	assert.Equal(t, []int{1, 3}, ids)
}

func TestPlayerDataBatchRepository_ProcessPlayer_フィンガープリントを記録する(t *testing.T) {
	// Given
	db := setupTestDB(t)
	now := seedBatchPlayerWithRecord(t, db)
	fingerprint := masterfingerprint.Compute([]byte("master"))

	// When
	status, err := NewPlayerDataBatchRepository(db).ProcessPlayer(context.Background(), domainrepo.PlayerBatchKey{ID: 1, DataCollectedAt: &now}, func(domainrepo.PlayerBatchData) (domainrepo.PlayerBatchUpdate, error) {
		return domainrepo.PlayerBatchUpdate{PlayerRating: 16.5, Overpower: 12345, MasterFingerprint: fingerprint}, nil
	})

	// Then
	require.NoError(t, err)
	assert.Equal(t, domainrepo.PlayerBatchUpdated, status)
	saved, err := NewPlayerRepository().FindByID(context.Background(), db, 1)
	require.NoError(t, err)
	require.NotNil(t, saved.RecalculatedMasterFingerprint)
	assert.Equal(t, fingerprint, *saved.RecalculatedMasterFingerprint)
	require.NotNil(t, saved.CalculatedRating)
	assert.Equal(t, 16.5, *saved.CalculatedRating)
}

func TestPlayerDataBatchRepository_ProcessPlayer_枠の差分だけを更新する(t *testing.T) {
	type recordRow struct {
		ChartID   int       `db:"chart_id"`
		SlotID    int       `db:"slot_id"`
		SlotOrder *int      `db:"slot_order"`
		UpdatedAt time.Time `db:"updated_at"`
	}
	updatedAt := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	order := func(v int) *int { return &v }
	tests := []struct {
		name     string
		update   domainrepo.PlayerBatchUpdate
		expected []recordRow
	}{
		{
			name:   "差分がなければ成績行を変更しない",
			update: domainrepo.PlayerBatchUpdate{ClearChartIDs: []int{}, Assignments: []domainrepo.PlayerBatchSlotAssignment{}},
			expected: []recordRow{
				{ChartID: 10, SlotID: 2, SlotOrder: order(1), UpdatedAt: updatedAt},
				{ChartID: 11, SlotID: 2, SlotOrder: order(2), UpdatedAt: updatedAt},
				{ChartID: 12, SlotID: 1, SlotOrder: nil, UpdatedAt: updatedAt},
			},
		},
		{
			name: "外す譜面と付け替える譜面だけを更新する",
			update: domainrepo.PlayerBatchUpdate{
				ClearChartIDs: []int{11},
				Assignments:   []domainrepo.PlayerBatchSlotAssignment{{ChartID: 12, SlotID: 2, Position: 2}},
			},
			expected: []recordRow{
				{ChartID: 10, SlotID: 2, SlotOrder: order(1), UpdatedAt: updatedAt},
				{ChartID: 11, SlotID: 1, SlotOrder: nil, UpdatedAt: updatedAt},
				{ChartID: 12, SlotID: 2, SlotOrder: order(2), UpdatedAt: updatedAt},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			db := setupTestDB(t)
			now := seedBatchPlayerWithRecord(t, db)
			seedCharts(t, db, 11, 12)
			_, err := db.Exec(`INSERT INTO player_records (player_id, chart_id, score, combo_lamp_id, slot_id, slot_order, updated_at)
				VALUES (1, 11, 999000, 1, 2, 2, '2026-09-01 10:00:00'), (1, 12, 990000, 1, 1, NULL, '2026-09-01 10:00:00')`)
			require.NoError(t, err)

			// When
			_, err = NewPlayerDataBatchRepository(db).ProcessPlayer(context.Background(), domainrepo.PlayerBatchKey{ID: 1, DataCollectedAt: &now}, func(domainrepo.PlayerBatchData) (domainrepo.PlayerBatchUpdate, error) {
				update := tt.update
				update.MasterFingerprint = masterfingerprint.Compute([]byte("master"))
				return update, nil
			})

			// Then
			require.NoError(t, err)
			var rows []recordRow
			require.NoError(t, db.Select(&rows, `SELECT chart_id, slot_id, slot_order, updated_at FROM player_records WHERE player_id = 1 ORDER BY chart_id`))
			assert.Equal(t, tt.expected, rows)
		})
	}
}

func TestPlayerBatchRecordQuery_ロック対象を成績行に限定する(t *testing.T) {
	assert.Contains(t, playerBatchRecordQuery, "FOR UPDATE OF pr")
}

func seedPlayerForBatchList(t *testing.T, db *sqlx.DB, playerID int, fingerprint any) {
	t.Helper()
	seedUsers(t, db, 100+playerID)
	now := time.Date(2026, 3, 29, 10, 0, 0, 0, time.UTC)
	_, err := db.Exec(`
		INSERT INTO players (id, user_id, player_name, player_level, official_player_rating, possession_id, official_overpower, data_collected_at, created_at, updated_at, recalculated_master_fingerprint)
		VALUES (?, ?, 'プレイヤー', 30, 16.25, 1, 1234.5, ?, ?, ?, ?)`,
		playerID, 100+playerID, now, now, now, fingerprint)
	require.NoError(t, err)
}
