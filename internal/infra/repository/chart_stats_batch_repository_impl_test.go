package repository

import (
	"context"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/chartstatsbatch"
	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/ratingband"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// chartStatsBatchSourceResult は StreamSource がコールバックへ渡した値です。
type chartStatsBatchSourceResult struct {
	chartRecords     []chartstatsbatch.ChartRecord
	worldsendRecords []chartstatsbatch.ChartRecord
	eligiblePlayers  []chartstatsbatch.EligiblePlayer
	bestSlotRecords  []chartstatsbatch.BestSlotRecord
	bestSlotCharts   []int
	courseRecords    []chartstatsbatch.CourseRecord
}

func streamChartStatsBatchSource(t *testing.T, repo domainrepo.ChartStatsBatchRepository) chartStatsBatchSourceResult {
	t.Helper()
	var result chartStatsBatchSourceResult
	err := repo.StreamSource(context.Background(), domainrepo.ChartStatsBatchSourceCallbacks{
		ChartRecord: func(record chartstatsbatch.ChartRecord) error {
			result.chartRecords = append(result.chartRecords, record)
			return nil
		},
		WorldsendChartRecord: func(record chartstatsbatch.ChartRecord) error {
			result.worldsendRecords = append(result.worldsendRecords, record)
			return nil
		},
		EligiblePlayer: func(player chartstatsbatch.EligiblePlayer) error {
			result.eligiblePlayers = append(result.eligiblePlayers, player)
			return nil
		},
		BestSlotRecord: func(record chartstatsbatch.BestSlotRecord) error {
			result.bestSlotRecords = append(result.bestSlotRecords, record)
			return nil
		},
		BestSlotChart: func(chartID int) error {
			result.bestSlotCharts = append(result.bestSlotCharts, chartID)
			return nil
		},
		CourseRecord: func(record chartstatsbatch.CourseRecord) error {
			result.courseRecords = append(result.courseRecords, record)
			return nil
		},
	})
	require.NoError(t, err)
	return result
}

func TestChartStatsBatchRepository_FindRatingBands(t *testing.T) {
	// Given
	db := setupTestDB(t)
	_, err := db.Exec(`DELETE FROM rating_bands WHERE id NOT IN (0, 22)`)
	require.NoError(t, err)
	lower, upper := 17.0, 17.1

	// When
	bands, err := NewChartStatsBatchRepository(db).FindRatingBands(context.Background())

	// Then
	require.NoError(t, err)
	assert.Equal(t, []*ratingband.RatingBand{
		{ID: 0, Label: "ALL", SortOrder: 0},
		{ID: 22, Label: "17.0", MinInclusive: &lower, MaxExclusive: &upper, SortOrder: 22},
	}, bands)
}

func TestChartStatsBatchRepository_StreamSource(t *testing.T) {
	// Given
	db := setupTestDB(t)
	seedStatsPlayers(t, db)
	seedSongs(t, db, 1, 2, 3, 4)
	_, err := db.Exec(`
		-- 楽曲2と楽曲4は削除済みのため、その譜面はどの統計でも集計対象外
		UPDATE songs SET is_deleted = id IN (2, 4), is_worldsend = id IN (3, 4);
		INSERT INTO charts (id, song_id, difficulty_id, const) VALUES (10, 1, 4, 14.0), (20, 2, 4, 14.0), (30, 3, 4, 14.0), (11, 1, 5, 14.5);
		INSERT INTO worldsend_charts (id, song_id) VALUES (5, 3), (6, 4);
		INSERT INTO player_records (player_id, chart_id, score, clear_lamp_id, combo_lamp_id, slot_id) VALUES
			(1, 20, 1000000, 2, 1, 4),
			(2, 11, 1000000, 2, 2, 2),
			(1, 11, 1005000, 3, 3, 4),
			(1, 10, 990000, 1, 1, 2),
			(3, 10, 1009000, 2, 1, 2),
			(4, 10, 1010000, 2, 3, 2);
		INSERT INTO player_worldsend_records (player_id, worldsend_chart_id, score, clear_lamp_id, combo_lamp_id) VALUES
			(2, 5, 980000, 2, 1),
			(1, 5, 1010000, 6, 3),
			(3, 5, 1009000, 2, 1),
			(4, 5, 1000000, 2, 1),
			(1, 6, 1000000, 2, 1);
	`)
	require.NoError(t, err)

	// When
	result := streamChartStatsBatchSource(t, NewChartStatsBatchRepository(db))

	// Then: 譜面統計は不審ユーザーと削除済み楽曲を除外し、譜面ID順、同じ譜面内はプレイヤーID順に返す
	assert.Equal(t, []chartstatsbatch.ChartRecord{
		{ChartID: 10, BestAverageRating: 17.0, Score: 990000, ClearLampID: 1, ComboLampID: 1},
		{ChartID: 11, BestAverageRating: 17.0, Score: 1005000, ClearLampID: 3, ComboLampID: 3},
		{ChartID: 11, BestAverageRating: 16.5, Score: 1000000, ClearLampID: 2, ComboLampID: 2},
	}, result.chartRecords)
	assert.Equal(t, []chartstatsbatch.ChartRecord{
		{ChartID: 5, BestAverageRating: 17.0, Score: 1010000, ClearLampID: 6, ComboLampID: 3},
		{ChartID: 5, BestAverageRating: 16.5, Score: 980000, ClearLampID: 2, ComboLampID: 1},
	}, result.worldsendRecords)
	// Then: ベスト枠採用率は不審ユーザーを除外し、ベスト枠の記録だけを対象にする
	assert.ElementsMatch(t, []chartstatsbatch.EligiblePlayer{{BestAverageRating: 17.0}, {BestAverageRating: 16.5}}, result.eligiblePlayers)
	assert.ElementsMatch(t, []chartstatsbatch.BestSlotRecord{
		{ChartID: 10, BestAverageRating: 17.0},
		{ChartID: 11, BestAverageRating: 16.5},
	}, result.bestSlotRecords)
	// Then: 削除済み楽曲と WORLD'S END の譜面は採用率の対象外
	assert.Equal(t, []int{10, 11}, result.bestSlotCharts)
}

func TestChartStatsBatchRepository_ReplaceAll_統計テーブルを入れ替える(t *testing.T) {
	// Given: 前回の集計結果
	db := setupTestDB(t)
	seedExistingChartStats(t, db)
	average, median, percentage := 1004000.5, 1004500.0, 25.0
	snapshot := &chartstatsbatch.Snapshot{
		ChartStats: []*entity.ChartStatsByRatingBand{{
			ChartID: 10, RatingBandID: 22,
			Rank:         entity.ChartRankStats{AAAL: 1, S: 2, SP: 3, SS: 4, SSP: 5, SSS: 6, SSSP: 7, Max: 8},
			Combo:        entity.ChartComboStats{None: 9, FC: 10, AJ: 11, AJC: 12},
			Clear:        entity.ChartClearStats{Failed: 13, Clear: 14, Hard: 15, Brave: 16, Absolute: 17, Catastrophy: 18},
			AverageScore: &average, MedianScore: &median, PlayerCount: 19,
		}},
		WorldsendChartStats: []*entity.ChartStatsByRatingBand{{ChartID: 5, RatingBandID: 0, Clear: entity.ChartClearStats{Failed: 1}, PlayerCount: 1}},
		BestSlotStats: []*entity.ChartBestSlotStatsByRatingBand{
			{ChartID: 10, RatingBandID: 0, BestPlayerCount: 1, EligiblePlayerCount: 4, BestPlayerPercentage: &percentage},
			{ChartID: 10, RatingBandID: 21},
		},
	}

	// When
	err := NewChartStatsBatchRepository(db).ReplaceAll(context.Background(), snapshot)

	// Then
	require.NoError(t, err)
	chartStats, err := NewChartStatsRepository(db).FindChartStatsByChartIDs(context.Background(), db, []int{10, 999})
	require.NoError(t, err)
	assert.Equal(t, snapshot.ChartStats, chartStats)
	worldsendStats, err := NewChartStatsRepository(db).FindWorldsendChartStatsByChartIDs(context.Background(), db, []int{5, 999})
	require.NoError(t, err)
	assert.Equal(t, snapshot.WorldsendChartStats, worldsendStats)
	bestSlotStats, err := NewChartStatsRepository(db).FindChartBestSlotStatsByChartIDs(context.Background(), db, []int{10, 999})
	require.NoError(t, err)
	assert.ElementsMatch(t, snapshot.BestSlotStats, bestSlotStats)
}

func TestChartStatsBatchRepository_ReplaceAll_挿入件数が1文の上限を超えても全件挿入する(t *testing.T) {
	// Given
	db := setupTestDB(t)
	ids := make([]int, info.ChartStatsBatchInsertChunkSize+1)
	stats := make([]*entity.ChartBestSlotStatsByRatingBand, 0, len(ids))
	for i := range ids {
		ids[i] = i + 1
		stats = append(stats, &entity.ChartBestSlotStatsByRatingBand{ChartID: ids[i], RatingBandID: 0})
	}
	seedCharts(t, db, ids...)

	// When
	err := NewChartStatsBatchRepository(db).ReplaceAll(context.Background(), &chartstatsbatch.Snapshot{BestSlotStats: stats})

	// Then
	require.NoError(t, err)
	var count int
	require.NoError(t, db.Get(&count, `SELECT COUNT(*) FROM chart_best_slot_stats_by_rating_band`))
	assert.Equal(t, info.ChartStatsBatchInsertChunkSize+1, count)
}

func TestChartStatsBatchRepository_ReplaceAll_失敗した場合は既存の統計を維持する(t *testing.T) {
	// Given: 前回の集計結果
	db := setupTestDB(t)
	seedExistingChartStats(t, db)
	invalidPercentage := 200.0
	snapshot := &chartstatsbatch.Snapshot{
		ChartStats: []*entity.ChartStatsByRatingBand{{ChartID: 10, RatingBandID: 0, PlayerCount: 1}},
		// 最後に挿入するベスト枠採用率が制約違反になる
		BestSlotStats: []*entity.ChartBestSlotStatsByRatingBand{
			{ChartID: 10, RatingBandID: 0, BestPlayerCount: 1, EligiblePlayerCount: 1, BestPlayerPercentage: &invalidPercentage},
		},
	}

	// When
	err := NewChartStatsBatchRepository(db).ReplaceAll(context.Background(), snapshot)

	// Then
	assert.Error(t, err)
	for _, query := range []string{
		`SELECT chart_id FROM chart_stats_by_rating_band`,
		`SELECT worldsend_chart_id FROM worldsend_chart_stats_by_rating_band`,
		`SELECT chart_id FROM chart_best_slot_stats_by_rating_band`,
	} {
		var chartIDs []int
		require.NoError(t, db.Select(&chartIDs, query))
		assert.Equal(t, []int{999}, chartIDs, query)
	}
}

func TestChartStatsBatchRepository_StreamSource_コース記録(t *testing.T) {
	// Given
	db := setupTestDB(t)
	seedStatsPlayers(t, db)
	seedCourses(t, db, 10, 20, 30)
	_, err := db.Exec(`
		-- コース30は削除済みのため集計対象外
		UPDATE courses SET is_deleted = TRUE WHERE id = 30;
		INSERT INTO player_course_records (player_id, course_id, score, is_clear, combo_lamp_id) VALUES
			(2, 20, 2800000, 1, 1),
			(2, 10, 1500000, 0, 1),
			(1, 10, 3030000, 1, 3),
			(1, 30, 3000000, 1, 2),
			(3, 10, 3000000, 1, 2),
			(4, 10, 3000000, 1, 2);
	`)
	require.NoError(t, err)

	// When
	result := streamChartStatsBatchSource(t, NewChartStatsBatchRepository(db))

	// Then: 譜面統計と同じ条件で除外し、コースID順、同じコース内はプレイヤーID順に返す
	assert.Equal(t, []chartstatsbatch.CourseRecord{
		{CourseID: 10, BestAverageRating: 17.0, Score: 3030000, IsClear: true, ComboLampID: 3},
		{CourseID: 10, BestAverageRating: 16.5, Score: 1500000, IsClear: false, ComboLampID: 1},
		{CourseID: 20, BestAverageRating: 16.5, Score: 2800000, IsClear: true, ComboLampID: 1},
	}, result.courseRecords)
}

func TestChartStatsBatchRepository_ReplaceAll_コース統計を入れ替える(t *testing.T) {
	// Given: 前回の集計結果
	db := setupTestDB(t)
	seedCourses(t, db, 10, 999)
	_, err := db.Exec(`INSERT INTO course_stats_by_rating_band (course_id, rating_band_id) VALUES (999, 0)`)
	require.NoError(t, err)
	average, median := 2900000.5, 2950000.0
	snapshot := &chartstatsbatch.Snapshot{
		CourseStats: []*entity.CourseStatsByRatingBand{
			{
				CourseID: 10, RatingBandID: 0,
				Combo: entity.CourseComboStats{None: 1, FC: 2, AJ: 3}, Clear: entity.CourseClearStats{Failed: 4, Clear: 5},
				AverageScore: &average, MedianScore: &median, PlayerCount: 9,
			},
			{CourseID: 10, RatingBandID: 22, Combo: entity.CourseComboStats{None: 1}, Clear: entity.CourseClearStats{Failed: 1}, PlayerCount: 1},
		},
	}

	// When
	err = NewChartStatsBatchRepository(db).ReplaceAll(context.Background(), snapshot)

	// Then: 前回の行は消え、全列が保存される
	require.NoError(t, err)
	repo := NewCourseStatsRepository(db)
	stats, err := repo.FindByCourseID(context.Background(), db, 10)
	require.NoError(t, err)
	assert.Equal(t, snapshot.CourseStats, stats)
	previous, err := repo.FindByCourseID(context.Background(), db, 999)
	require.NoError(t, err)
	assert.Empty(t, previous)
}

func TestChartStatsBatchRepository_ReplaceAll_失敗した場合は既存のコース統計も維持する(t *testing.T) {
	tests := []struct {
		name string
		// Given: 入れ替えに失敗するスナップショット
		snapshot func() *chartstatsbatch.Snapshot
	}{
		{
			name: "コース統計より前の挿入が失敗する",
			snapshot: func() *chartstatsbatch.Snapshot {
				invalidPercentage := 200.0
				return &chartstatsbatch.Snapshot{
					BestSlotStats: []*entity.ChartBestSlotStatsByRatingBand{
						{ChartID: 10, RatingBandID: 0, BestPlayerCount: 1, EligiblePlayerCount: 1, BestPlayerPercentage: &invalidPercentage},
					},
					CourseStats: []*entity.CourseStatsByRatingBand{{CourseID: 10, RatingBandID: 0, PlayerCount: 1}},
				}
			},
		},
		{
			name: "最後に挿入するコース統計が主キー重複で失敗する",
			snapshot: func() *chartstatsbatch.Snapshot {
				return &chartstatsbatch.Snapshot{
					ChartStats: []*entity.ChartStatsByRatingBand{{ChartID: 10, RatingBandID: 0, PlayerCount: 1}},
					CourseStats: []*entity.CourseStatsByRatingBand{
						{CourseID: 10, RatingBandID: 0, PlayerCount: 1},
						{CourseID: 10, RatingBandID: 0, PlayerCount: 2},
					},
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: 前回の集計結果
			db := setupTestDB(t)
			seedExistingChartStats(t, db)
			seedCourses(t, db, 10, 999)
			_, err := db.Exec(`INSERT INTO course_stats_by_rating_band (course_id, rating_band_id) VALUES (999, 0)`)
			require.NoError(t, err)

			// When
			err := NewChartStatsBatchRepository(db).ReplaceAll(context.Background(), tt.snapshot())

			// Then: どの統計テーブルも前回の内容のまま
			assert.Error(t, err)
			for _, query := range []string{
				`SELECT chart_id FROM chart_stats_by_rating_band`,
				`SELECT chart_id FROM chart_best_slot_stats_by_rating_band`,
				`SELECT course_id FROM course_stats_by_rating_band`,
			} {
				var ids []int
				require.NoError(t, db.Select(&ids, query))
				assert.Equal(t, []int{999}, ids, query)
			}
		})
	}
}

func TestCourseStatsMySQL_バッチの入れ替え結果をレーティング帯ごとに取得できる(t *testing.T) {
	// Given: 本番マイグレーションを適用したDBに、集計対象と対象外のプレイヤー・コースがある
	db := mysqltest.NewDatabase(t, "")
	_, err := db.Exec(`INSERT INTO users (id, username, is_suspicious) VALUES (1, 'stats_one', 0), (2, 'stats_two', 0), (3, 'stats_three', 1);
		INSERT INTO players (id, user_id, player_name, player_level, official_player_rating, official_overpower, best_average_rating)
			VALUES (1, 1, '一', 10, 17.00, 100.00, 17.05), (2, 2, '二', 10, 16.00, 100.00, 16.55), (3, 3, '三', 10, 17.00, 100.00, 17.05);
		INSERT INTO courses (id, display_id, official_idx, name, course_class_id, is_deleted) VALUES
			(10, '0000000000000010', 'c10', 'コース10', 1, 0), (11, '0000000000000011', 'c11', '削除済み', 1, 1);
		INSERT INTO player_course_records (player_id, course_id, score, is_clear, combo_lamp_id, updated_at) VALUES
			(1, 10, 3030000, 1, 3, '2026-11-01 00:00:00'),
			(2, 10, 1500000, 0, 1, '2026-11-01 00:00:00'),
			(3, 10, 3000000, 1, 2, '2026-11-01 00:00:00'),
			(1, 11, 3000000, 1, 2, '2026-11-01 00:00:00');
		INSERT INTO course_stats_by_rating_band (course_id, rating_band_id, player_count) VALUES (11, 0, 99);`)
	require.NoError(t, err)
	ctx := context.Background()
	batchRepo := NewChartStatsBatchRepository(db)
	bands, err := batchRepo.FindRatingBands(ctx)
	require.NoError(t, err)
	calculator := chartstatsbatch.NewCourseStatsCalculator(bands)
	source := streamChartStatsBatchSource(t, batchRepo)
	for _, record := range source.courseRecords {
		calculator.Add(record)
	}

	// When
	require.NoError(t, batchRepo.ReplaceAll(ctx, &chartstatsbatch.Snapshot{CourseStats: calculator.Results()}))

	// Then: ALL と、各プレイヤーが属する帯だけに行ができる。不審ユーザーと削除済みコースは含まれない。
	type row struct {
		Label        string   `db:"label"`
		PlayerCount  int      `db:"player_count"`
		ClearFailed  int      `db:"clear_failed"`
		ClearClear   int      `db:"clear_clear"`
		ComboNone    int      `db:"combo_none"`
		ComboFC      int      `db:"combo_fc"`
		ComboAJ      int      `db:"combo_aj"`
		AverageScore *float64 `db:"average_score"`
		MedianScore  *float64 `db:"median_score"`
	}
	var got []row
	require.NoError(t, db.Select(&got, `SELECT rb.label, s.player_count, s.clear_failed, s.clear_clear, s.combo_none, s.combo_fc, s.combo_aj, s.average_score, s.median_score
		FROM course_stats_by_rating_band s INNER JOIN rating_bands rb ON rb.id = s.rating_band_id
		WHERE s.course_id = 10 ORDER BY rb.sort_order`))
	theoretical := 3030000.0
	assert.Equal(t, []row{
		{Label: "ALL", PlayerCount: 2, ClearFailed: 1, ClearClear: 1, ComboNone: 1, ComboAJ: 1, AverageScore: &theoretical, MedianScore: &theoretical},
		{Label: "16.5", PlayerCount: 1, ClearFailed: 1, ComboNone: 1},
		{Label: "17.0", PlayerCount: 1, ClearClear: 1, ComboAJ: 1, AverageScore: &theoretical, MedianScore: &theoretical},
	}, got)
	deleted, err := NewCourseStatsRepository(db).FindByCourseID(ctx, db, 11)
	require.NoError(t, err)
	assert.Empty(t, deleted)
}

func seedStatsPlayers(t *testing.T, db *sqlx.DB) {
	t.Helper()
	seedPlayers(t, db, 1, 2, 3, 4)
	_, err := db.Exec(`
		UPDATE users SET is_suspicious = TRUE WHERE id = 3;
		UPDATE players SET best_average_rating = CASE id WHEN 1 THEN 17.0 WHEN 2 THEN 16.5 WHEN 3 THEN 17.2 END;
	`)
	require.NoError(t, err)
}

func seedExistingChartStats(t *testing.T, db *sqlx.DB) {
	t.Helper()
	seedCharts(t, db, 10, 999)
	seedWorldsendCharts(t, db, 5)
	seedSongs(t, db, 1999)
	_, err := db.Exec(`
		INSERT INTO worldsend_charts (id, song_id) VALUES (999, 1999);
		INSERT INTO chart_stats_by_rating_band (chart_id, rating_band_id) VALUES (999, 0);
		INSERT INTO worldsend_chart_stats_by_rating_band (worldsend_chart_id, rating_band_id) VALUES (999, 0);
		INSERT INTO chart_best_slot_stats_by_rating_band
			(chart_id, rating_band_id, best_player_count, eligible_player_count, best_player_percentage)
		VALUES (999, 0, 1, 1, 100);
	`)
	require.NoError(t, err)
}
