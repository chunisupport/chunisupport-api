package repository

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFriendChartRankingQueryService_ListRecords_自分と相互承認済みフレンドのプレイ済みだけを返す(t *testing.T) {
	// Given
	db := setupTestDB(t)
	insertFriendChartRankingFixtures(t, db)

	query := NewFriendChartRankingQueryService()
	chart, err := query.FindChart(context.Background(), db, "0000000000000001", "MASTER")
	require.NoError(t, err)
	require.NotNil(t, chart)

	// When
	records, err := query.ListRecords(context.Background(), db, 1, chart.ChartID)

	// Then
	require.NoError(t, err)
	require.Len(t, records, 3)
	assert.Equal(t, []int{2, 3, 1}, []int{records[0].UserID, records[1].UserID, records[2].UserID})
	assert.Equal(t, []uint32{1_009_500, 1_009_500, 1_009_000}, []uint32{records[0].Score, records[1].Score, records[2].Score})
}

func TestFriendChartRankingQueryService_ListWorldsendRecords_自分と相互承認済みフレンドのプレイ済みだけを返す(t *testing.T) {
	// Given
	db := setupTestDB(t)
	insertFriendChartRankingFixtures(t, db)
	insertFriendWorldsendRankingFixtures(t, db)

	query := NewFriendChartRankingQueryService()
	chart, err := query.FindWorldsendChart(context.Background(), db, "0000000000000002")
	require.NoError(t, err)
	require.NotNil(t, chart)
	assert.Nil(t, chart.Const)
	require.NotNil(t, chart.LevelStar)
	require.NotNil(t, chart.Attribute)
	assert.Equal(t, 5, *chart.LevelStar)
	assert.Equal(t, "狂", *chart.Attribute)

	// When
	records, err := query.ListWorldsendRecords(context.Background(), db, 1, chart.ChartID)

	// Then
	require.NoError(t, err)
	require.Len(t, records, 3)
	assert.Equal(t, []int{2, 3, 1}, []int{records[0].UserID, records[1].UserID, records[2].UserID})
	assert.Equal(t, []uint32{1_009_700, 1_009_700, 1_009_100}, []uint32{records[0].Score, records[1].Score, records[2].Score})
	assert.Equal(t, "ALL JUSTICE", records[0].ComboLamp)
}

func insertFriendWorldsendRankingFixtures(t *testing.T, db *sqlx.DB) {
	t.Helper()
	updatedAt := time.Date(2026, 7, 9, 12, 0, 0, 0, time.UTC)
	_, err := db.Exec(`
		INSERT INTO songs (id, display_id, title, artist, genre_id, official_idx, is_worldsend, is_deleted)
		VALUES (2, '0000000000000002', 'WE楽曲名', 'WE artist', 1, '2', 1, 0);
		INSERT INTO worldsend_charts (id, song_id, level_star, attribute, notes)
		VALUES (20, 2, 5, '狂', 2000);
	`)
	require.NoError(t, err)
	_, err = db.Exec(`
		INSERT INTO player_worldsend_records (
			player_id, worldsend_chart_id, score, clear_lamp_id, combo_lamp_id, full_chain_id, updated_at
		) VALUES
			(101, 20, 1009100, 2, 1, 1, ?),
			(102, 20, 1009700, 2, 3, 1, ?),
			(103, 20, 1009700, 2, 2, 1, ?),
			(104, 20, 1010000, 2, 3, 1, ?)
	`, updatedAt, updatedAt.Add(time.Minute), updatedAt, updatedAt.Add(2*time.Minute))
	require.NoError(t, err)
}

func insertFriendChartRankingFixtures(t *testing.T, db *sqlx.DB) {
	t.Helper()
	updatedAt := time.Date(2026, 7, 9, 12, 0, 0, 0, time.UTC)
	_, err := db.Exec(`
		INSERT INTO songs (id, display_id, title, artist, genre_id, official_idx, is_worldsend, is_deleted)
		VALUES (1, '0000000000000001', '楽曲名', 'artist', 1, '1', 0, 0);
		INSERT INTO charts (id, song_id, difficulty_id, const, is_const_unknown)
		VALUES (10, 1, 4, 14.5, 0);
		INSERT INTO users (id, username) VALUES
			(1, 'me'),
			(2, 'friend1'),
			(3, 'friend2'),
			(4, 'oneway'),
			(5, 'unplayed');
		INSERT INTO players (id, user_id, player_name, player_level, official_player_rating) VALUES
			(101, 1, 'ME', 1, 0),
			(102, 2, 'FRIEND1', 1, 0),
			(103, 3, 'FRIEND2', 1, 0),
			(104, 4, 'ONEWAY', 1, 0),
			(105, 5, 'UNPLAYED', 1, 0);
		UPDATE users u JOIN players p ON p.user_id = u.id SET u.player_id = p.id;
		INSERT INTO friendships (user_id, friend_user_id, status_id, accepted_at) VALUES
			(1, 2, 2, CURRENT_TIMESTAMP), (2, 1, 2, CURRENT_TIMESTAMP),
			(1, 3, 2, CURRENT_TIMESTAMP), (3, 1, 2, CURRENT_TIMESTAMP),
			(1, 4, 2, CURRENT_TIMESTAMP);
	`)
	require.NoError(t, err)
	_, err = db.Exec(`
		INSERT INTO player_records (
			player_id, chart_id, score, clear_lamp_id, combo_lamp_id, full_chain_id, slot_id, updated_at
		) VALUES
			(101, 10, 1009000, 2, 1, 1, 1, ?),
			(102, 10, 1009500, 2, 3, 1, 1, ?),
			(103, 10, 1009500, 2, 2, 1, 1, ?),
			(104, 10, 1010000, 2, 3, 1, 1, ?)
	`, updatedAt, updatedAt.Add(time.Minute), updatedAt, updatedAt.Add(2*time.Minute))
	require.NoError(t, err)
}

