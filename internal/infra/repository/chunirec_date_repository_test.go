package repository

import (
	"context"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChunirecDateRepositoryMySQL_LoadApply_通常譜面とWORLDSEENDの現行履歴を補正し履歴を追加してマーカーを保存する(t *testing.T) {
	ctx := context.Background()
	db := mysqltest.NewDatabase(t, "")
	const playerID = 77
	seedPlayers(t, db, playerID)
	seedCharts(t, db, 101, 102, 103)
	seedWorldsendCharts(t, db, 201, 202, 203)

	initial := time.Date(2026, 6, 22, 7, 5, 13, 0, time.UTC)
	updates := map[int]time.Time{
		101: initial.Add(-24 * time.Hour),
		102: initial.Add(-48 * time.Hour),
		201: initial.Add(-72 * time.Hour),
		202: initial.Add(-96 * time.Hour),
	}
	for _, row := range []struct {
		chartID int
		history bool
	}{
		{101, false}, {102, true}, {201, false}, {202, true},
	} {
		table := "player_records"
		chartColumn := "chart_id"
		if row.history {
			table = "player_record_histories"
		}
		if row.chartID >= 201 {
			table = "player_worldsend_records"
			chartColumn = "worldsend_chart_id"
			if row.history {
				table = "player_worldsend_record_histories"
			}
		}
		if row.history {
			_, err := db.ExecContext(ctx, "INSERT INTO "+table+" (player_id, "+chartColumn+", score, clear_lamp_id, combo_lamp_id, full_chain_id, updated_at) VALUES (?, ?, 1005000, 2, 3, 2, ?)", playerID, row.chartID, initial)
			require.NoError(t, err)
			continue
		}
		if row.chartID >= 201 {
			_, err := db.ExecContext(ctx, "INSERT INTO "+table+" (player_id, "+chartColumn+", score, clear_lamp_id, combo_lamp_id, full_chain_id, updated_at) VALUES (?, ?, 1005000, 2, 3, 2, ?)", playerID, row.chartID, initial)
			require.NoError(t, err)
			continue
		}
		_, err := db.ExecContext(ctx, "INSERT INTO "+table+" (player_id, "+chartColumn+", score, clear_lamp_id, combo_lamp_id, full_chain_id, slot_id, updated_at) VALUES (?, ?, 1005000, 2, 3, 2, 2, ?)", playerID, row.chartID, initial)
		require.NoError(t, err)
	}

	repo := NewChunirecDateRepository()
	snapshot, err := repo.Load(ctx, db, playerID)
	require.NoError(t, err)
	assert.Nil(t, snapshot.InitialSyncAt)
	assert.Len(t, snapshot.Records, 4)

	changes := make([]entity.ChunirecDateChange, 0, 4)
	for _, row := range []struct {
		chartID   int
		worldsend bool
		history   bool
	}{
		{101, false, false}, {102, false, true}, {201, true, false}, {202, true, true},
	} {
		changes = append(changes, entity.ChunirecDateChange{
			ChartID: row.chartID, Worldsend: row.worldsend, History: row.history,
			Before: initial, After: updates[row.chartID],
		})
	}
	histories := []entity.ChunirecDateHistory{
		{ChartID: 103, Score: 1000000, ClearLamp: "CLEAR", ComboLamp: "FULL COMBO", FullChain: "FULL CHAIN GOLD", UpdatedAt: initial.Add(-120 * time.Hour)},
		{ChartID: 203, Worldsend: true, Score: 990000, ClearLamp: "FAILED", ComboLamp: "NONE", FullChain: "NONE", UpdatedAt: initial.Add(-144 * time.Hour)},
	}
	require.NoError(t, repo.Apply(ctx, db, playerID, entity.ChunirecDatePlan{InitialSyncAt: &initial, Changes: changes, Histories: histories}))

	snapshot, err = repo.Load(ctx, db, playerID)
	require.NoError(t, err)
	require.NotNil(t, snapshot.InitialSyncAt)
	assert.Equal(t, initial, *snapshot.InitialSyncAt)
	expectedKinds := map[int]struct {
		worldsend bool
		history   bool
	}{
		101: {worldsend: false, history: false},
		102: {worldsend: false, history: true},
		201: {worldsend: true, history: false},
		202: {worldsend: true, history: true},
	}
	inserted := make([]entity.ChunirecDateStored, 0, len(histories))
	for _, row := range snapshot.Records {
		if row.ChartID == 103 || row.ChartID == 203 {
			inserted = append(inserted, row)
			continue
		}
		assert.Equal(t, updates[row.ChartID], row.UpdatedAt)
		assert.Equal(t, expectedKinds[row.ChartID].worldsend, row.Worldsend)
		assert.Equal(t, expectedKinds[row.ChartID].history, row.History)
	}

	assert.ElementsMatch(t, []entity.ChunirecDateStored{
		{ChartID: 103, History: true, Score: 1000000, ClearLamp: "CLEAR", ComboLamp: "FULL COMBO", FullChain: "FULL CHAIN GOLD", UpdatedAt: histories[0].UpdatedAt},
		{ChartID: 203, Worldsend: true, History: true, Score: 990000, ClearLamp: "FAILED", ComboLamp: "NONE", FullChain: "NONE", UpdatedAt: histories[1].UpdatedAt},
	}, inserted)

	var marker struct {
		InitialSyncAt time.Time `db:"initial_sync_at"`
		AppliedAt     time.Time `db:"applied_at"`
	}
	require.NoError(t, db.GetContext(ctx, &marker, "SELECT initial_sync_at, applied_at FROM chunirec_date_corrections WHERE player_id = ?", playerID))
	assert.Equal(t, initial, marker.InitialSyncAt)
	assert.False(t, marker.AppliedAt.IsZero())
}
