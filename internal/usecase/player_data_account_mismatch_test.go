package usecase

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/friendcodehash"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/username/usernametest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

var testAppHMACSecret = []byte("0123456789abcdef0123456789abcdef")

func computeTestFriendCodeHash(t *testing.T, researchPlayerID string) friendcodehash.Hash {
	t.Helper()
	hash, err := friendcodehash.Compute(testAppHMACSecret, researchPlayerID)
	require.NoError(t, err)
	return hash
}

func TestRegister_登録元アカウントの照合(t *testing.T) {
	otherResearchPlayerID := strings.Repeat("fedcba9876543210", 4)
	storedHash := computeTestFriendCodeHash(t, testResearchPlayerID)
	tests := []struct {
		name string
		// Given: 保存済みのハッシュと今回の調査用ID
		storedHash       *friendcodehash.Hash
		researchPlayerID string
		// Then
		wantMismatch bool
		wantHash     *friendcodehash.Hash
	}{
		{name: "未記録なら今回の調査用IDから作ったハッシュを記録する", storedHash: nil, researchPlayerID: testResearchPlayerID, wantHash: &storedHash},
		{name: "記録済みと一致すれば登録する", storedHash: &storedHash, researchPlayerID: testResearchPlayerID, wantHash: &storedHash},
		{name: "記録済みと異なるアカウントの登録は拒否する", storedHash: &storedHash, researchPlayerID: otherResearchPlayerID, wantMismatch: true},
		{name: "調査用IDがなければ照合せず記録を維持する", storedHash: &storedHash, researchPlayerID: "", wantHash: &storedHash},
		{name: "調査用IDの形式が違えば照合せず記録を維持する", storedHash: &storedHash, researchPlayerID: strings.ToUpper(otherResearchPlayerID), wantHash: &storedHash},
		{name: "未記録で調査用IDがなければ記録しない", storedHash: nil, researchPlayerID: "", wantHash: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			fixture := newRegistrationFixture(t)
			fixture.uc.appHMACSecret = testAppHMACSecret
			fixture.player.player.FriendCodeHash = tt.storedHash
			fixture.payload.ResearchPlayerID = tt.researchPlayerID

			// When
			result, err := fixture.uc.Register(context.Background(), fixture.user, fixture.payload, "account-hash")

			// Then
			if tt.wantMismatch {
				assert.ErrorIs(t, err, entity.ErrPlayerAccountMismatch)
				assert.Nil(t, result)
				// 照合は記録の読み書きより前に行い、プレイヤーも登録結果も保存しない。
				assert.Zero(t, fixture.player.saveCalls)
				assert.Zero(t, fixture.records.findByPlayerIDCalls)
				assert.Zero(t, fixture.data.saveCalls)
				assert.Equal(t, storedHash, *fixture.player.player.FriendCodeHash)
				return
			}
			require.NoError(t, err)
			require.Equal(t, 1, fixture.player.saveCalls)
			assert.Equal(t, tt.wantHash, fixture.player.player.FriendCodeHash)
		})
	}
}

func TestPreparePlayer_新規プレイヤーにフレンドコードハッシュを記録して保存する(t *testing.T) {
	// Given
	playerRepo := &stubPlayerRepositoryForPlayerData{}
	userRepo := new(MockUserRepository)
	uc := &playerDataUsecase{playerRepo: playerRepo, userRepo: userRepo}
	user := &entity.User{ID: 1, Username: usernametest.New(t, "playerdatatest")}
	userRepo.On("Save", mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()
	hash := computeTestFriendCodeHash(t, testResearchPlayerID)

	// When
	_, _, err := uc.preparePlayer(context.Background(), nil, user, nil, &PlayerDataSummaryInput{
		Name: "新規", Level: 1, OfficialRating: 17.25, OfficialOverpower: 12345.67, FriendCodeHash: &hash,
	}, time.Date(2026, 8, 7, 11, 0, 0, 0, time.UTC))

	// Then
	require.NoError(t, err)
	require.NotNil(t, playerRepo.savedPlayer.FriendCodeHash)
	assert.Equal(t, hash, *playerRepo.savedPlayer.FriendCodeHash)
}
