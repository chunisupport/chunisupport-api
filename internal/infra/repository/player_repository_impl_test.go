package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/friendcodehash"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/friendcodehash/friendcodehashtest"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/masterfingerprint"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/playername/playernametest"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/teamcode/teamcodetest"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type baseExecutor struct{}

func (e *baseExecutor) GetContext(ctx context.Context, dest any, query string, args ...any) error {
	panic("unexpected call to GetContext")
}

func (e *baseExecutor) SelectContext(ctx context.Context, dest any, query string, args ...any) error {
	panic("unexpected call to SelectContext")
}

func (e *baseExecutor) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	panic("unexpected call to ExecContext")
}

func (e *baseExecutor) NamedExecContext(ctx context.Context, query string, arg any) (sql.Result, error) {
	panic("unexpected call to NamedExecContext")
}

func (e *baseExecutor) Rebind(query string) string {
	panic("unexpected call to Rebind")
}

func (e *baseExecutor) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	panic("unexpected call to QueryContext")
}

func (e *baseExecutor) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	panic("unexpected call to QueryRowContext")
}

var _ domainrepo.Executor = (*baseExecutor)(nil)

type noRowsWrappedExecutor struct {
	baseExecutor
}

func (e *noRowsWrappedExecutor) GetContext(ctx context.Context, dest any, query string, args ...any) error {
	return errors.Join(errors.New("wrapped no rows"), sql.ErrNoRows)
}

var _ domainrepo.Executor = (*noRowsWrappedExecutor)(nil)

type rowsAffectedResult struct {
	lastInsertID int64
	rowsAffected int64
}

func (r rowsAffectedResult) LastInsertId() (int64, error) {
	return r.lastInsertID, nil
}

func (r rowsAffectedResult) RowsAffected() (int64, error) {
	return r.rowsAffected, nil
}

type execResultExecutor struct {
	baseExecutor
	result sql.Result
	err    error
}

func (e *execResultExecutor) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	if e.err != nil {
		return nil, e.err
	}
	return e.result, nil
}

var _ domainrepo.Executor = (*execResultExecutor)(nil)

type goalSaveExecutor struct {
	execResultExecutor
	exists int
}

func (e *goalSaveExecutor) GetContext(ctx context.Context, dest any, query string, args ...any) error {
	count, ok := dest.(*int)
	if !ok {
		return errors.New("unexpected destination type")
	}
	*count = e.exists
	return nil
}

func TestFindByUserID_ReturnsNilWhenWrappedNoRows(t *testing.T) {
	repo := &playerRepository{}
	exec := &noRowsWrappedExecutor{}

	player, err := repo.FindByUserID(context.Background(), exec, 10)
	require.NoError(t, err)
	require.Nil(t, player)
}

func TestFindByID_ReturnsErrPlayerNotFoundWhenWrappedNoRows(t *testing.T) {
	repo := &playerRepository{}
	exec := &noRowsWrappedExecutor{}

	player, err := repo.FindByID(context.Background(), exec, 10)
	require.ErrorIs(t, err, domainrepo.ErrPlayerNotFound)
	require.Nil(t, player)
}

func TestAPITokenFindByHashedToken_ReturnsErrAPITokenNotFoundWhenWrappedNoRows(t *testing.T) {
	repo := &apiTokenRepository{}
	exec := &noRowsWrappedExecutor{}

	token, err := repo.FindByHashedToken(context.Background(), exec, "hashed-token")
	require.ErrorIs(t, err, domainrepo.ErrAPITokenNotFound)
	require.Nil(t, token)
}

func TestAPITokenFindByDisplayIDAndUserID_ReturnsErrAPITokenNotFoundWhenWrappedNoRows(t *testing.T) {
	repo := &apiTokenRepository{}
	exec := &noRowsWrappedExecutor{}

	token, err := repo.FindByDisplayIDAndUserID(context.Background(), exec, "0123456789abcdef", 10)
	require.ErrorIs(t, err, domainrepo.ErrAPITokenNotFound)
	require.Nil(t, token)
}

func TestGoalFindByIDAndUserID_ReturnsErrGoalNotFoundWhenWrappedNoRows(t *testing.T) {
	repo := &goalRepository{}
	exec := &noRowsWrappedExecutor{}

	goal, err := repo.FindByIDAndUserID(context.Background(), exec, 1, 1)
	require.ErrorIs(t, err, domainrepo.ErrGoalNotFound)
	require.Nil(t, goal)
}

func TestGoalSave_ReturnsErrGoalNotFoundWhenNoRowsAffected(t *testing.T) {
	repo := &goalRepository{}
	exec := &goalSaveExecutor{result: rowsAffectedResult{rowsAffected: 0}}

	err := repo.Save(context.Background(), exec, &entity.Goal{ID: 1, UserID: 1})
	require.ErrorIs(t, err, domainrepo.ErrGoalNotFound)
}

