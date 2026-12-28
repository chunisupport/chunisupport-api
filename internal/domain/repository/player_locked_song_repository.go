package repository

import (
	"context"
	"errors"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
)

type PlayerLockedSongRepository interface {
	ListByPlayerID(ctx context.Context, exec Executor, playerID int) ([]*entity.PlayerLockedSong, error)
	Create(ctx context.Context, exec Executor, lockedSong *entity.PlayerLockedSong) error
	Delete(ctx context.Context, exec Executor, playerID int, songID int, isUltima bool) error
	BulkCreate(ctx context.Context, exec Executor, lockedSongs []*entity.PlayerLockedSong) error
	BulkDelete(ctx context.Context, exec Executor, playerID int, songIDs []int, isUltimaFlags []bool) error
}

// ErrSongDeletionPlayersChanged は楽曲をロックするまでに未解禁登録が追加されたことを示します。
var ErrSongDeletionPlayersChanged = errors.New("players affected by song deletion changed")

// SongLockedRegistrationRepository は楽曲削除時の未解禁登録を扱います。
type SongLockedRegistrationRepository interface {
	LockPlayersForSongDeletion(ctx context.Context, exec Executor, displayID string) ([]int, error)
	DeleteBySongID(ctx context.Context, exec Executor, songID int, lockedPlayerIDs []int) error
}
