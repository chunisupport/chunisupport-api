package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	api_internal "github.com/chunisupport/chunisupport-api/internal/usecase/playerdataresult"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubChartConstantResearchSender struct {
	sent []ChartConstantResearchSubmission
	// ctxErrs は送信時点のコンテキストの状態です。
	ctxErrs []error
	err     error
	// release が nil でなければ、閉じられるまで送信を終えません。
	release chan struct{}
}

func (s *stubChartConstantResearchSender) Send(ctx context.Context, submission ChartConstantResearchSubmission) error {
	if s.release != nil {
		<-s.release
	}
	s.sent = append(s.sent, submission)
	s.ctxErrs = append(s.ctxErrs, ctx.Err())
	return s.err
}

type stubChartConstantResearchSettingProvider struct {
	enabled bool
}

func (p stubChartConstantResearchSettingProvider) Current() ChartConstantResearchSettingState {
	return ChartConstantResearchSettingState{Enabled: p.enabled, Available: true}
}

var testResearchPlayerID = strings.Repeat("0123456789abcdef", 4)

func researchScoreEntry(idx, diff string, score int, slot string, order int) PlayerDataScoreEntry {
	return PlayerDataScoreEntry{Idx: idx, Diff: diff, Score: score, Slot: &slot, Order: &order}
}