func TestGoalSave_AllowsIdempotentUpdate(t *testing.T) {
	repo := &goalRepository{}
	exec := &goalSaveExecutor{
		result: rowsAffectedResult{rowsAffected: 0},
		exists: 1,
	}

	err := repo.Save(context.Background(), exec, &entity.Goal{ID: 1, UserID: 1})
	require.NoError(t, err)
}

func TestGoalDelete_ReturnsErrGoalNotFoundWhenNoRowsAffected(t *testing.T) {
	repo := &goalRepository{}
	exec := &execResultExecutor{result: rowsAffectedResult{rowsAffected: 0}}

	err := repo.DeleteByIDAndUserID(context.Background(), exec, 1, 1)
	require.ErrorIs(t, err, domainrepo.ErrGoalNotFound)
}

func TestPlayerRepository_Save_公式指標履歴と現在値を同一トランザクションで保存する(t *testing.T) {
	db := setupTestDB(t)
	seedUsers(t, db, 20)
	now := seedPlayerWithHonors(t, db, 1, false)
	repo := &playerRepository{}
	player, err := repo.FindByID(context.Background(), db, 1)
	require.NoError(t, err)
	require.NoError(t, player.ChangeOfficialMetrics(16.26, 1240.12, 98.76, now.Add(time.Hour)))
	tx, err := db.Beginx()
	require.NoError(t, err)

	require.NoError(t, repo.Save(context.Background(), tx, player))
	var transactionHistoryCount int
	require.NoError(t, tx.Get(&transactionHistoryCount, `SELECT COUNT(*) FROM player_metric_histories WHERE player_id = 1`))
	require.Equal(t, 1, transactionHistoryCount)
	require.NoError(t, tx.Rollback())

	var historyCount int
	require.NoError(t, db.Get(&historyCount, `SELECT COUNT(*) FROM player_metric_histories WHERE player_id = 1`))
	require.Zero(t, historyCount)
	var rating float64
	require.NoError(t, db.Get(&rating, `SELECT official_player_rating FROM players WHERE id = 1`))
	require.Equal(t, 16.25, rating)
}

func TestPlayerRepository_Save_ポゼッションを保存して復元する(t *testing.T) {
	db := setupTestDB(t)
	seedUsers(t, db, 20)
	seedPlayerWithHonors(t, db, 1, false)
	repo := &playerRepository{}
	player, err := repo.FindByID(context.Background(), db, 1)
	require.NoError(t, err)

	player.PossessionID = 5
	require.NoError(t, repo.Save(context.Background(), db, player))

	saved, err := repo.FindByID(context.Background(), db, 1)
	require.NoError(t, err)
	assert.Equal(t, 5, saved.PossessionID)
}

func TestPlayerRepository_Save_所属チームを保存して復元する(t *testing.T) {
	tests := []struct {
		name string
		// Given
		color string
		// Then
		expectTeam  bool
		expectColor *string
	}{
		{name: "所属チームを保存する", color: "green", expectTeam: true, expectColor: new("green")},
		{name: "カラー未取得の所属チームを保存する", color: "", expectTeam: true, expectColor: nil},
		{name: "未所属はNULLとして保存する", expectTeam: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			db := setupTestDB(t)
			seedUsers(t, db, 20)
			seedPlayerWithHonors(t, db, 1, false)
			_, err := db.Exec(`UPDATE players SET team_code = 'ZZZZZZ', team_name = '旧チーム', team_color = 'gold' WHERE id = 1`)
			require.NoError(t, err)
			repo := &playerRepository{}
			player, err := repo.FindByID(context.Background(), db, 1)
			require.NoError(t, err)
			var team *entity.PlayerTeam
			if tt.expectTeam {
				team, err = entity.NewPlayerTeam(teamcodetest.New(t, "AB12CD"), "チーム名", tt.color)
				require.NoError(t, err)
			}
			player.ChangeTeam(team)

			// When
			require.NoError(t, repo.Save(context.Background(), db, player))

			// Then
			byID, err := repo.FindByID(context.Background(), db, 1)
			require.NoError(t, err)
			byUserID, err := repo.FindByUserID(context.Background(), db, 20)
			require.NoError(t, err)
			withHonors, err := repo.FindByIDWithHonors(context.Background(), db, 1)
			require.NoError(t, err)
			for _, saved := range []*entity.Player{byID, byUserID, withHonors.Player} {
				if !tt.expectTeam {
					assert.Nil(t, saved.Team)
					continue
				}
				require.NotNil(t, saved.Team)
				assert.Equal(t, "AB12CD", saved.Team.Code().String())
				assert.Equal(t, "チーム名", saved.Team.Name())
				assert.Equal(t, tt.expectColor, saved.Team.Color())
			}
		})
	}
}

