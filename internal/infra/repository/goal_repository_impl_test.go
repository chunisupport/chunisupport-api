package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/goalcondition"
	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupGoalRepositoryDB(t *testing.T) *sqlx.DB {
	t.Helper()

	db := mysqltest.NewDatabase(t, "")
	seedUsers(t, db, 1, 2, 10, 20)
	seedSongs(t, db, 1, 2, 3)

	fixtures := []string{
		`UPDATE songs SET released_at = '2024-01-01', is_deleted = (id = 3)`,
		`INSERT INTO charts (id, song_id, difficulty_id, const, is_const_unknown) VALUES
			(97, 1, 1, 3.0, 0),
			(98, 1, 2, 6.0, 0),
			(99, 1, 3, 10.0, 0),
			(101, 1, 4, 14.0, 0),
			(102, 1, 5, 15.0, 0),
			(201, 2, 4, 14.5, 0),
			(202, 2, 5, 14.5, 0),
			(301, 3, 5, 16.0, 0)`,
	}
	for _, stmt := range fixtures {
		_, err := db.Exec(stmt)
		require.NoError(t, err)
	}

	return db
}

func TestGoalRepository_ListByUserIDOrdersByGroupAndPutsUnclassifiedLast(t *testing.T) {
	// Given
	db := setupGoalRepositoryDB(t)
	_, err := db.Exec(`INSERT INTO goal_groups (id, user_id, name, sort_order, created_at) VALUES
		(10, 1, 'second group', 2, '2026-01-01'),
		(20, 1, 'first group', 1, '2026-01-01')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO goals
		(id, user_id, group_id, title, achievement_type_id, achievement_params, attributes, invert_value, invert_percentage, sort_order, created_at)
		VALUES
		(1, 1, NULL, 'unclassified', 1, '{}', '{}', 0, 0, 1, '2026-01-01'),
		(2, 1, 10, 'group second', 1, '{}', '{}', 0, 0, 1, '2026-01-01'),
		(3, 1, 20, 'within second', 1, '{}', '{}', 0, 0, 2, '2026-01-01'),
		(4, 1, 20, 'within first', 1, '{}', '{}', 0, 0, 1, '2026-01-01')`)
	require.NoError(t, err)
	repo := &goalRepository{db: db}

	// When
	goals, err := repo.ListByUserID(context.Background(), db, 1)

	// Then
	require.NoError(t, err)
	assert.Equal(t, []uint32{4, 3, 2, 1}, []uint32{goals[0].ID, goals[1].ID, goals[2].ID, goals[3].ID})
}

func TestGoalRepository_DeleteByUserIDDeletesOnlyOwnedGoals(t *testing.T) {
	// Given
	db := setupGoalRepositoryDB(t)
	_, err := db.Exec(`INSERT INTO goals
		(id, user_id, title, achievement_type_id, achievement_params, attributes, invert_value, invert_percentage, sort_order)
		VALUES
		(1, 10, '削除対象', 1, '{}', '{}', 0, 0, 1),
		(2, 20, '別ユーザー', 1, '{}', '{}', 0, 0, 1)`)
	require.NoError(t, err)
	repo := &goalRepository{db: db}

	// When
	err = repo.DeleteByUserID(context.Background(), db, 10)

	// Then
	require.NoError(t, err)
	var userIDs []int
	require.NoError(t, db.Select(&userIDs, `SELECT user_id FROM goals ORDER BY id`))
	assert.Equal(t, []int{20}, userIDs)
}

func TestGoalRepository_ListByUserIDReturnsSortOrder(t *testing.T) {
	// Given
	db := setupGoalRepositoryDB(t)
	_, err := db.Exec(`INSERT INTO goals
		(id, user_id, title, achievement_type_id, achievement_params, attributes, invert_value, invert_percentage, sort_order, created_at)
		VALUES
		(10, 1, 'second', 1, '{}', '{}', 0, 0, 2, '2026-01-01'),
		(20, 1, 'first', 1, '{}', '{}', 0, 0, 1, '2026-01-02')`)
	require.NoError(t, err)
	repo := &goalRepository{db: db}

	// When
	goals, err := repo.ListByUserID(context.Background(), db, 1)

	// Then
	require.NoError(t, err)
	require.Len(t, goals, 2)
	assert.Equal(t, uint32(20), goals[0].ID)
	assert.Equal(t, uint16(1), goals[0].SortOrder)
	assert.Equal(t, uint32(10), goals[1].ID)
	assert.Equal(t, uint16(2), goals[1].SortOrder)
}