func TestBuildChartConstantResearchSubmission(t *testing.T) {
	tests := []struct {
		name string
		// Given
		payload PlayerDataPayload
		// Then
		expected *ChartConstantResearchSubmission
	}{
		{
			name: "枠ごとに順位どおりに並べ、枠外とWORLD'S ENDは送らない",
			payload: PlayerDataPayload{
				ResearchPlayerID: testResearchPlayerID,
				Scores: PlayerDataScorePayload{
					Standard: []PlayerDataScoreEntry{
						researchScoreEntry("30", "MAS", 1000000, "best_candidate", 1),
						researchScoreEntry("20", "EXP", 1005000, "best", 2),
						researchScoreEntry("10", "ULT", 1007000, "best", 1),
						researchScoreEntry("60", "BAS", 990000, " NEW_CANDIDATE ", 1),
						researchScoreEntry("50", "ADV", 995000, "new", 1),
						researchScoreEntry("70", "MAS", 900000, "none", 0),
						{Idx: "80", Diff: "MAS", Score: 800000},
					},
					Worldsend: []PlayerDataScoreEntry{researchScoreEntry("90", "WE", 1000000, "best", 1)},
				},
			},
			expected: &ChartConstantResearchSubmission{
				PlayerID: testResearchPlayerID,
				Best: []ChartConstantResearchChart{
					{Idx: 10, Difficulty: "ULTIMA", Score: 1007000},
					{Idx: 20, Difficulty: "EXPERT", Score: 1005000},
				},
				New:            []ChartConstantResearchChart{{Idx: 50, Difficulty: "ADVANCED", Score: 995000}},
				BestCandidates: []ChartConstantResearchChart{{Idx: 30, Difficulty: "MASTER", Score: 1000000}},
				NewCandidates:  []ChartConstantResearchChart{{Idx: 60, Difficulty: "BASIC", Score: 990000}},
			},
		},
		{
			name: "調査用IDがなければ送らない",
			payload: PlayerDataPayload{Scores: PlayerDataScorePayload{Standard: []PlayerDataScoreEntry{
				researchScoreEntry("10", "MAS", 1000000, "best", 1),
			}}},
		},
		{
			name: "調査用IDが小文字16進64文字でなければ送らない",
			payload: PlayerDataPayload{ResearchPlayerID: strings.ToUpper(testResearchPlayerID), Scores: PlayerDataScorePayload{Standard: []PlayerDataScoreEntry{
				researchScoreEntry("10", "MAS", 1000000, "best", 1),
			}}},
		},
		{
			name:    "枠の譜面がなければ送らない",
			payload: PlayerDataPayload{ResearchPlayerID: testResearchPlayerID},
		},
		{
			name: "公式IDか難易度を解釈できない譜面は除く",
			payload: PlayerDataPayload{
				ResearchPlayerID: testResearchPlayerID,
				Scores: PlayerDataScorePayload{Standard: []PlayerDataScoreEntry{
					researchScoreEntry("x", "MAS", 1000000, "best", 1),
					researchScoreEntry("0", "MAS", 1000000, "best", 1),
					researchScoreEntry("20", "WE", 1000000, "best", 2),
					researchScoreEntry("30", "master", 1000000, "best", 3),
				}},
			},
			expected: &ChartConstantResearchSubmission{
				PlayerID:       testResearchPlayerID,
				Best:           []ChartConstantResearchChart{{Idx: 30, Difficulty: "MASTER", Score: 1000000}},
				New:            []ChartConstantResearchChart{},
				BestCandidates: []ChartConstantResearchChart{},
				NewCandidates:  []ChartConstantResearchChart{},
			},
		},
		{
			name: "同じ譜面が複数あれば登録と同じく最後の要素を採用し、最後が枠外なら送らない",
			payload: PlayerDataPayload{
				ResearchPlayerID: testResearchPlayerID,
				Scores: PlayerDataScorePayload{Standard: []PlayerDataScoreEntry{
					researchScoreEntry("10", "MAS", 1000000, "best", 1),
					researchScoreEntry("20", "MAS", 1001000, "best", 2),
					researchScoreEntry("10", "MAS", 1002000, "best_candidate", 1),
					researchScoreEntry("20", "MAS", 1003000, "none", 0),
					researchScoreEntry("30", "EXP", 1004000, "best", 1),
				}},
			},
			expected: &ChartConstantResearchSubmission{
				PlayerID:       testResearchPlayerID,
				Best:           []ChartConstantResearchChart{{Idx: 30, Difficulty: "EXPERT", Score: 1004000}},
				New:            []ChartConstantResearchChart{},
				BestCandidates: []ChartConstantResearchChart{{Idx: 10, Difficulty: "MASTER", Score: 1002000}},
				NewCandidates:  []ChartConstantResearchChart{},
			},
		},
		{
			name: "同じ枠で順位が重複していたら送らない",
			payload: PlayerDataPayload{
				ResearchPlayerID: testResearchPlayerID,
				Scores: PlayerDataScorePayload{Standard: []PlayerDataScoreEntry{
					researchScoreEntry("20", "MAS", 1000000, "best", 1),
					researchScoreEntry("10", "MAS", 1000000, "best", 1),
				}},
			},
		},
		{
			name: "枠外の範囲外スコアは登録と同じく除いてから最後の要素を採用する",
			payload: PlayerDataPayload{
				ResearchPlayerID: testResearchPlayerID,
				Scores: PlayerDataScorePayload{Standard: []PlayerDataScoreEntry{
					researchScoreEntry("10", "MAS", 1000000, "best", 1),
					researchScoreEntry("10", "MAS", 1010001, "none", 0),
				}},
			},
			expected: &ChartConstantResearchSubmission{
				PlayerID:       testResearchPlayerID,
				Best:           []ChartConstantResearchChart{{Idx: 10, Difficulty: "MASTER", Score: 1000000}},
				New:            []ChartConstantResearchChart{},
				BestCandidates: []ChartConstantResearchChart{},
				NewCandidates:  []ChartConstantResearchChart{},
			},
		},
		{
			name: "枠の範囲外スコアも同じ譜面に範囲内の要素があれば除いてから最後の要素を採用する",
			payload: PlayerDataPayload{
				ResearchPlayerID: testResearchPlayerID,
				Scores: PlayerDataScorePayload{Standard: []PlayerDataScoreEntry{
					researchScoreEntry("20", "MAS", 1000000, "best", 1),
					researchScoreEntry("10", "MAS", 1010001, "best_candidate", 1),
					researchScoreEntry("10", "MAS", 1000000, "best_candidate", 1),
				}},
			},
			expected: &ChartConstantResearchSubmission{
				PlayerID:       testResearchPlayerID,
				Best:           []ChartConstantResearchChart{{Idx: 20, Difficulty: "MASTER", Score: 1000000}},
				New:            []ChartConstantResearchChart{},
				BestCandidates: []ChartConstantResearchChart{{Idx: 10, Difficulty: "MASTER", Score: 1000000}},
				NewCandidates:  []ChartConstantResearchChart{},
			},
		},
		{
			name: "範囲外のスコアを除くと残らない枠の譜面があれば他の枠の譜面も送らない",
			payload: PlayerDataPayload{
				ResearchPlayerID: testResearchPlayerID,
				Scores: PlayerDataScorePayload{Standard: []PlayerDataScoreEntry{
					researchScoreEntry("20", "MAS", 1000000, "best", 1),
					researchScoreEntry("10", "MAS", 1010001, "best_candidate", 1),
				}},
			},
		},
		{
			name: "スコアが負なら送らない",
			payload: PlayerDataPayload{
				ResearchPlayerID: testResearchPlayerID,
				Scores: PlayerDataScorePayload{Standard: []PlayerDataScoreEntry{
					researchScoreEntry("10", "MAS", -1, "best_candidate", 1),
				}},
			},
		},
		{
			name: "スコアが上限を超えていたら送らない",
			payload: PlayerDataPayload{
				ResearchPlayerID: testResearchPlayerID,
				Scores: PlayerDataScorePayload{Standard: []PlayerDataScoreEntry{
					researchScoreEntry("10", "MAS", 1010001, "best", 1),
				}},
			},
		},
		{
			name: "順位が枠の上限を超えていたら送らない",
			payload: PlayerDataPayload{
				ResearchPlayerID: testResearchPlayerID,
				Scores: PlayerDataScorePayload{Standard: []PlayerDataScoreEntry{
					researchScoreEntry("10", "MAS", 1000000, "new_candidate", 11),
				}},
			},
		},
		{
			name: "順位がなければ送らない",
			payload: PlayerDataPayload{
				ResearchPlayerID: testResearchPlayerID,
				Scores: PlayerDataScorePayload{Standard: []PlayerDataScoreEntry{
					{Idx: "10", Diff: "MAS", Score: 1000000, Slot: new("new")},
				}},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			result, ok := buildChartConstantResearchSubmission(&tt.payload)

			// Then
			if tt.expected == nil {
				assert.False(t, ok)
				return
			}
			require.True(t, ok)
			assert.Equal(t, *tt.expected, result)
		})
	}
}

