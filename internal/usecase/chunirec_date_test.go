package usecase

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChunirecDateUsecase_Previewは永続状態を変更しない(t *testing.T) {
	uc, records, source, users, _ := newChunirecDateUsecaseForTest()
	before := records.snapshot
	before.Charts = append([]entity.ChunirecDateChart(nil), before.Charts...)
	before.Records = append([]entity.ChunirecDateStored(nil), before.Records...)

	preview, err := uc.Preview(context.Background(), 7, "chunirec-user")

	require.NoError(t, err)
	assert.NotEmpty(t, preview.ID)
	assert.Len(t, preview.Changes, 1)
	assert.Equal(t, before, records.snapshot)
	assert.Zero(t, records.applyCalls)
	assert.Equal(t, 1, records.loadCalls)
	assert.Equal(t, 1, source.fetchCalls)
	assert.Zero(t, users.lockCalls)
}

func TestChunirecDateUsecase_同じプレビューを適用するとプレビューと同じ変更を適用する(t *testing.T) {
	uc, records, _, users, _ := newChunirecDateUsecaseForTest()

	preview, err := uc.Preview(context.Background(), 7, "chunirec-user")
	require.NoError(t, err)

	applied, err := uc.Apply(context.Background(), 7, "chunirec-user", preview.ID)

	require.NoError(t, err)
	assert.Equal(t, preview, applied)
	assert.Equal(t, preview.ChunirecDatePlan, records.applied)
	assert.Equal(t, 1, records.applyCalls)
	assert.Equal(t, 1, users.lockCalls)
	require.NotNil(t, records.snapshot.InitialSyncAt)
	assert.Equal(t, preview.InitialSyncAt, records.snapshot.InitialSyncAt)
}

func TestChunirecDateUsecase_プレビュー後にソースまたはスナップショットが変わると409用エラー(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*chunirecDateSourceStub, *chunirecDateRepositoryStub)
	}{
		{
			name: "ソースが変わる",
			mutate: func(source *chunirecDateSourceStub, _ *chunirecDateRepositoryStub) {
				source.records[0].Score--
			},
		},
		{
			name: "スナップショットが変わる",
			mutate: func(_ *chunirecDateSourceStub, records *chunirecDateRepositoryStub) {
				records.snapshot.Records[0].Score++
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc, records, source, _, _ := newChunirecDateUsecaseForTest()
			preview, err := uc.Preview(context.Background(), 7, "chunirec-user")
			require.NoError(t, err)

			tt.mutate(source, records)
			_, err = uc.Apply(context.Background(), 7, "chunirec-user", preview.ID)

			assert.ErrorIs(t, err, ErrChunirecDatePreview)
			assert.Zero(t, records.applyCalls)
		})
	}
}

func TestChunirecDateUsecase_適用済みプレビューは一度だけ再試行できる(t *testing.T) {
	uc, records, _, _, _ := newChunirecDateUsecaseForTest()

	preview, err := uc.Preview(context.Background(), 7, "chunirec-user")
	require.NoError(t, err)
	_, err = uc.Apply(context.Background(), 7, "chunirec-user", preview.ID)
	require.NoError(t, err)

	_, err = uc.Apply(context.Background(), 7, "chunirec-user", preview.ID)

	assert.ErrorIs(t, err, ErrChunirecDatePreview)
	assert.Equal(t, 1, records.applyCalls)
}

func TestChunirecDateUsecase_履歴の追加だけでも適用できる(t *testing.T) {
	uc, records, source, _, _ := newChunirecDateUsecaseForTest()
	lower := source.records[0]
	lower.Title = "曲1"
	lower.Score--
	source.records = []entity.ChunirecDateRecord{lower}

	preview, err := uc.Preview(context.Background(), 7, "chunirec-user")
	require.NoError(t, err)
	applied, err := uc.Apply(context.Background(), 7, "chunirec-user", preview.ID)

	require.NoError(t, err)
	assert.Empty(t, applied.Changes)
	require.Len(t, applied.Histories, 1)
	assert.Equal(t, "song-1", applied.Histories[0].ID)
	assert.Equal(t, preview.ChunirecDatePlan, records.applied)
	_, err = uc.Apply(context.Background(), 7, "chunirec-user", preview.ID)
	assert.ErrorIs(t, err, ErrChunirecDatePreview)
}

func TestChunirecDateUsecase_トークンの前後の空白を除いて取得する(t *testing.T) {
	uc, _, source, _, _ := newChunirecDateUsecaseForTest()

	_, err := uc.Preview(context.Background(), 7, "  chunirec-token  ")

	require.NoError(t, err)
	assert.Equal(t, []string{"chunirec-token"}, source.tokens)
}

func TestChunirecDateUsecase_不正なトークンは取得せずエラー(t *testing.T) {
	tests := []struct {
		name  string
		token string
	}{
		{name: "空白だけ", token: "  "},
		{name: "上限を超える文字数", token: strings.Repeat("a", info.ChunirecDateMaxTokenLength+1)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc, _, source, _, _ := newChunirecDateUsecaseForTest()

			_, previewErr := uc.Preview(context.Background(), 7, tt.token)
			_, applyErr := uc.Apply(context.Background(), 7, tt.token, strings.Repeat("0", 64))

			assert.ErrorIs(t, previewErr, entity.ErrChunirecDateToken)
			assert.ErrorIs(t, applyErr, entity.ErrChunirecDateToken)
			assert.Zero(t, source.fetchCalls)
		})
	}
}