func TestGoalRepository_PersistsInvertFlagsIndependently(t *testing.T) {
	// Given
	db := setupGoalRepositoryDB(t)
	repo := &goalRepository{db: db}
	goal := &entity.Goal{
		UserID:            1,
		Title:             "反転テスト",
		AchievementTypeID: 1,
		AchievementParams: goalcondition.Params{},
		Attributes:        goalcondition.Attributes{},
		InvertValue:       true,
		InvertPercentage:  false,
		SortOrder:         1,
	}

	// When
	err := repo.Create(context.Background(), db, goal)

	// Then
	require.NoError(t, err)
	created, err := repo.FindByIDAndUserID(context.Background(), db, goal.ID, goal.UserID)
	require.NoError(t, err)
	assert.True(t, created.InvertValue)
	assert.False(t, created.InvertPercentage)

	// When
	created.InvertValue = false
	created.InvertPercentage = true
	err = repo.Save(context.Background(), db, created)

	// Then
	require.NoError(t, err)
	updated, err := repo.FindByIDAndUserID(context.Background(), db, goal.ID, goal.UserID)
	require.NoError(t, err)
	assert.False(t, updated.InvertValue)
	assert.True(t, updated.InvertPercentage)
}

func TestGoalRepository_PersistsGaugeStart(t *testing.T) {
	// Given
	db := setupGoalRepositoryDB(t)
	repo := &goalRepository{db: db}
	goal := &entity.Goal{
		UserID:                      1,
		Title:                       "スタート位置テスト",
		AchievementTypeID:           8,
		AchievementParams:           goalcondition.RestoreParams(goalcondition.ParamsFields{Total: goalcondition.Value(99.8)}),
		Attributes:                  goalcondition.Attributes{},
		GaugeStart:                  99.6,
		ApplyGaugeStartToPercentage: true,
		SortOrder:                   1,
	}

	// When
	err := repo.Create(context.Background(), db, goal)

	// Then
	require.NoError(t, err)
	created, err := repo.FindByIDAndUserID(context.Background(), db, goal.ID, goal.UserID)
	require.NoError(t, err)
	assert.Equal(t, 99.6, created.GaugeStart)
	assert.True(t, created.ApplyGaugeStartToPercentage)

	// When
	created.GaugeStart = 0
	created.ApplyGaugeStartToPercentage = false
	err = repo.Save(context.Background(), db, created)

	// Then
	require.NoError(t, err)
	goals, err := repo.ListByUserID(context.Background(), db, goal.UserID)
	require.NoError(t, err)
	require.Len(t, goals, 1)
	assert.Equal(t, float64(0), goals[0].GaugeStart)
	assert.False(t, goals[0].ApplyGaugeStartToPercentage)
}

// jsonArgCapturingExecutor は Executor へ渡す引数を記録します。
// SQL ドライバーに渡す JSON 引数の型も検証します。
type jsonArgCapturingExecutor struct {
	domainrepo.Executor
	args []any
}

func (e *jsonArgCapturingExecutor) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	e.args = args
	return e.Executor.ExecContext(ctx, query, args...)
}

func (e *jsonArgCapturingExecutor) NamedExecContext(ctx context.Context, query string, arg any) (sql.Result, error) {
	_, args, err := sqlx.Named(query, arg)
	if err != nil {
		return nil, err
	}
	e.args = args
	return e.Executor.NamedExecContext(ctx, query, arg)
}

func TestGoalPersistence_JSON列へjsonRawMessageとして渡す(t *testing.T) {
	newGoal := func() *entity.Goal {
		return &entity.Goal{
			UserID:            1,
			Title:             "JSONテスト",
			AchievementTypeID: 1,
			AchievementParams: goalcondition.RestoreParams(goalcondition.ParamsFields{Count: goalcondition.Value(1)}),
			Attributes:        goalcondition.Attributes{},
			SortOrder:         1,
		}
	}
	tests := []struct {
		name string
		// When: 目標を書き込む操作
		write func(ctx context.Context, repo *goalRepository, exec domainrepo.Executor) error
	}{
		{
			name: "目標の作成",
			write: func(ctx context.Context, repo *goalRepository, exec domainrepo.Executor) error {
				return repo.Create(ctx, exec, newGoal())
			},
		},
		{
			name: "目標の更新",
			write: func(ctx context.Context, repo *goalRepository, exec domainrepo.Executor) error {
				goal := newGoal()
				if err := repo.Create(ctx, repo.db, goal); err != nil {
					return err
				}
				return repo.Save(ctx, exec, goal)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			db := setupGoalRepositoryDB(t)
			repo := &goalRepository{db: db}
			exec := &jsonArgCapturingExecutor{Executor: db}

			// When
			err := tt.write(context.Background(), repo, exec)

			// Then
			require.NoError(t, err)
			assert.Contains(t, exec.args, json.RawMessage(`{"count":1}`))
			assert.Contains(t, exec.args, json.RawMessage(`{}`))
		})
	}
}