func TestChartConstantResearchPlayerDataUsecase_Register(t *testing.T) {
	payload := &PlayerDataPayload{
		ResearchPlayerID: testResearchPlayerID,
		Scores: PlayerDataScorePayload{Standard: []PlayerDataScoreEntry{
			researchScoreEntry("10", "MAS", 1000000, "best", 1),
		}},
	}
	registered := &api_internal.PlayerDataResult{PlayerID: 1}
	registerErr := errors.New("register failed")

	tests := []struct {
		name string
		// Given
		innerErr  error
		senderErr error
		disabled  bool
		// Then
		wantErr   error
		wantSends int
	}{
		{name: "登録に成功したら送信する", wantSends: 1},
		{name: "送信に失敗しても登録は成功として返す", senderErr: errors.New("send failed"), wantSends: 1},
		{name: "登録に失敗したら送信しない", innerErr: registerErr, wantErr: registerErr},
		{name: "管理者が送信を無効にしていたら送信しない", disabled: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			inner := &stubPlayerDataUsecase{registerFn: func(context.Context, *entity.User, *PlayerDataPayload, string) (*api_internal.PlayerDataResult, error) {
				if tt.innerErr != nil {
					return nil, tt.innerErr
				}
				return registered, nil
			}}
			sender := &stubChartConstantResearchSender{err: tt.senderErr}
			uc := NewChartConstantResearchPlayerDataUsecase(inner, sender, stubChartConstantResearchSettingProvider{enabled: !tt.disabled})

			// When
			result, err := uc.Register(context.Background(), &entity.User{ID: 1}, payload, "hash")
			waitChartConstantResearchSends(uc)

			// Then
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, result)
			} else {
				require.NoError(t, err)
				assert.Same(t, registered, result)
			}
			assert.Len(t, sender.sent, tt.wantSends)
		})
	}
}

