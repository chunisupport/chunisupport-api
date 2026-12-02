package usecase

import (
	"context"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/stretchr/testify/assert"
)

type ratingRankPlayerRepoStub struct {
	repository.PlayerRepository
	playerID int
}

func (s *ratingRankPlayerRepoStub) FindProfileRanks(_ context.Context, _ repository.Executor, playerID int) (repository.PlayerProfileRanks, error) {
	s.playerID = playerID
	return repository.PlayerProfileRanks{RatingRank: new(123), OverpowerRank: new(456)}, nil
}

func TestUserUsecase_GetUserRatingRank(t *testing.T) {
	for _, tt := range []struct {
		name      string
		private   bool
		playerID  *int
		requester *entity.User
		wantRank  *int
		wantErr   error
	}{
		{name: "公開プロフィールは未認証でも取得できる", playerID: new(42), wantRank: new(123)},
		{name: "非公開プロフィールは未認証では取得できない", private: true, playerID: new(42), wantErr: ErrUserPrivate},
		{name: "非公開プロフィールは本人が取得できる", private: true, playerID: new(42), requester: &entity.User{ID: 1}, wantRank: new(123)},
		{name: "非公開プロフィールは承認済みフレンドが取得できる", private: true, playerID: new(42), requester: &entity.User{ID: 2}, wantRank: new(123)},
		{name: "非公開プロフィールはフレンド以外が取得できない", private: true, playerID: new(42), requester: &entity.User{ID: 3}, wantErr: ErrUserPrivate},
		{name: "プレイヤー未連携なら順位を取得しない"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			user := testUser(t, 1, "target")
			user.IsPrivate = tt.private
			user.PlayerID = tt.playerID
			players := &ratingRankPlayerRepoStub{}
			service := &userUsecase{
				userRepo:       &stubUserRepository{user: user},
				playerRepo:     players,
				friendshipRepo: &stubFriendshipRepo{exists: map[[2]int]bool{{2, 1}: true}},
			}

			ranks, err := service.GetUserRatingRank(t.Context(), user.Username.String(), tt.requester)

			assert.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantRank, ranks.RatingRank)
			if tt.wantRank != nil {
				assert.Equal(t, 42, players.playerID)
				assert.Equal(t, new(456), ranks.OverpowerRank)
			} else {
				assert.Zero(t, players.playerID)
				assert.Nil(t, ranks.OverpowerRank)
			}
		})
	}
}