// TestGoalRepository_保存済みJSONを変えずに読み書きする は、過去の形式を含むJSON列の値が
// エンティティへの変換と保存を経ても変わらないことを、MySQLが整形した実際の値で検証します。
func TestGoalRepository_保存済みJSONを変えずに読み書きする(t *testing.T) {
	tests := []struct {
		name       string
		params     string
		attributes string
	}{
		{name: "初期形式", params: `{"score":1000000,"count":1}`, attributes: `{"diff":4,"const":{"min":13.7,"max":14.2}}`},
		{name: "nullと複数選択", params: `{"total":null,"remaining":1.234}`, attributes: `{"diff":[3,4],"ver":[4],"name_folder":"A"}`},
		{name: "空", params: `{}`, attributes: `{}`},
		{name: "現行の項目で表せない値", params: `{"totla":100}`, attributes: `{"diff":"MASTER","const":{"min":1,"x":2}}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			db := setupGoalRepositoryDB(t)
			_, err := db.Exec(`INSERT INTO goals
				(id, user_id, title, achievement_type_id, achievement_params, attributes, invert_value, invert_percentage, sort_order)
				VALUES (1, 1, 'legacy', 1, ?, ?, 0, 0, 1)`, tt.params, tt.attributes)
			require.NoError(t, err)
			repo := &goalRepository{db: db}

			// When
			goals, err := repo.ListByUserID(context.Background(), db, 1)
			require.NoError(t, err)
			require.Len(t, goals, 1)
			require.NoError(t, repo.Save(context.Background(), db, goals[0]))

			// Then
			var stored struct {
				Params     string `db:"achievement_params"`
				Attributes string `db:"attributes"`
			}
			require.NoError(t, db.Get(&stored, `SELECT achievement_params, attributes FROM goals WHERE id = 1`))
			assert.JSONEq(t, tt.params, stored.Params)
			assert.JSONEq(t, tt.attributes, stored.Attributes)
		})
	}
}

func TestGoalRepository_SaveGoalOrderAssignsDenseSortOrders(t *testing.T) {
	// Given
	db := setupGoalRepositoryDB(t)
	_, err := db.Exec(`INSERT INTO goals
		(id, user_id, title, achievement_type_id, achievement_params, attributes, invert_value, invert_percentage, sort_order, created_at)
		VALUES
		(10, 1, 'first', 1, '{}', '{}', 0, 0, 1, '2026-01-01'),
		(20, 1, 'second', 1, '{}', '{}', 0, 0, 2, '2026-01-02'),
		(30, 1, 'third', 1, '{}', '{}', 0, 0, 3, '2026-01-03'),
		(99, 2, 'other user', 1, '{}', '{}', 0, 0, 1, '2026-01-04')`)
	require.NoError(t, err)
	repo := &goalRepository{db: db}

	// When
	arrangement, err := entity.NewGoalArrangement(1, []*entity.Goal{
		{ID: 30, UserID: 1, SortOrder: 1},
		{ID: 10, UserID: 1, SortOrder: 2},
		{ID: 20, UserID: 1, SortOrder: 3},
	})
	require.NoError(t, err)
	err = repo.SaveGoalArrangement(context.Background(), db, arrangement)

	// Then
	require.NoError(t, err)
	goals, err := repo.ListByUserID(context.Background(), db, 1)
	require.NoError(t, err)
	assert.Equal(t, []uint32{30, 10, 20}, []uint32{goals[0].ID, goals[1].ID, goals[2].ID})
	otherGoals, err := repo.ListByUserID(context.Background(), db, 2)
	require.NoError(t, err)
	require.Len(t, otherGoals, 1)
	assert.Equal(t, uint16(1), otherGoals[0].SortOrder)
}

func TestGoalRepository_SaveGoalOrderRejectsMismatchedGoalSet(t *testing.T) {
	// Given
	db := setupGoalRepositoryDB(t)
	_, err := db.Exec(`INSERT INTO goals
		(id, user_id, title, achievement_type_id, achievement_params, attributes, invert_value, invert_percentage, sort_order, created_at)
		VALUES (10, 1, 'first', 1, '{}', '{}', 0, 0, 1, '2026-01-01')`)
	require.NoError(t, err)
	repo := &goalRepository{db: db}
	arrangement, err := entity.NewGoalArrangement(1, []*entity.Goal{{ID: 99, UserID: 1}})
	require.NoError(t, err)

	// When
	err = repo.SaveGoalArrangement(context.Background(), db, arrangement)

	// Then
	assert.ErrorIs(t, err, domainrepo.ErrGoalOrderInconsistent)
}

func TestGoalRepository_GetTargetStatsOPTargetOnly(t *testing.T) {
	// Given
	db := setupGoalRepositoryDB(t)
	repo := &goalRepository{db: db}

	// When
	stats, err := repo.GetTargetStats(context.Background(), db, domainrepo.GoalTargetFilter{
		OPTargetOnly: true,
	})

	// Then
	require.NoError(t, err)
	assert.Equal(t, 2, stats.ChartCount)
	assert.Equal(t, 1, stats.SongCount)
	assert.InDelta(t, 29.5, stats.TotalChartConst, 0.0001)
}

func TestGoalRepository_GetTargetStatsFiltersByNameFolder(t *testing.T) {
	// Given
	db := setupGoalRepositoryDB(t)
	repo := &goalRepository{db: db}
	_, err := db.Exec(`UPDATE songs SET name_folder_id = 1 WHERE id = 2`)
	require.NoError(t, err)

	// When
	stats, err := repo.GetTargetStats(context.Background(), db, domainrepo.GoalTargetFilter{
		NameFolderIDs: []int{1},
	})

	// Then
	require.NoError(t, err)
	assert.Equal(t, 2, stats.ChartCount)
	assert.Equal(t, 0, stats.SongCount)
	assert.InDelta(t, 29.0, stats.TotalChartConst, 0.0001)
}

func TestGoalRepository_GetTargetStatsOPTargetOnlyWithConstFilter(t *testing.T) {
	// Given
	db := setupGoalRepositoryDB(t)
	repo := &goalRepository{db: db}
	maxConst := 14.9

	// When
	stats, err := repo.GetTargetStats(context.Background(), db, domainrepo.GoalTargetFilter{
		ConstMax:     &maxConst,
		OPTargetOnly: true,
	})

	// Then
	require.NoError(t, err)
	assert.Equal(t, 1, stats.ChartCount)
	assert.Equal(t, 0, stats.SongCount)
	assert.InDelta(t, 14.5, stats.TotalChartConst, 0.0001)
}

func TestGoalRepository_GetTargetStatsFiltersChartsByTheoreticalSingleRating(t *testing.T) {
	tests := []struct {
		name                    string
		minRatingHundredths     int64
		expectedChartCount      int
		expectedTotalChartConst float64
	}{
		{name: "18.00では15.8を除外して15.9を含む", minRatingHundredths: 1800, expectedChartCount: 1, expectedTotalChartConst: 15.9},
		{name: "17.45では15.3を含む", minRatingHundredths: 1745, expectedChartCount: 3, expectedTotalChartConst: 47.0},
		{name: "17.46では15.3を除外する", minRatingHundredths: 1746, expectedChartCount: 2, expectedTotalChartConst: 31.7},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			db := setupGoalRepositoryDB(t)
			repo := &goalRepository{db: db}
			seedSongs(t, db, 10, 11, 12, 13)
			_, err := db.Exec(`UPDATE songs SET genre_id = 2, released_at = '2024-01-01' WHERE id BETWEEN 10 AND 13`)
			require.NoError(t, err)
			_, err = db.Exec(`INSERT INTO charts (id, song_id, difficulty_id, const, is_const_unknown) VALUES
				(1001, 10, 4, 15.8, 0),
				(1002, 11, 4, 15.9, 0),
				(1003, 12, 4, 15.3, 0),
				(1004, 13, 4, 16.0, 1)`)
			require.NoError(t, err)

			// When
			stats, err := repo.GetTargetStats(context.Background(), db, domainrepo.GoalTargetFilter{
				GenreIDs:                       []int{2},
				MinTheoreticalRatingHundredths: &tt.minRatingHundredths,
			})

			// Then
			require.NoError(t, err)
			assert.Equal(t, tt.expectedChartCount, stats.ChartCount)
			assert.InDelta(t, tt.expectedTotalChartConst, stats.TotalChartConst, 0.0001)
		})
	}
}