func TestPlayerRepository_Save_新規作成時に所属チームを保存する(t *testing.T) {
	// Given
	db := setupTestDB(t)
	seedUsers(t, db, 30)
	repo := &playerRepository{}
	player := entity.NewPlayer(30, playernametest.New(t, "新規"))
	team, err := entity.NewPlayerTeam(teamcodetest.New(t, "AB12CD"), "チーム名", "green")
	require.NoError(t, err)
	player.ChangeTeam(team)

	// When
	require.NoError(t, repo.Save(context.Background(), db, player))

	// Then
	saved, err := repo.FindByID(context.Background(), db, player.ID)
	require.NoError(t, err)
	assert.Equal(t, team, saved.Team)
}

func TestPlayerRepository_Save_再計算済みフィンガープリントを保存して復元する(t *testing.T) {
	fingerprint := masterfingerprint.Compute([]byte("master"))
	tests := []struct {
		name     string
		expected *masterfingerprint.Fingerprint
	}{
		{name: "記録ありは値を復元する", expected: &fingerprint},
		{name: "記録なしはnilを復元する", expected: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			db := setupTestDB(t)
			seedUsers(t, db, 20)
			seedPlayerWithHonors(t, db, 1, false)
			_, err := db.Exec(`UPDATE players SET recalculated_master_fingerprint = ? WHERE id = 1`, masterfingerprint.Compute([]byte("old")).String())
			require.NoError(t, err)
			repo := &playerRepository{}
			player, err := repo.FindByID(context.Background(), db, 1)
			require.NoError(t, err)
			player.RecalculatedMasterFingerprint = tt.expected

			// When
			require.NoError(t, repo.Save(context.Background(), db, player))

			// Then
			byID, err := repo.FindByID(context.Background(), db, 1)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, byID.RecalculatedMasterFingerprint)
			byUserID, err := repo.FindByUserID(context.Background(), db, 20)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, byUserID.RecalculatedMasterFingerprint)
			withHonors, err := repo.FindByIDWithHonors(context.Background(), db, 1)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, withHonors.Player.RecalculatedMasterFingerprint)
		})
	}
}

func TestPlayerRepository_Save_新規作成時に再計算済みフィンガープリントを保存する(t *testing.T) {
	// Given
	db := setupTestDB(t)
	seedUsers(t, db, 30)
	repo := &playerRepository{}
	player := entity.NewPlayer(30, playernametest.New(t, "新規"))
	fingerprint := masterfingerprint.Compute([]byte("master"))
	player.MarkRecalculated(fingerprint)

	// When
	require.NoError(t, repo.Save(context.Background(), db, player))

	// Then
	saved, err := repo.FindByID(context.Background(), db, player.ID)
	require.NoError(t, err)
	require.NotNil(t, saved.RecalculatedMasterFingerprint)
	assert.Equal(t, fingerprint, *saved.RecalculatedMasterFingerprint)
}

func TestPlayerRepository_Save_フレンドコードハッシュを保存して復元する(t *testing.T) {
	hash := friendcodehashtest.New(t, strings.Repeat("c", 64))
	tests := []struct {
		name     string
		expected *friendcodehash.Hash
	}{
		{name: "記録ありは値を復元する", expected: &hash},
		{name: "記録なしはnilを復元する", expected: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			db := setupTestDB(t)
			seedUsers(t, db, 20)
			seedPlayerWithHonors(t, db, 1, false)
			_, err := db.Exec(`UPDATE players SET friend_code_hash = ? WHERE id = 1`, strings.Repeat("d", 64))
			require.NoError(t, err)
			repo := &playerRepository{}
			player, err := repo.FindByID(context.Background(), db, 1)
			require.NoError(t, err)
			player.FriendCodeHash = tt.expected

			// When
			require.NoError(t, repo.Save(context.Background(), db, player))

			// Then
			byID, err := repo.FindByID(context.Background(), db, 1)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, byID.FriendCodeHash)
			byUserID, err := repo.FindByUserIDForUpdate(context.Background(), db, 20)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, byUserID.FriendCodeHash)
			withHonors, err := repo.FindByIDWithHonors(context.Background(), db, 1)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, withHonors.Player.FriendCodeHash)
		})
	}
}

func TestPlayerRepository_Save_新規作成時にフレンドコードハッシュを保存する(t *testing.T) {
	// Given
	db := setupTestDB(t)
	seedUsers(t, db, 30)
	repo := &playerRepository{}
	player := entity.NewPlayer(30, playernametest.New(t, "新規"))
	hash := friendcodehashtest.New(t, strings.Repeat("e", 64))
	require.NoError(t, player.VerifyOrSetFriendCodeHash(hash))

	// When
	require.NoError(t, repo.Save(context.Background(), db, player))

	// Then
	saved, err := repo.FindByID(context.Background(), db, player.ID)
	require.NoError(t, err)
	require.NotNil(t, saved.FriendCodeHash)
	assert.Equal(t, hash, *saved.FriendCodeHash)
}