type chunirecDateTransactionManagerStub struct{}

func (chunirecDateTransactionManagerStub) Transactional(ctx context.Context, fn func(repository.Executor) error) error {
	return fn(nil)
}

type chunirecDatePlayerRepositoryStub struct {
	repository.PlayerRepository
	player    *entity.Player
	lockCalls int
}

func (s *chunirecDatePlayerRepositoryStub) FindByUserID(context.Context, repository.Executor, int) (*entity.Player, error) {
	return s.player, nil
}

func (s *chunirecDatePlayerRepositoryStub) FindByUserIDForUpdate(ctx context.Context, exec repository.Executor, userID int) (*entity.Player, error) {
	s.lockCalls++
	return s.FindByUserID(ctx, exec, userID)
}

type chunirecDateUserRepositoryStub struct {
	repository.UserRepository
	lockCalls int
}

func (s *chunirecDateUserRepositoryStub) FindByIDForUpdate(_ context.Context, _ repository.Executor, id int) (*entity.User, error) {
	s.lockCalls++
	return &entity.User{ID: id}, nil
}

type chunirecDateSourceStub struct {
	records    []entity.ChunirecDateRecord
	fetchCalls int
	tokens     []string
}

func (s *chunirecDateSourceStub) Fetch(_ context.Context, token string) ([]entity.ChunirecDateRecord, error) {
	s.fetchCalls++
	s.tokens = append(s.tokens, token)
	return append([]entity.ChunirecDateRecord(nil), s.records...), nil
}

type chunirecDateRepositoryStub struct {
	repository.ChunirecDateRepository
	snapshot   entity.ChunirecDateSnapshot
	loadCalls  int
	applyCalls int
	applied    entity.ChunirecDatePlan
}

func (s *chunirecDateRepositoryStub) Load(context.Context, repository.Executor, int) (entity.ChunirecDateSnapshot, error) {
	s.loadCalls++
	return s.snapshot, nil
}

func (s *chunirecDateRepositoryStub) Apply(_ context.Context, _ repository.Executor, _ int, plan entity.ChunirecDatePlan) error {
	s.applyCalls++
	s.applied = plan
	s.snapshot.InitialSyncAt = plan.InitialSyncAt
	// 実装と同じく、追加した履歴を以後のスナップショットに含める。
	s.snapshot.Records = append([]entity.ChunirecDateStored(nil), s.snapshot.Records...)
	for _, history := range plan.Histories {
		s.snapshot.Records = append(s.snapshot.Records, entity.ChunirecDateStored{
			ChartID: history.ChartID, Worldsend: history.Worldsend, History: true, Score: history.Score,
			ClearLamp: history.ClearLamp, ComboLamp: history.ComboLamp, FullChain: history.FullChain, UpdatedAt: history.UpdatedAt,
		})
	}
	for i := range s.snapshot.Records {
		for _, change := range plan.Changes {
			if s.snapshot.Records[i].ChartID == change.ChartID && s.snapshot.Records[i].Worldsend == change.Worldsend && s.snapshot.Records[i].UpdatedAt.Equal(change.Before) {
				s.snapshot.Records[i].UpdatedAt = change.After
			}
		}
	}
	return nil
}

func newChunirecDateUsecaseForTest() (*ChunirecDateUsecase, *chunirecDateRepositoryStub, *chunirecDateSourceStub, *chunirecDateUserRepositoryStub, *chunirecDatePlayerRepositoryStub) {
	initial := time.Date(2026, time.January, 10, 12, 34, 56, 0, time.UTC)
	old := initial.Add(-24 * time.Hour)
	charts := make([]entity.ChunirecDateChart, 0, info.ChunirecDateMinimumSyncCharts)
	stored := make([]entity.ChunirecDateStored, 0, info.ChunirecDateMinimumSyncCharts)
	for i := 0; i < info.ChunirecDateMinimumSyncCharts; i++ {
		chartID := 100 + i
		id := fmt.Sprintf("song-%d", i)
		charts = append(charts, entity.ChunirecDateChart{
			ChartID: chartID, ID: id, Title: fmt.Sprintf("曲%d", i), Difficulty: "MASTER",
		})
		stored = append(stored, entity.ChunirecDateStored{
			ChartID: chartID, Score: 1_000_000, ClearLamp: "CLEAR", ComboLamp: "FULL COMBO",
			FullChain: "FULL CHAIN", UpdatedAt: initial,
		})
	}

	source := &chunirecDateSourceStub{records: []entity.ChunirecDateRecord{{
		Title: "曲0", Difficulty: "MASTER", Score: 1_000_000, Clear: true,
		FullCombo: true, FullChain: true, UpdatedAt: old,
	}}}
	records := &chunirecDateRepositoryStub{snapshot: entity.ChunirecDateSnapshot{
		Charts: charts, Records: stored,
	}}
	users := &chunirecDateUserRepositoryStub{}
	players := &chunirecDatePlayerRepositoryStub{player: &entity.Player{ID: 42, UserID: 7}}
	uc := NewChunirecDateUsecase(
		chunirecDateTransactionManagerStub{}, players, users, records, source, []byte("test-secret"),
	)
	return uc, records, source, users, players
}
