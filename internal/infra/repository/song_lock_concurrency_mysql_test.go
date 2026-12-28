package repository_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/displayid"
	"github.com/chunisupport/chunisupport-api/internal/infra/masterdata"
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

// pausedFavoriteSongLocker はお気に入り登録がプレイヤー行をロックした直後で一時停止し、
// 未解禁設定と確実にロック取得箇所で重なる状況を作ります。
type pausedFavoriteSongLocker struct {
	usecase.PlayerFavoriteSongLocker
	locked  chan struct{}
	release chan struct{}
}

func (l *pausedFavoriteSongLocker) LockPlayer(ctx context.Context, exec domainrepo.Executor, playerID int) error {
	if err := l.PlayerFavoriteSongLocker.LockPlayer(ctx, exec, playerID); err != nil {
		return err
	}
	close(l.locked)
	select {
	case <-l.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestSongLockConcurrencyMySQL_お気に入り登録と未解禁設定を並行してもデッドロックしない(t *testing.T) {
	// Given
	db := setupSongLockConcurrencyMySQL(t)
	tm := transaction.NewTransactionManager(db)
	userRepo := infrarepo.NewUserRepository(db)
	playerRepo := infrarepo.NewPlayerRepository()
	songRepo := infrarepo.NewSongRepository(db)
	friendshipRepo := infrarepo.NewFriendshipRepository()
	resolver := infrarepo.NewPlayerSongIDResolver()
	locker := &pausedFavoriteSongLocker{PlayerFavoriteSongLocker: infrarepo.NewPlayerFavoriteSongLocker(), locked: make(chan struct{}), release: make(chan struct{})}
	favoriteUsecase, err := usecase.NewPlayerFavoriteSongUsecase(db, tm, userRepo, playerRepo, songRepo, infrarepo.NewPlayerFavoriteSongRepository(), friendshipRepo, infrarepo.NewPlayerFavoriteSongQueryService(), locker, resolver)
	require.NoError(t, err)
	masters, err := masterdata.Preload(context.Background(), db)
	require.NoError(t, err)
	lockedUsecase, err := usecase.NewPlayerLockedSongUsecase(db, tm, userRepo, playerRepo, infrarepo.NewPlayerRecordRepository(db, masters), infrarepo.NewPlayerDataRepository(db), songRepo, infrarepo.NewPlayerLockedSongRepository(), friendshipRepo, infrarepo.NewPlayerLockedSongQueryService(), resolver)
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	displayID, err := displayid.NewDisplayID(songLockDisplayID(1))
	require.NoError(t, err)

	// When: お気に入り登録がプレイヤー行を保持している間に、同じ楽曲の未解禁設定を開始する
	favoriteDone, lockedDone := make(chan error, 1), make(chan error, 1)
	go func() { favoriteDone <- favoriteUsecase.Add(ctx, 20, displayID) }()
	select {
	case <-locker.locked:
	case err := <-favoriteDone:
		require.NoError(t, err)
		require.FailNow(t, "お気に入り登録がプレイヤー行のロック前に終了しました")
	case <-ctx.Done():
		require.NoError(t, ctx.Err())
	}
	go func() {
		lockedDone <- lockedUsecase.Lock(ctx, 20, &usecase.PlayerLockedSongInput{DisplayID: displayID})
	}()
	// 未解禁設定がプレイヤー行のロック待ちに入ったことを確認してから、お気に入り登録を再開する
	require.Eventually(t, func() bool {
		var count int
		err := db.GetContext(ctx, &count, `SELECT COUNT(*) FROM performance_schema.data_lock_waits w
			INNER JOIN performance_schema.data_locks l ON l.ENGINE_LOCK_ID = w.REQUESTING_ENGINE_LOCK_ID AND l.ENGINE = w.ENGINE
			WHERE l.OBJECT_SCHEMA = DATABASE() AND l.OBJECT_NAME = 'players'`)
		return err == nil && count > 0
	}, 5*time.Second, 10*time.Millisecond, "未解禁設定のプレイヤー行ロック待ちを確認できません")
	close(locker.release)

	// Then: どちらもデッドロックで中断されずに成功する
	assert.NoError(t, <-favoriteDone, "お気に入り登録")
	assert.NoError(t, <-lockedDone, "未解禁設定")
}

func TestSongLockConcurrencyMySQL_楽曲削除は未解禁のプレイヤーを先にロックする(t *testing.T) {
	db := setupSongLockConcurrencyMySQL(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	_, err := db.ExecContext(ctx, "INSERT INTO player_locked_songs (player_id, song_id, is_ultima) VALUES (1, 1, FALSE)")
	require.NoError(t, err)

	tm := transaction.NewTransactionManager(db)
	songRepo := infrarepo.NewSongRepository(db)
	songUsecase := usecase.NewSongUsecaseWithCascadeDelete(songRepo, nil, tm, db,
		infrarepo.NewPlayerFavoriteSongRepository(), infrarepo.NewPlayerLockedSongRepository(), nil)

	playerUpdate, err := db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = playerUpdate.Rollback() }()
	_, err = infrarepo.NewPlayerRepository().FindByIDForUpdate(ctx, playerUpdate, 1)
	require.NoError(t, err)

	done := make(chan error, 1)
	go func() { done <- songUsecase.DeleteSong(ctx, songLockDisplayID(1)) }()
	require.Eventually(t, func() bool {
		var count int
		err := db.GetContext(ctx, &count, `SELECT COUNT(*) FROM performance_schema.data_lock_waits w
			INNER JOIN performance_schema.data_locks l ON l.ENGINE_LOCK_ID = w.REQUESTING_ENGINE_LOCK_ID AND l.ENGINE = w.ENGINE
			WHERE l.OBJECT_SCHEMA = DATABASE() AND l.OBJECT_NAME = 'players'`)
		return err == nil && count > 0
	}, 5*time.Second, 10*time.Millisecond)

	_, err = songRepo.FindByDisplayIDForChange(ctx, playerUpdate, songLockDisplayID(1))
	require.NoError(t, err)
	require.NoError(t, playerUpdate.Commit())
	require.NoError(t, <-done)

	var registrations int
	require.NoError(t, db.GetContext(ctx, &registrations, "SELECT COUNT(*) FROM player_locked_songs WHERE song_id = 1"))
	assert.Zero(t, registrations)
}
