package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainmasterdata "github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/master"
	"github.com/chunisupport/chunisupport-api/internal/info"
	api_internal "github.com/chunisupport/chunisupport-api/internal/usecase/playerdataresult"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubTemporaryPlayerDataRepository struct {
	createErr    error
	claimErr     error
	deleteErr    error
	found        *entity.TemporaryPlayerData
	claimed      bool
	claimedToken string
}

func (s *stubTemporaryPlayerDataRepository) Create(_ context.Context, _ domainrepo.Executor, data *entity.TemporaryPlayerData) error {
	if s.createErr != nil {
		return s.createErr
	}
	s.found = data
	return nil
}

func (s *stubTemporaryPlayerDataRepository) Claim(_ context.Context, _ domainrepo.Executor, token string) (*entity.TemporaryPlayerData, error) {
	if s.claimErr != nil {
		return nil, s.claimErr
	}
	if s.found == nil {
		return nil, domainrepo.ErrTemporaryPlayerDataNotFound
	}
	if s.claimed {
		return nil, domainrepo.ErrTemporaryPlayerDataInUse
	}
	s.claimed = true
	s.claimedToken = token
	copyData := *s.found
	copyData.Payload = append([]byte(nil), s.found.Payload...)
	return &copyData, nil
}

// Release は実リポジトリと同様にキャンセル済みcontextでは解放しません。
func (s *stubTemporaryPlayerDataRepository) Release(ctx context.Context, _ domainrepo.Executor, _ string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.found == nil {
		return domainrepo.ErrTemporaryPlayerDataNotFound
	}
	s.claimed = false
	return nil
}

func (s *stubTemporaryPlayerDataRepository) Delete(_ context.Context, _ domainrepo.Executor, _ string) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}
	if s.found == nil {
		return domainrepo.ErrTemporaryPlayerDataNotFound
	}
	s.found = nil
	s.claimed = false
	return nil
}

type stubPlayerDataUsecase struct {
	registerFn func(ctx context.Context, user *entity.User, payload *PlayerDataPayload, hash string) (*api_internal.PlayerDataResult, error)
}

func (s *stubPlayerDataUsecase) Register(ctx context.Context, user *entity.User, payload *PlayerDataPayload, hash string) (*api_internal.PlayerDataResult, error) {
	if s.registerFn != nil {
		return s.registerFn(ctx, user, payload, hash)
	}
	return &api_internal.PlayerDataResult{PlayerID: 1}, nil
}

func (s *stubPlayerDataUsecase) GetLatestUpdate(_ context.Context, _ *entity.User) (json.RawMessage, error) {
	return nil, ErrPlayerLatestUpdateNotFound
}

func (s *stubPlayerDataUsecase) GetRecentUpdates(_ context.Context, _ *entity.User) ([]json.RawMessage, error) {
	return nil, nil
}

func (s *stubPlayerDataUsecase) Delete(_ context.Context, _ *entity.User) error { return nil }

// decodeTestTemporaryPayload は保存形式の詳細に依存せずユースケースを検証するためのデコーダです。
func decodeTestTemporaryPayload(_ context.Context, stored []byte) (*PlayerDataPayload, error) {
	var payload PlayerDataPayload
	if err := json.Unmarshal(stored, &payload); err != nil {
		return nil, err
	}
	return &payload, nil
}

func TestTemporaryPlayerDataUsecase_Create(t *testing.T) {
	repo := &stubTemporaryPlayerDataRepository{}
	uc := NewTemporaryPlayerDataUsecase(nil, repo, &stubPlayerDataUsecase{}, nil, 5*time.Minute, decodeTestTemporaryPayload)

	result, err := uc.Create(context.Background(), CreateTemporaryPlayerDataInput{
		IPAddress: "127.0.0.1",
		Payload:   []byte(`{"name":"TEST"}`),
		BodyHash:  "hash",
	})

	require.NoError(t, err)
	require.NotNil(t, result)
	assert.NotEmpty(t, result.UploadToken)
	assert.WithinDuration(t, time.Now().UTC().Add(5*time.Minute), result.ExpiresAt, 3*time.Second)
}