func TestChartConstantResearchPlayerDataUsecase_Register_切断されても送信する(t *testing.T) {
	// Given: 登録完了後にクライアントが切断したリクエストコンテキスト
	ctx, cancel := context.WithCancel(context.Background())
	inner := &stubPlayerDataUsecase{registerFn: func(context.Context, *entity.User, *PlayerDataPayload, string) (*api_internal.PlayerDataResult, error) {
		cancel()
		return &api_internal.PlayerDataResult{}, nil
	}}
	sender := &stubChartConstantResearchSender{}
	payload := &PlayerDataPayload{
		ResearchPlayerID: testResearchPlayerID,
		Scores:           PlayerDataScorePayload{Standard: []PlayerDataScoreEntry{researchScoreEntry("10", "MAS", 1000000, "best", 1)}},
	}

	// When
	uc := NewChartConstantResearchPlayerDataUsecase(inner, sender, stubChartConstantResearchSettingProvider{enabled: true})
	_, err := uc.Register(ctx, &entity.User{ID: 1}, payload, "hash")
	waitChartConstantResearchSends(uc)

	// Then
	require.NoError(t, err)
	assert.Equal(t, []error{nil}, sender.ctxErrs)
}

func TestChartConstantResearchPlayerDataUsecase_Register_送信の完了を待たずに登録結果を返す(t *testing.T) {
	// Given: 応答しない調査サイト
	inner := &stubPlayerDataUsecase{registerFn: func(context.Context, *entity.User, *PlayerDataPayload, string) (*api_internal.PlayerDataResult, error) {
		return &api_internal.PlayerDataResult{}, nil
	}}
	sender := &stubChartConstantResearchSender{release: make(chan struct{})}
	payload := &PlayerDataPayload{
		ResearchPlayerID: testResearchPlayerID,
		Scores:           PlayerDataScorePayload{Standard: []PlayerDataScoreEntry{researchScoreEntry("10", "MAS", 1000000, "best", 1)}},
	}
	uc := NewChartConstantResearchPlayerDataUsecase(inner, sender, stubChartConstantResearchSettingProvider{enabled: true})

	// When: 送信が終わらないまま登録する
	_, err := uc.Register(context.Background(), &entity.User{ID: 1}, payload, "hash")

	// Then: 登録結果は返り、送信は解放後に完了する
	require.NoError(t, err)
	close(sender.release)
	waitChartConstantResearchSends(uc)
	assert.Len(t, sender.sent, 1)
}

type panickingChartConstantResearchSender struct{}

func (panickingChartConstantResearchSender) Send(context.Context, ChartConstantResearchSubmission) error {
	panic("send panicked")
}

func TestChartConstantResearchPlayerDataUsecase_Register_送信がpanicしてもプロセスを落とさない(t *testing.T) {
	// Given: 送信中にpanicする送信先
	inner := &stubPlayerDataUsecase{registerFn: func(context.Context, *entity.User, *PlayerDataPayload, string) (*api_internal.PlayerDataResult, error) {
		return &api_internal.PlayerDataResult{}, nil
	}}
	payload := &PlayerDataPayload{
		ResearchPlayerID: testResearchPlayerID,
		Scores:           PlayerDataScorePayload{Standard: []PlayerDataScoreEntry{researchScoreEntry("10", "MAS", 1000000, "best", 1)}},
	}
	uc := NewChartConstantResearchPlayerDataUsecase(inner, panickingChartConstantResearchSender{}, stubChartConstantResearchSettingProvider{enabled: true})

	// When
	_, err := uc.Register(context.Background(), &entity.User{ID: 1}, payload, "hash")

	// Then: 登録は成功し、送信のpanicは回収される（回収されなければテストプロセスごと落ちる）
	require.NoError(t, err)
	assert.NotPanics(t, func() { waitChartConstantResearchSends(uc) })
}

// waitChartConstantResearchSends はバックグラウンドの送信が終わるまで待ちます。
func waitChartConstantResearchSends(uc PlayerDataUsecase) {
	uc.(*chartConstantResearchPlayerDataUsecase).sends.Wait()
}
