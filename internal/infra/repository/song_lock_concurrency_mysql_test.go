package repository_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/vo/displayid"
	infrarepo "github.com/chunisupport/chunisupport-api/internal/infra/repository"
	"github.com/chunisupport/chunisupport-api/internal/infra/transaction"
	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// songLockConcurrencySongCount は並行操作で使う楽曲数です。楽曲はすべて同じ曲名フォルダ（既定値）に属します。
const songLockConcurrencySongCount = 10

func setupSongLockConcurrencyMySQL(t *testing.T) *sqlx.DB {
	t.Helper()
	db := mysqltest.NewDatabase(t, "")
	_, err := db.Exec("INSERT INTO users (id, username) VALUES (20, 'songlock')")
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO players (id, user_id, player_name, player_level, official_player_rating, official_overpower, official_overpower_percent, data_collected_at)
		VALUES (1, 20, 'テストプレイヤー', 30, 16.25, 1234.567, 98.75, '2026-11-01 00:00:00')`)
	require.NoError(t, err)
	_, err = db.Exec("UPDATE users SET player_id = 1 WHERE id = 20")
	require.NoError(t, err)
	for id := 1; id <= songLockConcurrencySongCount; id++ {
		_, err = db.Exec("INSERT INTO songs (id, display_id, title, artist, genre_id, official_idx) VALUES (?, ?, ?, '作曲者', 1, ?)", id, songLockDisplayID(id), fmt.Sprintf("楽曲%d", id), fmt.Sprint(id))
		require.NoError(t, err)
		_, err = db.Exec("INSERT INTO charts (song_id, difficulty_id, const) VALUES (?, 4, 14.0)", id)
		require.NoError(t, err)
	}
	return db
}

func songLockDisplayID(id int) string {
	return fmt.Sprintf("%016x", id)
}

func TestSongLockConcurrencyMySQL_同じ曲名フォルダの別楽曲の変更用取得はブロックしない(t *testing.T) {
	// Given: 楽曲1を変更用にロックしたトランザクション
	db := setupSongLockConcurrencyMySQL(t)
	repo := infrarepo.NewSongRepository(db)
	ctx := context.Background()
	holder, err := db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = holder.Rollback() }()
	_, err = repo.FindByDisplayIDForChange(ctx, holder, songLockDisplayID(1))
	require.NoError(t, err)

	// When: 同じ曲名フォルダの楽曲2を別トランザクションで変更用に取得する
	waitCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	other, err := db.BeginTxx(waitCtx, nil)
	require.NoError(t, err)
	defer func() { _ = other.Rollback() }()
	song, err := repo.FindByDisplayIDForChange(waitCtx, other, songLockDisplayID(2))

	// Then: 共有マスタ name_folders の行ロック待ちにならずに取得できる
	require.NoError(t, err)
	require.NotNil(t, song)
	assert.Equal(t, songLockDisplayID(2), song.DisplayID)
}

func TestSongLockConcurrencyMySQL_お気に入り登録と未解禁設定を並行してもデッドロックしない(t *testing.T) {
	// Given
	db := setupSongLockConcurrencyMySQL(t)
	tm := transaction.NewTransactionManager(db)
	userRepo := infrarepo.NewUserRepository(db)
	playerRepo := infrarepo.NewPlayerRepository(db)
	songRepo := infrarepo.NewSongRepository(db)
	friendshipRepo := infrarepo.NewFriendshipRepository()
	resolver := infrarepo.NewPlayerSongIDResolver()
	favoriteUsecase, err := usecase.NewPlayerFavoriteSongUsecase(db, tm, userRepo, playerRepo, songRepo, infrarepo.NewPlayerFavoriteSongRepository(), friendshipRepo, infrarepo.NewPlayerFavoriteSongQueryService(), infrarepo.NewPlayerFavoriteSongLocker(), resolver)
	require.NoError(t, err)
	lockedUsecase, err := usecase.NewPlayerLockedSongUsecase(db, tm, userRepo, playerRepo, infrarepo.NewPlayerRecordRepository(db), infrarepo.NewPlayerDataRepository(db), songRepo, infrarepo.NewPlayerLockedSongRepository(), friendshipRepo, infrarepo.NewPlayerLockedSongQueryService(), resolver)
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	for id := 1; id <= songLockConcurrencySongCount; id++ {
		displayID, err := displayid.NewDisplayID(songLockDisplayID(id))
		require.NoError(t, err)

		// When: 同じ楽曲へのお気に入り登録と未解禁設定を同時に実行する
		favoriteDone, lockedDone := make(chan error, 1), make(chan error, 1)
		go func() { favoriteDone <- favoriteUsecase.Add(ctx, 20, displayID) }()
		go func() {
			lockedDone <- lockedUsecase.Lock(ctx, 20, &usecase.PlayerLockedSongInput{DisplayID: displayID})
		}()

		// Then: どちらもデッドロックで中断されずに成功する
		assert.NoError(t, <-favoriteDone, "お気に入り登録 song_id=%d", id)
		assert.NoError(t, <-lockedDone, "未解禁設定 song_id=%d", id)
	}
}