func TestTemporaryPlayerDataUsecase_Create_PerIP上限超過(t *testing.T) {
	repo := &stubTemporaryPlayerDataRepository{createErr: domainrepo.ErrTemporaryPlayerDataPerIPLimitExceeded}
	uc := NewTemporaryPlayerDataUsecase(nil, repo, &stubPlayerDataUsecase{}, nil, 5*time.Minute, decodeTestTemporaryPayload)

	_, err := uc.Create(context.Background(), CreateTemporaryPlayerDataInput{IPAddress: "127.0.0.1", Payload: []byte("{}")})

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrTempDataPerIPLimitExceeded)
}

func TestTemporaryPlayerDataUsecase_Create_壊れたJSONでも一時保存できる(t *testing.T) {
	repo := &stubTemporaryPlayerDataRepository{}
	uc := NewTemporaryPlayerDataUsecase(nil, repo, &stubPlayerDataUsecase{}, nil, 5*time.Minute, decodeTestTemporaryPayload)

	result, err := uc.Create(context.Background(), CreateTemporaryPlayerDataInput{
		IPAddress: "127.0.0.1",
		Payload:   []byte(`{"name":"TEST"`),
	})

	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, repo.found)
	assert.Equal(t, []byte(`{"name":"TEST"`), repo.found.Payload)
}

func TestTemporaryPlayerDataUsecase_Commit_登録後に消費される(t *testing.T) {
	repo := &stubTemporaryPlayerDataRepository{found: &entity.TemporaryPlayerData{Token: "token-1", Payload: []byte(`{"name":"TEST"}`), BodyHash: "hash"}}
	uc := NewTemporaryPlayerDataUsecase(nil, repo, &stubPlayerDataUsecase{}, nil, 5*time.Minute, decodeTestTemporaryPayload)

	result, err := uc.Commit(context.Background(), CommitTemporaryPlayerDataInput{
		User:        &entity.User{ID: 10},
		UploadToken: "token-1",
	})

	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, "token-1", repo.claimedToken)
	assert.Nil(t, repo.found)
}

func TestTemporaryPlayerDataUsecase_Commit_DB失敗時は同じトークンで再試行できる(t *testing.T) {
	// Given
	repo := &stubTemporaryPlayerDataRepository{found: &entity.TemporaryPlayerData{Token: "token-1", Payload: []byte(`{"name":"TEST"}`)}}
	expectedErr := errors.New("db error")
	registerCalls := 0
	uc := NewTemporaryPlayerDataUsecase(nil, repo, &stubPlayerDataUsecase{registerFn: func(_ context.Context, _ *entity.User, _ *PlayerDataPayload, _ string) (*api_internal.PlayerDataResult, error) {
		registerCalls++
		if registerCalls == 1 {
			return nil, expectedErr
		}
		return &api_internal.PlayerDataResult{PlayerID: 10}, nil
	}}, nil, 5*time.Minute, decodeTestTemporaryPayload)
	input := CommitTemporaryPlayerDataInput{User: &entity.User{ID: 10}, UploadToken: "token-1"}

	// When
	_, firstErr := uc.Commit(context.Background(), input)
	result, retryErr := uc.Commit(context.Background(), input)

	// Then
	require.Error(t, firstErr)
	assert.ErrorIs(t, firstErr, expectedErr)
	require.NoError(t, retryErr)
	require.NotNil(t, result)
	assert.Equal(t, 2, registerCalls)
	assert.Nil(t, repo.found)
}

