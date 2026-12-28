package repository

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/jmoiron/sqlx"
)

var (
	_ domainrepo.PlayerLockedSongRepository       = (*PlayerLockedSongRepository)(nil)
	_ domainrepo.SongLockedRegistrationRepository = (*PlayerLockedSongRepository)(nil)
	_ usecase.PlayerLockedSongQueryService        = (*PlayerLockedSongQueryService)(nil)
	_ usecase.PlayerSongIDResolver                = (*PlayerSongIDResolver)(nil)
)

type PlayerLockedSongRepository struct{}

func NewPlayerLockedSongRepository() *PlayerLockedSongRepository {
	return &PlayerLockedSongRepository{}
}

type PlayerLockedSongQueryService struct{}

func NewPlayerLockedSongQueryService() *PlayerLockedSongQueryService {
	return &PlayerLockedSongQueryService{}
}

type PlayerSongIDResolver struct{}

func NewPlayerSongIDResolver() *PlayerSongIDResolver {
	return &PlayerSongIDResolver{}
}

type playerLockedSongRow struct {
	PlayerID int  `db:"player_id"`
	SongID   int  `db:"song_id"`
	IsUltima bool `db:"is_ultima"`
}

func (r *PlayerLockedSongRepository) ListByPlayerID(ctx context.Context, exec domainrepo.Executor, playerID int) ([]*entity.PlayerLockedSong, error) {
	const q = `SELECT player_id, song_id, is_ultima FROM player_locked_songs WHERE player_id = ? ORDER BY song_id ASC, is_ultima ASC`
	var rows []playerLockedSongRow
	if err := exec.SelectContext(ctx, &rows, q, playerID); err != nil {
		return nil, wrapPlayerLockedSongRepositoryError("list by player id", err)
	}
	res := make([]*entity.PlayerLockedSong, 0, len(rows))
	for _, row := range rows {
		lockedSong, err := entity.NewPlayerLockedSong(row.PlayerID, row.SongID, row.IsUltima)
		if err != nil {
			return nil, wrapPlayerLockedSongRepositoryError("list by player id", err)
		}
		res = append(res, lockedSong)
	}
	return res, nil
}

func (r *PlayerLockedSongRepository) Create(ctx context.Context, exec domainrepo.Executor, lockedSong *entity.PlayerLockedSong) error {
	if err := lockedSong.Validate(); err != nil {
		return err
	}
	const q = `INSERT INTO player_locked_songs (player_id, song_id, is_ultima) VALUES (?, ?, ?)`
	_, err := exec.ExecContext(ctx, q, lockedSong.PlayerID, lockedSong.SongID, lockedSong.IsUltima)
	if err != nil && !isMySQLDuplicateEntryForKey(err, "PRIMARY") {
		return wrapPlayerLockedSongRepositoryError("create", err)
	}
	return nil
}

func (r *PlayerLockedSongRepository) Delete(ctx context.Context, exec domainrepo.Executor, playerID int, songID int, isUltima bool) error {
	const q = `DELETE FROM player_locked_songs WHERE player_id = ? AND song_id = ? AND is_ultima = ?`
	_, err := exec.ExecContext(ctx, q, playerID, songID, isUltima)
	return wrapPlayerLockedSongRepositoryError("delete", err)
}

// LockPlayersForSongDeletion は未解禁曲の変更と同じロック順を守るため、楽曲より先にプレイヤー行をロックします。
func (r *PlayerLockedSongRepository) LockPlayersForSongDeletion(ctx context.Context, exec domainrepo.Executor, displayID string) ([]int, error) {
	const selectQuery = `
		SELECT DISTINCT l.player_id
		FROM songs s JOIN player_locked_songs l ON l.song_id = s.id
		WHERE s.display_id = ? AND s.is_worldsend = 0
		ORDER BY l.player_id`
	var playerIDs []int
	if err := exec.SelectContext(ctx, &playerIDs, selectQuery, displayID); err != nil {
		return nil, wrapPlayerLockedSongRepositoryError("list players before song deletion", err)
	}
	var lockedIDs []int
	for chunk := range slices.Chunk(playerIDs, info.BulkInsertChunkSize) {
		query, args, err := sqlx.In("SELECT id FROM players FORCE INDEX (PRIMARY) WHERE id IN (?) ORDER BY id FOR UPDATE", chunk)
		if err != nil {
			return nil, wrapPlayerLockedSongRepositoryError("build player lock query", err)
		}
		var lockedChunk []int
		if err := exec.SelectContext(ctx, &lockedChunk, query, args...); err != nil {
			return nil, wrapPlayerLockedSongRepositoryError("lock players before song deletion", err)
		}
		lockedIDs = append(lockedIDs, lockedChunk...)
	}
	return lockedIDs, nil
}