func seedPlayerWithHonors(t *testing.T, db *sqlx.DB, playerID int, withHonors bool) time.Time {
	t.Helper()

	now := time.Date(2026, 3, 29, 10, 0, 0, 0, time.UTC)
	_, err := db.Exec(`
		INSERT INTO players (
			id, user_id, player_name, player_level,
			official_player_rating, calculated_player_rating, new_average_rating, best_average_rating,
			class_emblem_id, class_emblem_base_id, possession_id, last_played_at,
			overpower_value, official_overpower, official_overpower_percent, data_collected_at, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, playerID, 20, "テストプレイヤー", 30, 16.25, nil, nil, nil, nil, nil, 1, nil, nil, 1234.57, 98.75, now, now, now)
	require.NoError(t, err)

	if !withHonors {
		return now
	}

	_, err = db.Exec(`
		INSERT INTO honors (id, name, honor_type_id, image_url) VALUES
		(10, '称号B', 4, 'https://example.com/b.png'),
		(11, '称号A', 1, 'https://example.com/a.png'),
		(12, '称号C', 4, NULL)
	`)
	require.NoError(t, err)
	_, err = db.Exec(`
		INSERT INTO player_honors (player_id, honor_id, slot) VALUES
		(?, 10, 2),
		(?, 11, 1),
		(?, 12, 3)
	`, playerID, playerID, playerID)
	require.NoError(t, err)

	return now
}

func TestFindByIDWithHonors_ReturnsPlayerWithSortedHonors(t *testing.T) {
	db := setupTestDB(t)
	repo := &playerRepository{}
	seedUsers(t, db, 20)
	now := seedPlayerWithHonors(t, db, 1, true)

	result, err := repo.FindByIDWithHonors(context.Background(), db, 1)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, result.Player)
	require.Equal(t, 1, result.Player.ID)
	require.Equal(t, "テストプレイヤー", result.Player.Name.String())
	require.Equal(t, 1234.57, result.Player.OfficialOverpower)
	require.NotNil(t, result.Player.DataCollectedAt)
	require.True(t, result.Player.DataCollectedAt.Equal(now))
	require.True(t, result.Player.UpdatedAt.Equal(now))
	require.Len(t, result.Honors, 3)
	require.Equal(t, 1, result.Honors[0].Slot)
	require.Equal(t, "称号A", result.Honors[0].Name)
	require.Equal(t, 2, result.Honors[1].Slot)
	require.Equal(t, "称号B", result.Honors[1].Name)
	require.Equal(t, 3, result.Honors[2].Slot)
	require.Equal(t, "称号C", result.Honors[2].Name)
}

func TestFindByIDWithHonors_ReturnsEmptyHonorsWhenNotAssigned(t *testing.T) {
	db := setupTestDB(t)
	repo := &playerRepository{}
	seedUsers(t, db, 20)
	seedPlayerWithHonors(t, db, 2, false)

	result, err := repo.FindByIDWithHonors(context.Background(), db, 2)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, result.Player)
	require.Empty(t, result.Honors)
}

func TestFindByIDWithHonors_ReturnsNoRowsWhenPlayerMissing(t *testing.T) {
	db := setupTestDB(t)
	repo := &playerRepository{}

	result, err := repo.FindByIDWithHonors(context.Background(), db, 999)
	require.ErrorIs(t, err, domainrepo.ErrPlayerNotFound)
	require.Nil(t, result)
}

func TestPlayerRepository_Save_Aggregate(t *testing.T) {
	for _, insert := range []bool{true, false} {
		name := "更新"
		if insert {
			name = "新規"
		}
		t.Run(name, func(t *testing.T) {
			db := setupTestDB(t)
			seedUsers(t, db, 20)
			seedPlayerWithHonors(t, db, 1, false)
			seedUsers(t, db, 21)
			repo := &playerRepository{}
			ctx := context.Background()
			tx, err := db.Beginx()
			require.NoError(t, err)
			defer tx.Rollback()
			player, err := repo.FindByUserIDForUpdate(ctx, tx, 20)
			require.NoError(t, err)
			require.NotNil(t, player)
			if insert {
				player.ID = 0
				player.UserID = 21
			}
			rating, best, newRating, overpower := 16.5, 16.7, 16.2, 12345.0
			player.CalculatedRating = &rating
			player.BestAverageRating = &best
			player.NewAverageRating = &newRating
			player.OverpowerValue = &overpower
			require.NoError(t, repo.Save(ctx, tx, player))
			saved, err := repo.FindByID(ctx, tx, player.ID)
			require.NoError(t, err)
			assert.Equal(t, player, saved)
		})
	}
}
