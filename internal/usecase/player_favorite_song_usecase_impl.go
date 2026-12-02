package usecase

import (
	"context"
	"errors"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/displayid"
	"github.com/chunisupport/chunisupport-api/internal/info"
)

var (
	errPlayerFavoriteSongNilDB = errors.New("database executor is nil")
	errPlayerFavoriteSongNilTM = errors.New("transaction manager is nil")
)

type playerFavoriteSongUsecase struct {
	db             repository.Executor
	tm             TransactionManager
	userRepo       repository.UserRepository
	playerRepo     repository.PlayerRepository
	songRepo       repository.SongRepository
	favoriteRepo   repository.PlayerFavoriteSongRepository
	friendshipRepo repository.FriendshipRepository
	queryService   PlayerFavoriteSongQueryService
	locker         PlayerFavoriteSongLocker
	resolver       PlayerSongIDResolver
}

// NewPlayerFavoriteSongUsecase はお気に入り楽曲ユースケースを生成します。
// friendshipRepo は非公開ユーザーをフレンドが閲覧する際の認可に使うため必須です。
func NewPlayerFavoriteSongUsecase(
	db repository.Executor,
	tm TransactionManager,
	userRepo repository.UserRepository,
	playerRepo repository.PlayerRepository,
	songRepo repository.SongRepository,
	favoriteRepo repository.PlayerFavoriteSongRepository,
	friendshipRepo repository.FriendshipRepository,
	queryService PlayerFavoriteSongQueryService,
	locker PlayerFavoriteSongLocker,
	resolver PlayerSongIDResolver,
) (PlayerFavoriteSongUsecase, error) {
	if db == nil {
		return nil, errPlayerFavoriteSongNilDB
	}
	if tm == nil {
		return nil, errPlayerFavoriteSongNilTM
	}
	if friendshipRepo == nil {
		return nil, errNilFriendshipRepository
	}
	return &playerFavoriteSongUsecase{
		db:             db,
		tm:             tm,
		userRepo:       userRepo,
		playerRepo:     playerRepo,
		songRepo:       songRepo,
		favoriteRepo:   favoriteRepo,
		friendshipRepo: friendshipRepo,
		queryService:   queryService,
		locker:         locker,
		resolver:       resolver,
	}, nil
}

func (u *playerFavoriteSongUsecase) List(ctx context.Context, username string, requester *entity.User) ([]*PlayerFavoriteSongOutput, error) {
	user, err := getAccessibleUser(ctx, u.db, u.userRepo, u.friendshipRepo, username, requester)
	if err != nil {
		return nil, err
	}
	player, err := u.playerRepo.FindByUserID(ctx, u.db, user.ID)
	if err != nil {
		return nil, err
	}
	if player == nil {
		return nil, ErrPlayerNotLinked
	}
	rows, err := u.queryService.ListWithSongDetailsByPlayerID(ctx, u.db, player.ID)
	if err != nil {
		return nil, err
	}
	items := make([]*PlayerFavoriteSongOutput, 0, len(rows))
	for _, row := range rows {
		items = append(items, &PlayerFavoriteSongOutput{
			DisplayID:   row.DisplayID,
			Title:       row.Title,
			Jacket:      row.Jacket,
			FavoritedAt: row.FavoritedAt,
		})
	}
	return items, nil
}

func (u *playerFavoriteSongUsecase) Add(ctx context.Context, userID int, displayID displayid.DisplayID) error {
	player, err := u.playerRepo.FindByUserID(ctx, u.db, userID)
	if err != nil {
		return err
	}
	if player == nil {
		return ErrPlayerNotLinked
	}

	// 未解禁曲設定と同じ players → songs の順でロックし、ロック順の逆転によるデッドロックを避ける。
	// 楽曲もロックするのは、論理削除とすれ違って削除済み楽曲のお気に入りが残るのを防ぐため。
	return u.tm.Transactional(ctx, func(tx repository.Executor) error {
		if err := u.locker.LockPlayer(ctx, tx, player.ID); err != nil {
			return err
		}
		song, err := u.songRepo.FindByDisplayIDForChange(ctx, tx, displayID.String())
		if err != nil {
			return err
		}
		if song == nil || song.IsDeleted || song.IsWorldsend {
			return repository.ErrSongNotFound
		}
		exists, err := u.favoriteRepo.Exists(ctx, tx, player.ID, song.ID)
		if err != nil {
			return err
		}
		if exists {
			return nil
		}
		count, err := u.favoriteRepo.CountByPlayerID(ctx, tx, player.ID)
		if err != nil {
			return err
		}
		if count >= info.PlayerFavoriteSongMaxCount {
			return ErrPlayerFavoriteSongLimitExceeded
		}
		favorite, err := entity.NewPlayerFavoriteSong(player.ID, song.ID)
		if err != nil {
			return err
		}
		return u.favoriteRepo.Save(ctx, tx, favorite)
	})
}

func (u *playerFavoriteSongUsecase) Remove(ctx context.Context, userID int, displayID displayid.DisplayID) error {
	player, err := u.playerRepo.FindByUserID(ctx, u.db, userID)
	if err != nil {
		return err
	}
	if player == nil {
		return ErrPlayerNotLinked
	}
	songID, err := u.resolver.ResolveSongIDByDisplayID(ctx, u.db, displayID.String())
	if err != nil {
		return err
	}
	if songID == nil {
		return nil
	}
	return u.favoriteRepo.Delete(ctx, u.db, player.ID, *songID)
}
