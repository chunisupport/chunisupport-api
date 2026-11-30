package repository

import (
	"context"
	"testing"

	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChartStatsExportQueryService_Get_未プレイ譜面を含めて一括取得する(t *testing.T) {
	// Given
	database := mysqltest.NewDatabase(t, "")

	_, err := database.Exec(`
		DELETE FROM rating_bands WHERE id > 2;
		INSERT INTO songs (id, display_id, title, is_worldsend, is_deleted, genre_id, artist, official_idx) VALUES
			(1, '0000000000000001', 'プレイ済み', 0, 0, 1, '作者', '1'),
			(2, '0000000000000002', '未プレイ', 0, 0, 1, '作者', '2'),
			(3, '0000000000000003', '削除済み', 0, 1, 1, '作者', '3'),
			(4, '0000000000000004', 'WE', 1, 0, 1, '作者', '4');
		INSERT INTO charts (id, song_id, difficulty_id, const, is_const_unknown) VALUES (11, 1, 4, 12.7, 1), (12, 2, 1, 3.0, 0), (13, 3, 4, 14.0, 0);
		INSERT INTO worldsend_charts (id, song_id, level_star, attribute) VALUES (21, 4, 5, '狂');
		INSERT INTO chart_stats_by_rating_band (chart_id, rating_band_id, rank_aaal, rank_s, rank_sp, rank_ss, rank_ssp, rank_sss, rank_sssp, rank_max,
			combo_none, combo_fc, combo_aj, combo_ajc, clear_failed, clear_clear, clear_hard, clear_brave, clear_absolute, clear_catastrophy,
			player_count, average_score, median_score) VALUES
			(11, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 1007000.5, 1008000),
			(11, 1, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 1005000, 1006000);
		INSERT INTO worldsend_chart_stats_by_rating_band (worldsend_chart_id, rating_band_id, rank_aaal, rank_s, rank_sp, rank_ss, rank_ssp, rank_sss, rank_sssp, rank_max,
			combo_none, combo_fc, combo_aj, combo_ajc, clear_failed, clear_clear, clear_hard, clear_brave, clear_absolute, clear_catastrophy,
			player_count, average_score, median_score) VALUES
			(21, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 1009000.5, 1010000);
	`)
	require.NoError(t, err)
	service := NewChartStatsExportQueryService(database)

	// When
	snapshot, err := service.Get(context.Background())

	// Then
	require.NoError(t, err)
	require.Len(t, snapshot.Charts, 2)
	assert.Equal(t, "BASIC", snapshot.Charts[0].Difficulty)
	assert.Equal(t, 0, snapshot.Charts[0].PlayerCount)
	assert.Equal(t, []domainrepo.ChartStatsExportScore{{RatingBand: "ALL"}, {RatingBand: "-14.9"}, {RatingBand: "15.0"}}, snapshot.Charts[0].Scores)
	assert.Equal(t, "MASTER", snapshot.Charts[1].Difficulty)
	assert.Equal(t, 19, snapshot.Charts[1].PlayerCount)
	assert.Equal(t, 8, snapshot.Charts[1].Rank.Max)
	assert.Equal(t, 12, snapshot.Charts[1].Combo.AJC)
	assert.Equal(t, domainrepo.ChartStatsExportClear{Failed: 13, Clear: 14, Hard: 15, Brave: 16, Absolute: 17, Catastrophy: 18}, snapshot.Charts[1].Clear)
	require.Len(t, snapshot.Charts[1].Scores, 3)
	assert.Equal(t, "ALL", snapshot.Charts[1].Scores[0].RatingBand)
	assert.Equal(t, 1007000.5, *snapshot.Charts[1].Scores[0].AverageScore)
	assert.Equal(t, 1008000.0, *snapshot.Charts[1].Scores[0].MedianScore)
	assert.Equal(t, "-14.9", snapshot.Charts[1].Scores[1].RatingBand)
	assert.Equal(t, 1005000.0, *snapshot.Charts[1].Scores[1].AverageScore)
	assert.Nil(t, snapshot.Charts[1].Scores[2].AverageScore)
	require.Len(t, snapshot.WorldsendCharts, 1)
	assert.Equal(t, 5, *snapshot.WorldsendCharts[0].LevelStar)
	assert.Equal(t, "狂", *snapshot.WorldsendCharts[0].Attribute)
	assert.Equal(t, 19, snapshot.WorldsendCharts[0].PlayerCount)
	assert.Equal(t, domainrepo.ChartStatsExportClear{Failed: 13, Clear: 14, Hard: 15, Brave: 16, Absolute: 17, Catastrophy: 18}, snapshot.WorldsendCharts[0].Clear)
	require.Len(t, snapshot.WorldsendCharts[0].Scores, 3)
	assert.Equal(t, 1009000.5, *snapshot.WorldsendCharts[0].Scores[0].AverageScore)
	assert.Equal(t, 1010000.0, *snapshot.WorldsendCharts[0].Scores[0].MedianScore)
	assert.Nil(t, snapshot.WorldsendCharts[0].Scores[1].MedianScore)
	var _ domainrepo.ChartStatsExportQueryService = service
}
