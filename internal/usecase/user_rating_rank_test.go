package usecase

import (
	"context"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/featureflag"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type ratingRankPlayerRepoStub struct {
	repository.PlayerRepository
	playerID int
}

func (s *ratingRankPlayerRepoStub) FindProfileRanks(_ context.Context, _ repository.Executor, playerID int, _ bool) (repository.PlayerProfileRanks, error) {
	s.playerID = playerID
	return repository.PlayerProfileRanks{RatingRank: new(123), OverpowerRank: new(456), TotalUsers: new(8060)}, nil
}

func TestUserUsecase_GetUserRatingRank(t *testing.T) {
	for _, tt := range []struct {
		name       string
		private    bool
		suspicious bool
		playerID   *int
		requester  *entity.User
		wantRank   *int
		wantErr    error
	}{
		{name: "公開プロフィールは未認証でも取得できる", playerID: new(42), wantRank: new(123)},
		{name: "非公開プロフィールは未認証では取得できない", private: true, playerID: new(42), wantErr: ErrUserPrivate},
		{name: "非公開プロフィールは本人が取得できる", private: true, playerID: new(42), requester: &entity.User{ID: 1}, wantRank: new(123)},
		{name: "非公開プロフィールは承認済みフレンドが取得できる", private: true, playerID: new(42), requester: &entity.User{ID: 2}, wantRank: new(123)},
		{name: "非公開プロフィールはフレンド以外が取得できない", private: true, playerID: new(42), requester: &entity.User{ID: 3}, wantErr: ErrUserPrivate},
		{name: "不審フラグ付きの公開プロフィールは第三者に順位を返さない", suspicious: true, playerID: new(42), requester: &entity.User{ID: 2}},
		{name: "不審フラグ付きのプロフィールは本人に参考順位を返す", suspicious: true, playerID: new(42), requester: &entity.User{ID: 1}, wantRank: new(123)},
		{name: "プレイヤー未連携なら順位を取得しない"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			user := testUser(t, 1, "target")
			user.IsPrivate = tt.private
			user.IsSuspicious = tt.suspicious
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

func TestUserUsecase_GetUserRatingRank_全ユーザー数はフラグが有効なときだけ返す(t *testing.T) {
	for _, tt := range []struct {
		name  string
		flags featureflag.Flags
		want  *int
	}{
		{name: "有効", flags: featureflag.New(featureflag.RankTotalUsers), want: new(8060)},
		{name: "無効", flags: featureflag.New()},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			user := testUser(t, 1, "target")
			user.PlayerID = new(42)
			service := &userUsecase{
				userRepo:     &stubUserRepository{user: user},
				playerRepo:   &ratingRankPlayerRepoStub{},
				featureFlags: tt.flags,
			}
			// When
			ranks, err := service.GetUserRatingRank(t.Context(), user.Username.String(), nil)
			// Then
			require.NoError(t, err)
			assert.Equal(t, tt.want, ranks.TotalUsers)
			assert.Equal(t, new(123), ranks.RatingRank)
		})
	}
}
