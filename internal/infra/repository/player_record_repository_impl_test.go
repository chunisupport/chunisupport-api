package repository

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetLastScoreUpdate_通常譜面とWORLDSEND譜面の最新時刻を比較して返す(t *testing.T) {
	db := setupTestDB(t)
	seedPlayers(t, db, 1, 2)
	seedCharts(t, db, 101, 102, 201)
	seedWorldsendCharts(t, db, 301, 302)

	recordUpdatedAt := time.Date(2026, 4, 17, 9, 0, 0, 0, time.UTC)
	worldsendUpdatedAt := recordUpdatedAt.Add(time.Hour)

	_, err := db.Exec(`
		INSERT INTO player_records (
			player_id, chart_id, score, clear_lamp_id, combo_lamp_id, full_chain_id, slot_id, slot_order, updated_at
		) VALUES
			(1, 101, 1000000, 1, 1, 1, 1, NULL, ?),
			(1, 102, 1005000, 1, 1, 1, 1, NULL, ?),
			(2, 201, 990000, 1, 1, 1, 1, NULL, ?)
	`, recordUpdatedAt.Add(-time.Hour), recordUpdatedAt, worldsendUpdatedAt.Add(2*time.Hour))
	require.NoError(t, err)

	_, err = db.Exec(`
		INSERT INTO player_worldsend_records (
			player_id, worldsend_chart_id, score, clear_lamp_id, combo_lamp_id, full_chain_id, updated_at
		) VALUES
			(1, 301, 1007500, 1, 1, 1, ?),
			(2, 302, 980000, 1, 1, 1, ?)
	`, worldsendUpdatedAt, recordUpdatedAt.Add(3*time.Hour))
	require.NoError(t, err)

	repo := &playerRecordRepository{db: db}

	result, err := repo.GetLastScoreUpdate(context.Background(), db, 1)

	require.NoError(t, err)
	require.NotNil(t, result)
	assert.True(t, worldsendUpdatedAt.Equal(*result))
}

func TestGetLastScoreUpdate_通常譜面だけ存在する場合はその最新時刻を返す(t *testing.T) {
	db := setupTestDB(t)
	seedPlayers(t, db, 1)
	seedCharts(t, db, 101, 102)

	recordUpdatedAt := time.Date(2026, 4, 17, 10, 0, 0, 0, time.UTC)

	_, err := db.Exec(`
		INSERT INTO player_records (
			player_id, chart_id, score, clear_lamp_id, combo_lamp_id, full_chain_id, slot_id, slot_order, updated_at
		) VALUES
			(1, 101, 1000000, 1, 1, 1, 1, NULL, ?),
			(1, 102, 1005000, 1, 1, 1, 1, NULL, ?)
	`, recordUpdatedAt.Add(-time.Hour), recordUpdatedAt)
	require.NoError(t, err)

	repo := &playerRecordRepository{db: db}

	result, err := repo.GetLastScoreUpdate(context.Background(), db, 1)

	require.NoError(t, err)
	require.NotNil(t, result)
	assert.True(t, recordUpdatedAt.Equal(*result))
}

func TestGetLastScoreUpdate_レコードが存在しない場合はnilを返す(t *testing.T) {
	db := setupTestDB(t)

	repo := &playerRecordRepository{db: db}

	result, err := repo.GetLastScoreUpdate(context.Background(), db, 1)

	require.NoError(t, err)
	assert.Nil(t, result)
}

func TestPlayerRecordRepository_FindByPlayerIDAndSongDisplayID_指定楽曲だけを返す(t *testing.T) {
	// Given
	db := setupTestDB(t)
	seedPlayers(t, db, 10)
	_, err := db.Exec(`
		INSERT INTO songs (id, display_id, title, artist, genre_id, official_idx) VALUES
			(1, 'SONG001', '曲1', 'artist', 1, 'IDX001'),
			(2, 'SONG002', '曲2', 'artist', 1, 'IDX002');
		INSERT INTO charts (id, song_id, difficulty_id, const) VALUES
			(101, 1, 4, 14.0),
			(102, 2, 4, 14.5);
		INSERT INTO player_records
			(player_id, chart_id, score, clear_lamp_id, combo_lamp_id, full_chain_id, slot_id, updated_at)
		VALUES
			(10, 101, 1000000, 1, 1, 1, 1, CURRENT_TIMESTAMP),
			(10, 102, 1005000, 1, 1, 1, 1, CURRENT_TIMESTAMP);
	`)
	require.NoError(t, err)

	// When
	records, err := NewPlayerRecordRepository(db, preloadRecordMasters(t, db)).FindByPlayerIDAndSongDisplayID(context.Background(), db, 10, "SONG001")

	// Then
	require.NoError(t, err)
	require.Len(t, records, 1)
	assert.Equal(t, "SONG001", records[0].Song.DisplayID)
}

func TestPlayerRecordRepository_FindOPTargetCandidatesByPlayerID_判定に必要な列だけを返す(t *testing.T) {
	// Given
	db := setupTestDB(t)
	seedPlayers(t, db, 10, 20)
	_, err := db.Exec(`
		INSERT INTO songs (id, display_id, title, artist, genre_id, official_idx, is_deleted) VALUES
			(1, 'SONG001', '曲1', 'artist', 1, 'IDX001', 0),
			(2, 'SONG002', '曲2', 'artist', 1, 'IDX002', 1);
		INSERT INTO charts (id, song_id, difficulty_id, const) VALUES
			(101, 1, 4, 14.0),
			(102, 2, 3, 13.5);
		INSERT INTO player_records
			(player_id, chart_id, score, clear_lamp_id, combo_lamp_id, full_chain_id, slot_id, updated_at)
		VALUES
			(10, 101, 1000000, 1, 2, 1, 1, CURRENT_TIMESTAMP),
			(10, 102, 1005000, 1, 3, 1, 1, CURRENT_TIMESTAMP),
			(20, 101, 1009000, 1, 3, 1, 1, CURRENT_TIMESTAMP);
	`)
	require.NoError(t, err)

	// When
	candidates, err := (&playerRecordRepository{db: db}).FindOPTargetCandidatesByPlayerID(context.Background(), db, 10)

	// Then
	require.NoError(t, err)
	require.Len(t, candidates, 1)
	assert.Equal(t, 101, candidates[0].ChartID)
	assert.Equal(t, 1, candidates[0].SongID)
	assert.Equal(t, 4, candidates[0].DifficultyID)
	assert.Equal(t, 2, candidates[0].ComboLampID)
	assert.Equal(t, uint32(1000000), uint32(candidates[0].Score))
	assert.Equal(t, 14.0, candidates[0].ChartConstant.Float64())
}