type friendRankingQueryCapture struct {
	*sqlx.DB
	query string
	args  []any
}

func (c *friendRankingQueryCapture) SelectContext(ctx context.Context, dest any, query string, args ...any) error {
	c.query, c.args = query, args
	return c.DB.SelectContext(ctx, dest, query, args...)
}

func TestFriendChartRankingQueryService_対象プレイヤーと譜面の複合主キーで記録を取得する(t *testing.T) {
	for _, worldsend := range []bool{false, true} {
		name := "通常譜面"
		if worldsend {
			name = "WORLD'S END"
		}
		t.Run(name, func(t *testing.T) {
			db := setupTestDB(t)
			insertFriendChartRankingFixtures(t, db)
			insertFriendWorldsendRankingFixtures(t, db)
			capture := &friendRankingQueryCapture{DB: db}
			query := NewFriendChartRankingQueryService()
			var err error
			key := "player_id=? AND chart_id=?"
			if worldsend {
				_, err = query.ListWorldsendRecords(context.Background(), capture, 1, 20)
				key = "player_id=? AND worldsend_chart_id=?"
			} else {
				_, err = query.ListRecords(context.Background(), capture, 1, 10)
			}
			require.NoError(t, err)

			rows, err := db.Queryx("EXPLAIN QUERY PLAN "+capture.query, capture.args...)
			require.NoError(t, err)
			defer rows.Close()
			var details []string
			for rows.Next() {
				var id, parent, unused int
				var detail string
				require.NoError(t, rows.Scan(&id, &parent, &unused, &detail))
				details = append(details, detail)
			}
			require.NoError(t, rows.Err())
			assert.Contains(t, strings.Join(details, "\n"), key)
		})
	}
}

func TestFriendChartRankingQueryService_相互承認と同点時のユーザー名順を維持する(t *testing.T) {
	for _, worldsend := range []bool{false, true} {
		name := "通常譜面"
		if worldsend {
			name = "WORLD'S END"
		}
		t.Run(name, func(t *testing.T) {
			db := setupTestDB(t)
			insertFriendChartRankingFixtures(t, db)
			insertFriendWorldsendRankingFixtures(t, db)
			_, err := db.Exec(
				"UPDATE player_records SET updated_at = '2026-07-09 12:00:00';" +
					"UPDATE player_worldsend_records SET updated_at = '2026-07-09 12:00:00';" +
					"UPDATE users SET username = 'z_friend' WHERE id = 2;" +
					"INSERT INTO friendships (user_id, friend_user_id, status_id, accepted_at) VALUES (4, 1, 1, NULL), (1, 5, 2, CURRENT_TIMESTAMP), (5, 1, 2, CURRENT_TIMESTAMP);")
			require.NoError(t, err)
			query := NewFriendChartRankingQueryService()
			list := query.ListRecords
			chartID := 10
			if worldsend {
				list = query.ListWorldsendRecords
				chartID = 20
			}
			records, err := list(context.Background(), db, 1, chartID)
			require.NoError(t, err)
			require.Len(t, records, 3)
			assert.Equal(t, []int{3, 2, 1}, []int{records[0].UserID, records[1].UserID, records[2].UserID})

			_, err = db.Exec("UPDATE friendships SET status_id = 1, accepted_at = NULL WHERE user_id = 1 AND friend_user_id = 3")
			require.NoError(t, err)
			records, err = list(context.Background(), db, 1, chartID)
			require.NoError(t, err)
			require.Len(t, records, 2)
			assert.Equal(t, []int{2, 1}, []int{records[0].UserID, records[1].UserID})

			_, err = db.Exec("DELETE FROM friendships")
			require.NoError(t, err)
			records, err = list(context.Background(), db, 1, chartID)
			require.NoError(t, err)
			require.Len(t, records, 1)
			assert.Equal(t, 1, records[0].UserID)
			records, err = list(context.Background(), db, 5, chartID)
			require.NoError(t, err)
			assert.Empty(t, records)
		})
	}
}