func TestTemporaryPlayerDataUsecase_Commit_クライアント切断時もトークンを解放する(t *testing.T) {
	// Given
	repo := &stubTemporaryPlayerDataRepository{found: &entity.TemporaryPlayerData{Token: "token-1", Payload: []byte(`{"name":"TEST"}`)}}
	ctx, cancel := context.WithCancel(context.Background())
	uc := NewTemporaryPlayerDataUsecase(nil, repo, &stubPlayerDataUsecase{registerFn: func(ctx context.Context, _ *entity.User, _ *PlayerDataPayload, _ string) (*api_internal.PlayerDataResult, error) {
		cancel()
		return nil, ctx.Err()
	}}, nil, 5*time.Minute, decodeTestTemporaryPayload)

	// When
	_, err := uc.Commit(ctx, CommitTemporaryPlayerDataInput{User: &entity.User{ID: 10}, UploadToken: "token-1"})

	// Then
	require.Error(t, err)
	assert.ErrorIs(t, err, context.Canceled)
	assert.False(t, repo.claimed)
	assert.NotNil(t, repo.found)
}

func TestTemporaryPlayerDataUsecase_Commit_処理中のトークンは競合エラーになる(t *testing.T) {
	// Given
	repo := &stubTemporaryPlayerDataRepository{claimErr: domainrepo.ErrTemporaryPlayerDataInUse}
	uc := NewTemporaryPlayerDataUsecase(nil, repo, &stubPlayerDataUsecase{}, nil, 5*time.Minute, decodeTestTemporaryPayload)

	// When
	_, err := uc.Commit(context.Background(), CommitTemporaryPlayerDataInput{User: &entity.User{ID: 1}, UploadToken: "token-1"})

	// Then
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrTemporaryPlayerDataInProgress)
}

func TestTemporaryPlayerDataUsecase_Commit_NotFound(t *testing.T) {
	repo := &stubTemporaryPlayerDataRepository{claimErr: domainrepo.ErrTemporaryPlayerDataNotFound}
	uc := NewTemporaryPlayerDataUsecase(nil, repo, &stubPlayerDataUsecase{}, nil, 5*time.Minute, decodeTestTemporaryPayload)

	_, err := uc.Commit(context.Background(), CommitTemporaryPlayerDataInput{User: &entity.User{ID: 1}, UploadToken: "x"})

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrTemporaryPlayerDataNotFound)
}

func TestTemporaryPlayerDataUsecase_Commit_壊れたJSONはBadRequest相当エラーになる(t *testing.T) {
	repo := &stubTemporaryPlayerDataRepository{found: &entity.TemporaryPlayerData{Token: "token-1", Payload: []byte(`{"name":"TEST"`)}}
	uc := NewTemporaryPlayerDataUsecase(nil, repo, &stubPlayerDataUsecase{}, nil, 5*time.Minute, decodeTestTemporaryPayload)

	_, err := uc.Commit(context.Background(), CommitTemporaryPlayerDataInput{User: &entity.User{ID: 1}, UploadToken: "token-1"})

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrTempDataPayloadInvalidJSON)
}

func TestTemporaryPlayerDataUsecase_Commit_壊れたJSONは再試行させずに破棄する(t *testing.T) {
	// Given: 保存本文がJSONとして読めない一時データ
	repo := &stubTemporaryPlayerDataRepository{found: &entity.TemporaryPlayerData{Token: "token-1", Payload: []byte(`{"name":"TEST"`)}}
	uc := NewTemporaryPlayerDataUsecase(nil, repo, &stubPlayerDataUsecase{}, nil, 5*time.Minute, decodeTestTemporaryPayload)
	input := CommitTemporaryPlayerDataInput{User: &entity.User{ID: 1}, UploadToken: "token-1"}

	// When
	_, firstErr := uc.Commit(context.Background(), input)
	_, retryErr := uc.Commit(context.Background(), input)

	// Then: 何度送っても同じ失敗になるため、初回で破棄して再送は存在しないものとして扱う
	assert.ErrorIs(t, firstErr, ErrTempDataPayloadInvalidJSON)
	assert.Nil(t, repo.found)
	assert.ErrorIs(t, retryErr, ErrTemporaryPlayerDataNotFound)
}

// stubPlayerDataMasterProvider は確認用プロフィールの名称解決に使うマスタを返します。
type stubPlayerDataMasterProvider struct {
	masters *domainmasterdata.PlayerDataMasters
}