// DeleteBySongID は楽曲のロック後に未解禁登録を再確認します。
// 先行トランザクションによる新規登録を見逃すと、楽曲の後でプレイヤーをロックしてしまうため、取得順を守れるようやり直します。
func (r *PlayerLockedSongRepository) DeleteBySongID(ctx context.Context, exec domainrepo.Executor, songID int, lockedPlayerIDs []int) error {
	const query = `SELECT player_id FROM player_locked_songs WHERE song_id = ? ORDER BY player_id FOR UPDATE`
	var playerIDs []int
	if err := exec.SelectContext(ctx, &playerIDs, query, songID); err != nil {
		return wrapPlayerLockedSongRepositoryError("verify player locks for song deletion", err)
	}
	playerIDs = slices.Compact(playerIDs)
	for _, id := range playerIDs {
		if _, locked := slices.BinarySearch(lockedPlayerIDs, id); !locked {
			return domainrepo.ErrSongDeletionPlayersChanged
		}
	}
	return deleteSongLockedRegistrations(ctx, exec, songID, playerIDs)
}

func deleteSongLockedRegistrations(ctx context.Context, exec domainrepo.Executor, songID int, playerIDs []int) error {
	// 再計算済みの記録を消しておかないと、削除後に楽曲が復活してフィンガープリントが元に戻った際に再計算が漏れます。
	for chunk := range slices.Chunk(playerIDs, info.BulkInsertChunkSize) {
		query, args, err := sqlx.In("UPDATE players SET recalculated_master_fingerprint = NULL WHERE id IN (?)", chunk)
		if err != nil {
			return wrapPlayerLockedSongRepositoryError("build player recalculation invalidation query", err)
		}
		if _, err := exec.ExecContext(ctx, query, args...); err != nil {
			return wrapPlayerLockedSongRepositoryError("invalidate recalculation by song id", err)
		}
	}
	const query = `DELETE FROM player_locked_songs WHERE song_id = ?`
	_, err := exec.ExecContext(ctx, query, songID)
	return wrapPlayerLockedSongRepositoryError("delete by song id", err)
}

func (r *PlayerLockedSongRepository) BulkCreate(ctx context.Context, exec domainrepo.Executor, lockedSongs []*entity.PlayerLockedSong) error {
	if len(lockedSongs) == 0 {
		return nil
	}
	for _, lockedSong := range lockedSongs {
		if err := lockedSong.Validate(); err != nil {
			return err
		}
	}
	const baseQuery = `INSERT INTO player_locked_songs (player_id, song_id, is_ultima) VALUES `
	const valueClause = `(?, ?, ?)`
	var query strings.Builder
	query.WriteString(baseQuery)
	args := make([]any, 0, len(lockedSongs)*3)
	for i, lockedSong := range lockedSongs {
		if i > 0 {
			query.WriteString(", ")
		}
		query.WriteString(valueClause)
		args = append(args, lockedSong.PlayerID, lockedSong.SongID, lockedSong.IsUltima)
	}
	query.WriteString(` ON DUPLICATE KEY UPDATE player_id = player_id`)
	_, err := exec.ExecContext(ctx, query.String(), args...)
	if err != nil {
		return wrapPlayerLockedSongRepositoryError("bulk create", err)
	}
	return nil
}

func (r *PlayerLockedSongRepository) BulkDelete(ctx context.Context, exec domainrepo.Executor, playerID int, songIDs []int, isUltimaFlags []bool) error {
	if len(songIDs) == 0 {
		return nil
	}
	if len(songIDs) != len(isUltimaFlags) {
		return wrapPlayerLockedSongRepositoryError("bulk delete", fmt.Errorf("songIDs and isUltimaFlags length mismatch"))
	}
	const baseQuery = "DELETE FROM player_locked_songs WHERE player_id = ? AND (song_id, is_ultima) IN ("
	var query strings.Builder
	query.WriteString(baseQuery)
	args := []any{playerID}
	for i := range songIDs {
		if i > 0 {
			query.WriteString(", ")
		}
		query.WriteString("(?, ?)")
		args = append(args, songIDs[i], isUltimaFlags[i])
	}
	query.WriteString(")")
	_, err := exec.ExecContext(ctx, query.String(), args...)
	return wrapPlayerLockedSongRepositoryError("bulk delete", err)
}

func wrapPlayerLockedSongRepositoryError(operation string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: %s: %w", domainrepo.ErrRepositoryOperationFailed, operation, err)
}
