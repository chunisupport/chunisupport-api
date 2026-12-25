package repository

import (
	"context"
	"fmt"
	"testing"

	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/chartconstant"
	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBestSlotRankingQueryService_List_割合順で楽曲情報を一括結合する(t *testing.T) {
	// Given
	db := mysqltest.NewDatabase(t, "")
	seedCharts(t, db, 101, 102, 103, 104, 105)

	_, err := db.Exec(`
		UPDATE songs SET is_deleted = id = 104, is_worldsend = id = 105;
		UPDATE songs SET display_id = '0000000000000001', title = '楽曲A' WHERE id = 101;
		UPDATE songs SET display_id = '0000000000000002', title = '楽曲B' WHERE id = 102;
		UPDATE songs SET display_id = '0000000000000003', title = '楽曲C' WHERE id = 103;
		UPDATE charts SET const = 14.8, is_const_unknown = FALSE WHERE id = 101;
		UPDATE charts SET const = 14.7, is_const_unknown = TRUE WHERE id = 102;
		INSERT INTO chart_best_slot_stats_by_rating_band
			(chart_id, rating_band_id, best_player_count, eligible_player_count, best_player_percentage) VALUES
			(104, 22, 20, 40, 50.0),
			(105, 22, 20, 40, 50.0),
			(101, 22, 10, 40, 25.0),
			(103, 22, 10, 40, 25.0),
			(102, 22, 8, 40, 20.0);
		INSERT INTO chart_stats_by_rating_band (chart_id, rating_band_id, average_score) VALUES
			(101, 22, 1007500.5),
			(103, 21, 999999.0),
			(102, 22, 1005000.0);
	`)
	require.NoError(t, err)

	service := NewBestSlotRankingQueryService(db)

	// When
	page, err := service.List(context.Background(), 22, nil, 2)

	// Then
	require.NoError(t, err)
	assert.Equal(t, 40, page.EligiblePlayerCount)
	require.Len(t, page.Items, 2)
	assert.Equal(t, "0000000000000001", page.Items[0].SongDisplayID)
	assert.Equal(t, "楽曲A", page.Items[0].SongTitle)
	assert.Equal(t, 1, page.Items[0].Rank)
	assert.Equal(t, chartconstant.ChartConstant(14.8), page.Items[0].ChartConst)
	assert.False(t, page.Items[0].IsConstUnknown)
	require.NotNil(t, page.Items[0].AverageScore)
	assert.Equal(t, 1007500.5, *page.Items[0].AverageScore)
	assert.Equal(t, "0000000000000003", page.Items[1].SongDisplayID)
	assert.Equal(t, 2, page.Items[1].Rank)
	assert.Nil(t, page.Items[1].AverageScore)
	require.NotNil(t, page.NextCursor)
	assert.Equal(t, "0000000000000003", page.NextCursor.SongDisplayID)
	assert.Equal(t, "MASTER", page.NextCursor.Difficulty)

	// When: 次ページ
	next, err := service.List(context.Background(), 22, page.NextCursor, 2)

	// Then
	require.NoError(t, err)
	require.Len(t, next.Items, 1)
	assert.Equal(t, "0000000000000002", next.Items[0].SongDisplayID)
	assert.Equal(t, 3, next.Items[0].Rank)
	assert.True(t, next.Items[0].IsConstUnknown)
	assert.Nil(t, next.NextCursor)
	var _ domainrepo.BestSlotRankingQueryService = service
}

// bestSlotRankingExpectedItem はランキング1件のうち、並び順と結合結果の検証に使う値です。
type bestSlotRankingExpectedItem struct {
	rank         int
	displayID    string
	difficulty   string
	playerCount  int
	percentage   float64
	averageScore *float64
}

func toBestSlotRankingExpectedItems(items []domainrepo.BestSlotRankingItem) []bestSlotRankingExpectedItem {
	result := make([]bestSlotRankingExpectedItem, 0, len(items))
	for _, item := range items {
		result = append(result, bestSlotRankingExpectedItem{
			rank: item.Rank, displayID: item.SongDisplayID, difficulty: item.Difficulty,
			playerCount: item.BestPlayerCount, percentage: item.BestPlayerPercentage, averageScore: item.AverageScore,
		})
	}
	return result
}

func TestBestSlotRankingQueryService_List_ページ境界によらず順序と順位を維持する(t *testing.T) {
	// Given
	db := mysqltest.NewDatabase(t, "")
	// 譜面IDの順と楽曲識別IDの順が逆になるようにし、譜面ID順に依存した並びを検出する
	seedCharts(t, db, 1, 2, 3, 4, 5, 6, 7, 8, 9)
	_, err := db.Exec(`
		UPDATE songs SET display_id = CONCAT('00000000000000', LPAD(HEX(200 - id), 2, '0'));
		UPDATE songs SET display_id = LOWER(display_id), is_deleted = id IN (4, 5), is_worldsend = id = 6;
		INSERT INTO charts (id, song_id, difficulty_id, const) VALUES
			(21, 1, 1, 5.0), (22, 1, 2, 8.0), (23, 1, 3, 12.0), (25, 1, 5, 15.0);
		INSERT INTO chart_best_slot_stats_by_rating_band
			(chart_id, rating_band_id, best_player_count, eligible_player_count, best_player_percentage) VALUES
			(4, 0, 900000, 1000000, 90.0),
			(7, 0, 500001, 1000000, 50.0001),
			-- 丸めにより割合が同じで人数だけが異なる
			(8, 0, 251234, 1000000, 25.1234),
			(9, 0, 251235, 1000000, 25.1234),
			-- 割合・人数とも同じ譜面が楽曲内・楽曲間に並び、対象外の楽曲も混ざる
			(1, 0, 100000, 1000000, 10.0),
			(2, 0, 100000, 1000000, 10.0),
			(3, 0, 100000, 1000000, 10.0),
			(5, 0, 100000, 1000000, 10.0),
			(6, 0, 100000, 1000000, 10.0),
			(21, 0, 100000, 1000000, 10.0),
			(22, 0, 100000, 1000000, 10.0),
			(23, 0, 1, 1000000, 0.0),
			(25, 0, 0, 1000000, 0.0),
			-- 別のレート帯は混ざらない
			(7, 22, 40, 40, 100.0);
		INSERT INTO chart_stats_by_rating_band (chart_id, rating_band_id, average_score) VALUES
			(7, 0, 1007500.5),
			(8, 22, 1000000.0),
			(9, 0, NULL);
	`)
	require.NoError(t, err)
	service := NewBestSlotRankingQueryService(db)
	expected := []bestSlotRankingExpectedItem{
		{rank: 1, displayID: "00000000000000c1", difficulty: "MASTER", playerCount: 500001, percentage: 50.0001, averageScore: new(1007500.5)},
		{rank: 2, displayID: "00000000000000bf", difficulty: "MASTER", playerCount: 251235, percentage: 25.1234},
		{rank: 3, displayID: "00000000000000c0", difficulty: "MASTER", playerCount: 251234, percentage: 25.1234},
		{rank: 4, displayID: "00000000000000c5", difficulty: "MASTER", playerCount: 100000, percentage: 10},
		{rank: 5, displayID: "00000000000000c6", difficulty: "MASTER", playerCount: 100000, percentage: 10},
		{rank: 6, displayID: "00000000000000c7", difficulty: "ADVANCED", playerCount: 100000, percentage: 10},
		{rank: 7, displayID: "00000000000000c7", difficulty: "BASIC", playerCount: 100000, percentage: 10},
		{rank: 8, displayID: "00000000000000c7", difficulty: "MASTER", playerCount: 100000, percentage: 10},
		{rank: 9, displayID: "00000000000000c7", difficulty: "EXPERT", playerCount: 1, percentage: 0},
	}

	// 件数がちょうど割り切れる場合・余る場合・1ページに収まる場合を含む
	for limit := 1; limit <= len(expected)+1; limit++ {
		t.Run(fmt.Sprintf("limit=%d", limit), func(t *testing.T) {
			var cursor *domainrepo.BestSlotRankingCursor
			for start := 0; start < len(expected); start += limit {
				// When
				page, err := service.List(context.Background(), 0, cursor, limit)

				// Then
				require.NoError(t, err)
				end := min(start+limit, len(expected))
				assert.Equal(t, 1000000, page.EligiblePlayerCount)
				assert.Equal(t, expected[start:end], toBestSlotRankingExpectedItems(page.Items))
				if end == len(expected) {
					assert.Nil(t, page.NextCursor)
					break
				}
				last := expected[end-1]
				require.Equal(t, &domainrepo.BestSlotRankingCursor{
					BestPlayerPercentage: last.percentage, BestPlayerCount: last.playerCount,
					SongDisplayID: last.displayID, Difficulty: last.difficulty,
				}, page.NextCursor)
				cursor = page.NextCursor
			}
		})
	}

	// 統計の再集計などでカーソルの行がなくなっても、並び順上の位置から続きを返す
	edgeCases := []struct {
		name         string
		ratingBandID int
		cursor       *domainrepo.BestSlotRankingCursor
		eligible     int
		expected     []bestSlotRankingExpectedItem
	}{
		{
			name:     "カーソルの行が存在しない場合は次の行から続ける",
			cursor:   &domainrepo.BestSlotRankingCursor{BestPlayerPercentage: 25.12345, BestPlayerCount: 1, SongDisplayID: "0000000000000001", Difficulty: "MASTER"},
			eligible: 1000000,
			expected: expected[1:3],
		},
		{
			name:     "最終行のカーソルは空のページを返す",
			cursor:   &domainrepo.BestSlotRankingCursor{BestPlayerPercentage: 0, BestPlayerCount: 1, SongDisplayID: "00000000000000c7", Difficulty: "EXPERT"},
			eligible: 1000000,
			expected: []bestSlotRankingExpectedItem{},
		},
		{
			name:         "統計のないレート帯は空のページを返す",
			ratingBandID: 21,
			expected:     []bestSlotRankingExpectedItem{},
		},
	}
	for _, tt := range edgeCases {
		t.Run(tt.name, func(t *testing.T) {
			// When
			page, err := service.List(context.Background(), tt.ratingBandID, tt.cursor, 2)

			// Then
			require.NoError(t, err)
			assert.Equal(t, tt.eligible, page.EligiblePlayerCount)
			assert.Equal(t, tt.expected, toBestSlotRankingExpectedItems(page.Items))
		})
	}
}