func (s stubPlayerDataMasterProvider) PlayerDataMasters() *domainmasterdata.PlayerDataMasters {
	return s.masters
}

// newTestConfirmationMasters は確認用プロフィールの名称解決に必要な最小限のマスタを返します。
func newTestConfirmationMasters() *domainmasterdata.PlayerDataMasters {
	return &domainmasterdata.PlayerDataMasters{
		ClassEmblems:     map[string]master.ClassEmblem{"5": {ID: 5, Name: "5"}, "inf": {ID: 6, Name: "inf"}},
		ClassEmblemBases: map[string]master.ClassEmblemBase{"4": {ID: 4, Name: "4"}},
		HonorTypes:       map[string]master.HonorType{"normal": {ID: 1, Name: "normal"}, "gold": {ID: 4, Name: "gold"}, "sp": {ID: 10, Name: "sp"}},
		Possessions:      map[string]master.Possession{"normal": {ID: 1, Name: "normal"}, "rainbow": {ID: 5, Name: "rainbow"}},
	}
}

func TestTemporaryPlayerDataUsecase_Commit_送信元IPの不一致(t *testing.T) {
	tests := []struct {
		name string
		// Given
		uploadIP  string
		commitIP  string
		confirmed bool
		// Then
		wantConfirmation bool
	}{
		{name: "アップロード時と同じIPなら確認せずに登録する", uploadIP: "203.0.113.1", commitIP: "203.0.113.1", wantConfirmation: false},
		{name: "IPが異なり未確認なら確認を求めて登録しない", uploadIP: "203.0.113.1", commitIP: "198.51.100.2", wantConfirmation: true},
		{name: "IPが異なっても本人が確認済みなら登録する", uploadIP: "203.0.113.1", commitIP: "198.51.100.2", confirmed: true, wantConfirmation: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := &stubTemporaryPlayerDataRepository{found: &entity.TemporaryPlayerData{Token: "token-1", IPAddress: tt.uploadIP, Payload: []byte(`{"Name":"TEST","Possession":"rainbow"}`)}}
			registerCalls := 0
			uc := NewTemporaryPlayerDataUsecase(nil, repo, &stubPlayerDataUsecase{registerFn: func(_ context.Context, _ *entity.User, _ *PlayerDataPayload, _ string) (*api_internal.PlayerDataResult, error) {
				registerCalls++
				return &api_internal.PlayerDataResult{PlayerID: 1}, nil
			}}, stubPlayerDataMasterProvider{masters: newTestConfirmationMasters()}, 5*time.Minute, decodeTestTemporaryPayload)

			// When
			result, err := uc.Commit(context.Background(), CommitTemporaryPlayerDataInput{
				User:        &entity.User{ID: 10},
				UploadToken: "token-1",
				IPAddress:   tt.commitIP,
				Confirmed:   tt.confirmed,
			})

			// Then
			if !tt.wantConfirmation {
				require.NoError(t, err)
				assert.NotNil(t, result)
				assert.Equal(t, 1, registerCalls)
				assert.Nil(t, repo.found)
				return
			}
			var confirmationErr *TemporaryPlayerDataConfirmationRequiredError
			require.ErrorAs(t, err, &confirmationErr)
			assert.ErrorIs(t, err, ErrTemporaryPlayerDataConfirmationRequired)
			require.NotNil(t, confirmationErr.Profile)
			assert.Equal(t, "TEST", confirmationErr.Profile.Name)
			assert.Equal(t, "rainbow", confirmationErr.Profile.Possession)
			assert.Zero(t, registerCalls)
			// 本人が確認したあと同じトークンで確定できるよう、トークンを残して予約も解除する
			assert.NotNil(t, repo.found)
			assert.False(t, repo.claimed)
		})
	}
}

func TestBuildTemporaryPlayerDataProfile(t *testing.T) {
	rating := 17.25
	overpower := 51234.56
	percentage := 97.81
	spImage := "https://example.com/sp_honor.png"

	tests := []struct {
		name string
		// Given
		payload PlayerDataPayload
		// Then
		expected TemporaryPlayerDataProfile
	}{
		{
			name: "公式値と表示用のマスタ名称を返す",
			payload: PlayerDataPayload{
				Name:        "PLAYER",
				Level:       312,
				Rating:      &rating,
				LastPlayed:  " 2026/12/12 21:34 ",
				Overpower:   PlayerDataOverpowerPayload{Value: &overpower, Percentage: &percentage},
				ClassEmblem: PlayerDataClassPayload{MedalClass: "05", BaseClass: "04"},
				Possession:  "Rainbow",
				Team:        PlayerDataTeamPayload{Name: " TEAM ", Color: "gold", Code: "ABC123"},
				Honors: map[string]PlayerDataHonorPayload{
					"2": {Title: "金の称号", Class: "gold"},
					"1": {Title: "通常の称号", Class: "normal", Img: &spImage},
					"3": {Title: "SP称号", Class: "sp", Img: &spImage},
				},
			},
			expected: TemporaryPlayerDataProfile{
				Name:             "PLAYER",
				Level:            312,
				Rating:           &rating,
				OverpowerValue:   &overpower,
				OverpowerPercent: &percentage,
				ClassEmblem:      new("5"),
				ClassEmblemBase:  new("4"),
				Possession:       "rainbow",
				TeamName:         new("TEAM"),
				LastPlayed:       new("2026/12/12 21:34"),
				Honors: []TemporaryPlayerDataHonor{
					{Slot: 1, Name: "通常の称号", TypeName: "normal"},
					{Slot: 2, Name: "金の称号", TypeName: "gold"},
					{Slot: 3, Name: "SP称号", TypeName: "sp", ImageURL: &spImage},
				},
			},
		},
		{
			name: "登録時に列長で除外される称号は表示せずスロットも使わない",
			payload: PlayerDataPayload{
				Name: "PLAYER",
				Honors: map[string]PlayerDataHonorPayload{
					"01": {Title: strings.Repeat("長", info.HonorNameMaxLength+1), Class: "normal"},
					"1":  {Title: "上限内の称号", Class: "normal"},
					"2":  {Title: "長いURLのSP", Class: "sp", Img: new("https://example.com/" + strings.Repeat("a", info.HonorImageURLMaxLength))},
					"3":  {Title: strings.Repeat("上", info.HonorNameMaxLength), Class: "gold"},
				},
			},
			expected: TemporaryPlayerDataProfile{
				Name:       "PLAYER",
				Possession: "normal",
				Honors: []TemporaryPlayerDataHonor{
					{Slot: 1, Name: "上限内の称号", TypeName: "normal"},
					{Slot: 3, Name: strings.Repeat("上", info.HonorNameMaxLength), TypeName: "gold"},
				},
			},
		},
		{
			name: "解決できない値は表示しない",
			payload: PlayerDataPayload{
				Name:        "PLAYER",
				ClassEmblem: PlayerDataClassPayload{MedalClass: "9"},
				Possession:  "unknown",
				Honors: map[string]PlayerDataHonorPayload{
					"1":  {Title: info.RandomFavoriteHonorTitle, Class: "normal"},
					"2":  {Title: "未知の種別", Class: "unknown"},
					"3":  {Title: "画像なしSP", Class: "sp"},
					"4":  {Title: "範囲外", Class: "normal"},
					"x":  {Title: "不正なスロット", Class: "normal"},
					"01": {Title: "表記違いの重複", Class: "normal"},
				},
			},
			expected: TemporaryPlayerDataProfile{
				Name:       "PLAYER",
				Possession: "normal",
				Honors:     []TemporaryPlayerDataHonor{},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			result := buildTemporaryPlayerDataProfile(&tt.payload, newTestConfirmationMasters())

			// Then
			assert.Equal(t, tt.expected, *result)
		})
	}
}
