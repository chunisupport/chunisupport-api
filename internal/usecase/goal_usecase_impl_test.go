package usecase

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainmasterdata "github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type goalRepoCall struct {
	operation string
	ctx       context.Context
	exec      repository.Executor
	userID    int
	id        uint32
}

type stubGoalRepo struct {
	calls      []goalRepoCall
	lockErr    error
	count      int
	goal       *entity.Goal
	goals      []*entity.Goal
	updateErr  error
	stats      *repository.GoalTargetStats
	lastFilter repository.GoalTargetFilter
	savedOrder []uint32
	savedSorts []uint16
	// savedGroupIDs は SaveGoalArrangement 呼び出し時点で複製した所属を保持する。
	// 一覧取得と集約が同一ポインタを共有するため、呼び出し後のポインタ参照だけでは永続化の省略を検知できない。
	savedGroupIDs  []*uint32
	deleteByUserID func(context.Context, repository.Executor, int) error
}

func (s *stubGoalRepo) DeleteByUserID(ctx context.Context, exec repository.Executor, userID int) error {
	if s.deleteByUserID != nil {
		return s.deleteByUserID(ctx, exec, userID)
	}
	return nil
}

func (s *stubGoalRepo) ListByUserID(ctx context.Context, exec repository.Executor, userID int) ([]*entity.Goal, error) {
	s.calls = append(s.calls, goalRepoCall{operation: "list", ctx: ctx, exec: exec, userID: userID})
	goals := s.goals
	if goals == nil && s.goal != nil {
		goals = []*entity.Goal{s.goal}
	}
	return slices.DeleteFunc(slices.Clone(goals), func(goal *entity.Goal) bool { return goal.UserID != userID }), nil
}
func (s *stubGoalRepo) FindByIDAndUserID(ctx context.Context, exec repository.Executor, id uint32, userID int) (*entity.Goal, error) {
	s.calls = append(s.calls, goalRepoCall{operation: "find", ctx: ctx, exec: exec, userID: userID, id: id})
	if s.goal == nil || s.goal.ID != id || s.goal.UserID != userID {
		return nil, repository.ErrGoalNotFound
	}
	return s.goal, nil
}
func (s *stubGoalRepo) Create(ctx context.Context, exec repository.Executor, goal *entity.Goal) error {
	goal.ID = 1
	goal.CreatedAt = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s.goal = goal
	return nil
}
func (s *stubGoalRepo) Save(ctx context.Context, exec repository.Executor, goal *entity.Goal) error {
	s.calls = append(s.calls, goalRepoCall{operation: "save", ctx: ctx, exec: exec, userID: goal.UserID, id: goal.ID})
	if s.updateErr != nil {
		return s.updateErr
	}
	s.goal = goal
	return nil
}
func (s *stubGoalRepo) DeleteByIDAndUserID(ctx context.Context, exec repository.Executor, id uint32, userID int) error {
	s.calls = append(s.calls, goalRepoCall{operation: "delete", ctx: ctx, exec: exec, userID: userID, id: id})
	if s.goals != nil {
		for i, goal := range s.goals {
			if goal.ID == id && goal.UserID == userID {
				s.goals = append(s.goals[:i], s.goals[i+1:]...)
				return nil
			}
		}
		return repository.ErrGoalNotFound
	}
	if s.goal == nil || s.goal.ID != id || s.goal.UserID != userID {
		return repository.ErrGoalNotFound
	}
	s.goal = nil
	return nil
}
func (s *stubGoalRepo) SaveGoalArrangement(ctx context.Context, exec repository.Executor, arrangement *entity.GoalArrangement) error {
	s.calls = append(s.calls, goalRepoCall{operation: "arrange", ctx: ctx, exec: exec})
	goals := arrangement.Goals()
	s.savedOrder = make([]uint32, 0, len(goals))
	s.savedSorts = make([]uint16, 0, len(goals))
	s.savedGroupIDs = make([]*uint32, 0, len(goals))
	for _, goal := range goals {
		s.savedOrder = append(s.savedOrder, goal.ID)
		s.savedSorts = append(s.savedSorts, goal.SortOrder)
		if goal.GroupID == nil {
			s.savedGroupIDs = append(s.savedGroupIDs, nil)
			continue
		}
		copied := *goal.GroupID
		s.savedGroupIDs = append(s.savedGroupIDs, &copied)
	}
	return nil
}
func (s *stubGoalRepo) CountByUserID(ctx context.Context, exec repository.Executor, userID int) (int, error) {
	return s.count, nil
}

func (s *stubGoalRepo) CountByUserIDAndGroupID(ctx context.Context, exec repository.Executor, userID int, groupID *uint32) (int, error) {
	count := 0
	for _, goal := range s.goals {
		if goal.GroupID == nil && groupID == nil || goal.GroupID != nil && groupID != nil && *goal.GroupID == *groupID {
			count++
		}
	}
	if s.goals == nil {
		return s.count, nil
	}
	return count, nil
}
func (s *stubGoalRepo) LockUserByID(ctx context.Context, exec repository.Executor, userID int) error {
	s.calls = append(s.calls, goalRepoCall{operation: "lock", ctx: ctx, exec: exec, userID: userID})
	return s.lockErr
}
func (s *stubGoalRepo) GetTargetStats(ctx context.Context, exec repository.Executor, filter repository.GoalTargetFilter) (*repository.GoalTargetStats, error) {
	s.lastFilter = filter
	if s.stats == nil {
		return &repository.GoalTargetStats{ChartCount: 1000, TotalChartConst: 17000}, nil
	}
	return s.stats, nil
}

type stubTM struct{}

func (s *stubTM) Transactional(ctx context.Context, f func(tx repository.Executor) error) error {
	return f(nil)
}

// trackingTM は Transactional の呼び出しを記録し、渡された executor を closure に渡す。
type trackingTM struct {
	called      bool
	passedFloor repository.Executor
}

func (s *trackingTM) Transactional(ctx context.Context, f func(tx repository.Executor) error) error {
	s.called = true
	return f(s.passedFloor)
}

type stubGoalMasterProvider struct{}

type stubMissingTypeMasterProvider struct{}

type stubNilGoalMasterProvider struct{}

func (s *stubNilGoalMasterProvider) GoalMasters() *domainmasterdata.GoalMasters {
	return nil
}

func (s *stubGoalMasterProvider) GoalMasters() *domainmasterdata.GoalMasters {
	return &domainmasterdata.GoalMasters{
		AchievementTypesByCode: map[string]domainmasterdata.Item{
			"rating_count":      {ID: 11, Name: "rating_count"},
			"avg_score":         {ID: 4, Name: "avg_score"},
			"score_count":       {ID: 2, Name: "score_count"},
			"rank_count":        {ID: 1, Name: "rank_count"},
			"rainbow_count":     {ID: 9, Name: "rainbow_count"},
			"fullchain_count":   {ID: 10, Name: "fullchain_count"},
			"total_score":       {ID: 6, Name: "total_score"},
			"overpower_value":   {ID: 7, Name: "overpower_value"},
			"overpower_percent": {ID: 8, Name: "overpower_percent"},
		},
		AchievementTypesByID: map[int]string{1: "rank_count", 2: "score_count", 4: "avg_score", 6: "total_score", 7: "overpower_value", 8: "overpower_percent", 9: "rainbow_count", 10: "fullchain_count", 11: "rating_count"},
		DifficultyNamesByID:  map[int]string{3: "EXPERT", 4: "MASTER"},
		GenreNamesByID:       map[int]string{1: "POPS & ANIME", 2: "niconico"},
		VersionsByID:         map[int]domainmasterdata.Version{20: {ID: 20, Name: "VERSE", ReleasedAt: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)}, 21: {ID: 21, Name: "VERSE EP. II", ReleasedAt: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)}},
		NameFoldersByCode: map[string]domainmasterdata.NameFolder{
			"ABCD":   {ID: 1, Code: "ABCD", Name: "ABCD", SortOrder: 1},
			"A":      {ID: 7, Code: "A", Name: "あ行", SortOrder: 7},
			"NUMBER": {ID: 17, Code: "NUMBER", Name: "数字", SortOrder: 17},
		},
	}
}

func (s *stubMissingTypeMasterProvider) GoalMasters() *domainmasterdata.GoalMasters {
	m := (&stubGoalMasterProvider{}).GoalMasters()
	delete(m.AchievementTypesByID, 2)
	return m
}

func TestGoalUsecase_Create(t *testing.T) {
	repo := &stubGoalRepo{}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})
	in := &GoalInput{
		Title:             "  test  ",
		AchievementType:   "score_count",
		AchievementParams: goalParamsInput(t, []byte(`{"score":1000000,"count":1}`)),
		Attributes:        goalAttributesInput(t, []byte(`{"diff":4,"genre":1,"ver":20}`)),
		InvertValue:       true,
		InvertPercentage:  false,
	}
	out, err := u.Create(context.Background(), 1, in)
	require.NoError(t, err)
	assert.Equal(t, "test", out.Title)
	assert.Equal(t, "score_count", out.AchievementType)
	assert.True(t, repo.goal.InvertValue)
	assert.False(t, repo.goal.InvertPercentage)
	assert.True(t, out.InvertValue)
	assert.False(t, out.InvertPercentage)
}

func TestGoalUsecase_CreateAssignsLastSortOrder(t *testing.T) {
	// Given
	repo := &stubGoalRepo{count: 2}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

	// When
	out, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             "test",
		AchievementType:   "score_count",
		AchievementParams: goalParamsInput(t, []byte(`{"score":1000000,"count":1}`)),
		Attributes:        goalAttributesInput(t, []byte(`{}`)),
	})

	// Then
	require.NoError(t, err)
	assert.Equal(t, uint16(3), repo.goal.SortOrder)
	assert.Equal(t, uint16(3), out.SortOrder)
}

func TestGoalUsecase_CreateRejectsTitleOver30Runes(t *testing.T) {
	repo := &stubGoalRepo{}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})
	_, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             strings.Repeat("🎯", 31),
		AchievementType:   "score_count",
		AchievementParams: goalParamsInput(t, []byte(`{"score":1000000,"count":1}`)),
		Attributes:        goalAttributesInput(t, []byte(`{}`)),
	})
	assert.True(t, errors.Is(err, ErrInvalidGoalTitle))
}

func TestGoalUsecase_CreateAcceptsTitleAt30Runes(t *testing.T) {
	repo := &stubGoalRepo{}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})
	_, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             strings.Repeat("🎯", 25) + "（コピー）",
		AchievementType:   "score_count",
		AchievementParams: goalParamsInput(t, []byte(`{"score":1000000,"count":1}`)),
		Attributes:        goalAttributesInput(t, []byte(`{}`)),
	})
	require.NoError(t, err)
}

func TestGoalUsecase_CreateLimitExceeded(t *testing.T) {
	repo := &stubGoalRepo{count: 300}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})
	_, err := u.Create(context.Background(), 1, &GoalInput{Title: "test", AchievementType: "score_count", AchievementParams: goalParamsInput(t, []byte(`{"score":1000000,"count":1}`)), Attributes: goalAttributesInput(t, []byte(`{}`))})
	assert.True(t, errors.Is(err, ErrGoalLimitExceeded))
}

func TestGoalUsecase_CreateAcceptsOneBelowLimit(t *testing.T) {
	// Given: 上限300件の1つ手前（299件）の状態。拒否ケースと同じ準備で件数だけを変える。
	repo := &stubGoalRepo{count: 299}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

	// When: 目標を新規作成する。
	out, err := u.Create(context.Background(), 1, &GoalInput{Title: "test", AchievementType: "score_count", AchievementParams: goalParamsInput(t, []byte(`{"score":1000000,"count":1}`)), Attributes: goalAttributesInput(t, []byte(`{}`))})

	// Then: 上限に達していないため作成でき、末尾の表示順300で保存される。
	require.NoError(t, err)
	assert.Equal(t, "test", out.Title)
	assert.Equal(t, "score_count", out.AchievementType)
	assert.Equal(t, uint16(300), out.SortOrder)
	assert.Equal(t, uint16(300), repo.goal.SortOrder)
}

func TestGoalUsecase_Delete(t *testing.T) {
	repo := &stubGoalRepo{goal: &entity.Goal{ID: 1, UserID: 1, SortOrder: 1}}
	tm := &trackingTM{}
	u := NewGoalUsecase(nil, tm, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})
	err := u.Delete(context.Background(), 1, 1)
	require.NoError(t, err)
	assert.Nil(t, repo.goal)
	assert.Empty(t, repo.savedOrder)
	assert.True(t, tm.called)
}

func TestGoalUsecase_DeleteNotFound(t *testing.T) {
	repo := &stubGoalRepo{}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})
	err := u.Delete(context.Background(), 1, 999)
	assert.True(t, errors.Is(err, ErrGoalNotFound))
}

func TestGoalUsecase_DeleteRenumbersRemainingGoals(t *testing.T) {
	// Given
	repo := &stubGoalRepo{goals: []*entity.Goal{
		{ID: 10, UserID: 1, SortOrder: 1},
		{ID: 20, UserID: 1, SortOrder: 2},
		{ID: 30, UserID: 1, SortOrder: 3},
	}}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

	// When
	err := u.Delete(context.Background(), 1, 20)

	// Then
	require.NoError(t, err)
	assert.Equal(t, []uint32{10, 30}, repo.savedOrder)
	assert.Equal(t, []uint16{1, 2}, repo.savedSorts)
}

func TestGoalUsecase_Reorder(t *testing.T) {
	// Given
	repo := &stubGoalRepo{goals: []*entity.Goal{
		{ID: 10, UserID: 1, SortOrder: 1},
		{ID: 20, UserID: 1, SortOrder: 2},
		{ID: 30, UserID: 1, SortOrder: 3},
	}}
	tm := &trackingTM{}
	u := NewGoalUsecase(nil, tm, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

	// When
	err := u.Reorder(context.Background(), 1, nil, []uint32{30, 10, 20})

	// Then
	require.NoError(t, err)
	assert.Equal(t, []uint32{30, 10, 20}, repo.savedOrder)
	assert.Equal(t, []uint16{1, 2, 3}, repo.savedSorts)
	assert.True(t, tm.called)
}

func TestGoalUsecase_ReorderRejectsInvalidGoalSet(t *testing.T) {
	tests := []struct {
		name       string
		orderedIDs []uint32
	}{
		{name: "IDが不足している", orderedIDs: []uint32{10}},
		{name: "IDが重複している", orderedIDs: []uint32{10, 10}},
		{name: "所有していないIDが含まれる", orderedIDs: []uint32{10, 99}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := &stubGoalRepo{goals: []*entity.Goal{
				{ID: 10, UserID: 1, SortOrder: 1},
				{ID: 20, UserID: 1, SortOrder: 2},
			}}
			u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

			// When
			err := u.Reorder(context.Background(), 1, nil, tt.orderedIDs)

			// Then
			assert.ErrorIs(t, err, ErrInvalidGoalOrder)
			assert.Nil(t, repo.savedOrder)
		})
	}
}

func TestGoalUsecase_CreateRejectsUnknownGroup(t *testing.T) {
	// Given
	groupID := uint32(99)
	repo := &stubGoalRepo{}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

	// When
	_, err := u.Create(context.Background(), 1, &GoalInput{
		GroupID:           &groupID,
		Title:             "test",
		AchievementType:   "score_count",
		AchievementParams: goalParamsInput(t, []byte(`{"score":1000000,"count":1}`)),
		Attributes:        goalAttributesInput(t, []byte(`{}`)),
	})

	// Then
	assert.ErrorIs(t, err, ErrGoalGroupNotFound)
}

func TestGoalUsecase_UpdateRejectsOtherUsersGroup(t *testing.T) {
	// Given
	groupID := uint32(10)
	repo := &stubGoalRepo{goal: &entity.Goal{ID: 1, UserID: 1}}
	groupRepo := &stubGoalGroupRepo{groups: []*entity.GoalGroup{
		newTestGoalGroup(t, groupID, 2, "他ユーザーのグループ", 1),
	}}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, groupRepo)

	// When
	_, err := u.Update(context.Background(), 1, 1, &GoalInput{
		GroupID:           &groupID,
		Title:             "updated",
		AchievementType:   "score_count",
		AchievementParams: goalParamsInput(t, []byte(`{"score":1000000,"count":1}`)),
		Attributes:        goalAttributesInput(t, []byte(`{}`)),
	})

	// Then
	assert.ErrorIs(t, err, ErrGoalGroupNotFound)
}

func TestGoalUsecase_ReorderRejectsUnknownGroup(t *testing.T) {
	// Given
	groupID := uint32(99)
	u := NewGoalUsecase(nil, &stubTM{}, &stubGoalRepo{}, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

	// When
	err := u.Reorder(context.Background(), 1, &groupID, nil)

	// Then
	assert.ErrorIs(t, err, ErrGoalGroupNotFound)
}

func TestGoalUsecase_ReorderRejectsGoalsFromAnotherGroup(t *testing.T) {
	// Given
	targetGroupID := uint32(10)
	otherGroupID := uint32(20)
	repo := &stubGoalRepo{goals: []*entity.Goal{
		{ID: 1, UserID: 1, GroupID: &targetGroupID, SortOrder: 1},
		{ID: 2, UserID: 1, GroupID: &otherGroupID, SortOrder: 1},
	}}
	groupRepo := &stubGoalGroupRepo{groups: []*entity.GoalGroup{
		newTestGoalGroup(t, targetGroupID, 1, "対象", 1),
		newTestGoalGroup(t, otherGroupID, 1, "対象外", 2),
	}}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, groupRepo)

	// When
	err := u.Reorder(context.Background(), 1, &targetGroupID, []uint32{1, 2})

	// Then
	assert.ErrorIs(t, err, ErrInvalidGoalOrder)
	assert.Nil(t, repo.savedOrder)
}

func TestGoalUsecase_UpdateNotFoundOnSave(t *testing.T) {
	repo := &stubGoalRepo{goal: &entity.Goal{ID: 1, UserID: 1}, updateErr: repository.ErrGoalNotFound}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})
	_, err := u.Update(context.Background(), 1, 1, &GoalInput{
		Title:             "updated",
		AchievementType:   "score_count",
		AchievementParams: goalParamsInput(t, []byte(`{"score":1000000,"count":1}`)),
		Attributes:        goalAttributesInput(t, []byte(`{"diff":4,"genre":1,"ver":20}`)),
	})
	assert.True(t, errors.Is(err, ErrGoalNotFound))
}

func TestGoalUsecase_CreateMasterDataUnavailable(t *testing.T) {
	repo := &stubGoalRepo{}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubNilGoalMasterProvider{}, &stubGoalGroupRepo{})
	_, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             "test",
		AchievementType:   "score_count",
		AchievementParams: goalParamsInput(t, []byte(`{"score":1000000,"count":1}`)),
		Attributes:        goalAttributesInput(t, []byte(`{}`)),
	})
	assert.True(t, errors.Is(err, ErrInternalError))
}

func TestGoalUsecase_CreateInvalidDifficultyAttribute(t *testing.T) {
	repo := &stubGoalRepo{}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})
	_, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             "test",
		AchievementType:   "score_count",
		AchievementParams: goalParamsInput(t, []byte(`{"score":1000000,"count":1}`)),
		Attributes:        goalAttributesInput(t, []byte(`{"diff":5,"genre":1,"ver":20}`)),
	})
	assert.True(t, errors.Is(err, ErrInvalidGoalAttributes))
}

func TestGoalUsecase_CreateAttributeIntOrSliceNormalization(t *testing.T) {
	// バージョン期間の期待値はマスタの開始日から手で求めた固定値である。
	// VERSE(20)は2024-01-01開始、次のバージョン(21)は2025-01-01開始のため、
	// 20の期間は2024-01-01から2025-01-01まで、最新21の期間の終わりは無い。
	verseFrom := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	verseEP2From := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name                  string
		attributes            []byte
		expectedAttributes    map[string]any
		expectError           bool
		expectedDifficultyIDs []int
		expectedGenreIDs      []int
		expectedVersionRanges []repository.VersionRange
	}{
		{
			name:               "難易度を単一要素配列で指定するとスカラーに正規化される",
			attributes:         []byte(`{"diff":[4]}`),
			expectedAttributes: map[string]any{"diff": float64(4)},
			expectError:        false,
		},
		{
			name:                  "難易度を複数配列で指定できる",
			attributes:            []byte(`{"diff":[3,4]}`),
			expectedAttributes:    map[string]any{"diff": []any{float64(3), float64(4)}},
			expectError:           false,
			expectedDifficultyIDs: []int{3, 4},
		},
		{
			name:               "ジャンルを複数配列で指定できる",
			attributes:         []byte(`{"genre":[1,2]}`),
			expectedAttributes: map[string]any{"genre": []any{float64(1), float64(2)}},
			expectError:        false,
			expectedGenreIDs:   []int{1, 2},
		},
		{
			name:               "バージョンを複数配列で指定できる",
			attributes:         []byte(`{"ver":[20,21]}`),
			expectedAttributes: map[string]any{"ver": []any{float64(20), float64(21)}},
			expectError:        false,
			expectedVersionRanges: []repository.VersionRange{
				{From: verseFrom, To: &verseEP2From},
				{From: verseEP2From, To: nil},
			},
		},
		{
			name:               "楽曲名順を単一コードで指定できる",
			attributes:         []byte(`{"name_folder":"A"}`),
			expectedAttributes: map[string]any{"name_folder": "A"},
			expectError:        false,
		},
		{
			name:               "楽曲名順の配列は重複除去され表示順に正規化される",
			attributes:         []byte(`{"name_folder":["NUMBER","A","ABCD","A"]}`),
			expectedAttributes: map[string]any{"name_folder": []any{"ABCD", "A", "NUMBER"}},
			expectError:        false,
		},
		{
			name:               "楽曲名順の単一要素配列はスカラーに正規化される",
			attributes:         []byte(`{"name_folder":["A"]}`),
			expectedAttributes: map[string]any{"name_folder": "A"},
			expectError:        false,
		},
		{
			name:               "存在しない楽曲名順コードはエラーになる",
			attributes:         []byte(`{"name_folder":["A","ZZZ"]}`),
			expectedAttributes: nil,
			expectError:        true,
		},
		{
			name:               "空の楽曲名順配列はエラーになる",
			attributes:         []byte(`{"name_folder":[]}`),
			expectedAttributes: nil,
			expectError:        true,
		},
		{
			name:               "楽曲名順を数値IDで指定するとエラーになる",
			attributes:         []byte(`{"name_folder":1}`),
			expectedAttributes: nil,
			expectError:        true,
		},
		{
			name:               "難易度配列の重複は除去されスカラーに正規化される",
			attributes:         []byte(`{"diff":[4,4]}`),
			expectedAttributes: map[string]any{"diff": float64(4)},
			expectError:        false,
		},
		{
			name:               "存在しない難易度IDを含む配列はエラーになる",
			attributes:         []byte(`{"diff":[4,99]}`),
			expectedAttributes: nil,
			expectError:        true,
		},
		{
			name:               "空の難易度配列はエラーになる",
			attributes:         []byte(`{"diff":[]}`),
			expectedAttributes: nil,
			expectError:        true,
		},
		{
			name:               "diff が null の場合はエラーになる",
			attributes:         []byte(`{"diff":null}`),
			expectedAttributes: nil,
			expectError:        true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := &stubGoalRepo{}
			u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

			// When
			out, err := u.Create(context.Background(), 1, &GoalInput{
				Title:             "test",
				AchievementType:   "score_count",
				AchievementParams: goalParamsInput(t, []byte(`{"score":1000000,"count":1}`)),
				Attributes:        goalAttributesInput(t, tt.attributes),
			})

			// Then
			if tt.expectError {
				assert.True(t, errors.Is(err, ErrInvalidGoalAttributes))
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expectedAttributes, goalAttributesObject(t, out.Attributes))
			// 属性から検索条件への変換が正しいことも固定値で確かめる。
			// 動的上限の計算対象がずれるリグレッションを検知するための検証である。
			if tt.expectedDifficultyIDs != nil {
				assert.Equal(t, tt.expectedDifficultyIDs, repo.lastFilter.DifficultyIDs)
			}
			if tt.expectedGenreIDs != nil {
				assert.Equal(t, tt.expectedGenreIDs, repo.lastFilter.GenreIDs)
			}
			if tt.expectedVersionRanges != nil {
				assert.Equal(t, tt.expectedVersionRanges, repo.lastFilter.VersionRanges)
			}
		})
	}
}

func TestGoalUsecase_CreatePassesNameFolderIDsToTargetFilter(t *testing.T) {
	// Given
	repo := &stubGoalRepo{}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

	// When
	_, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             "楽曲名順",
		AchievementType:   "score_count",
		AchievementParams: goalParamsInput(t, []byte(`{"score":1000000,"count":1}`)),
		Attributes:        goalAttributesInput(t, []byte(`{"name_folder":["NUMBER","ABCD"]}`)),
	})

	// Then
	require.NoError(t, err)
	assert.Equal(t, []int{1, 17}, repo.lastFilter.NameFolderIDs)
}

func TestGoalUsecase_CreateAcceptsOPTargetAttribute(t *testing.T) {
	// Given
	repo := &stubGoalRepo{}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

	// When
	out, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             "OP対象",
		AchievementType:   "overpower_value",
		AchievementParams: goalParamsInput(t, []byte(`{"total":10.0}`)),
		Attributes:        goalAttributesInput(t, []byte(`{"chart_target":"OP_TARGET"}`)),
	})

	// Then
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"chart_target": "OP_TARGET"}, goalAttributesObject(t, out.Attributes))
	assert.True(t, repo.lastFilter.OPTargetOnly)
}

func TestGoalUsecase_CreateRejectsOPTargetWithDifficulty(t *testing.T) {
	// Given
	repo := &stubGoalRepo{}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

	// When
	_, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             "OP対象",
		AchievementType:   "overpower_value",
		AchievementParams: goalParamsInput(t, []byte(`{"total":10.0}`)),
		Attributes:        goalAttributesInput(t, []byte(`{"chart_target":"OP_TARGET","diff":[3,4]}`)),
	})

	// Then
	assert.True(t, errors.Is(err, ErrInvalidGoalAttributes))
}

func TestGoalUsecase_CreateRejectsUnknownChartTarget(t *testing.T) {
	// Given
	repo := &stubGoalRepo{}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

	// When
	_, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             "OP対象",
		AchievementType:   "overpower_value",
		AchievementParams: goalParamsInput(t, []byte(`{"total":10.0}`)),
		Attributes:        goalAttributesInput(t, []byte(`{"chart_target":"MASTER_ULTIMA"}`)),
	})

	// Then
	assert.True(t, errors.Is(err, ErrInvalidGoalAttributes))
}

func TestGoalUsecase_CreateConstAttributeWithOmittedMinUsesDefault(t *testing.T) {
	repo := &stubGoalRepo{}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})
	out, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             "test",
		AchievementType:   "score_count",
		AchievementParams: goalParamsInput(t, []byte(`{"score":1000000,"count":1}`)),
		Attributes:        goalAttributesInput(t, []byte(`{"const":{"max":16.0}}`)),
	})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"const": map[string]any{"min": float64(1), "max": float64(16)}}, goalAttributesObject(t, out.Attributes))
}

func TestGoalUsecase_CreateConstAttributeRejectsMoreThanOneDecimal(t *testing.T) {
	repo := &stubGoalRepo{}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})
	_, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             "test",
		AchievementType:   "score_count",
		AchievementParams: goalParamsInput(t, []byte(`{"score":1000000,"count":1}`)),
		Attributes:        goalAttributesInput(t, []byte(`{"const":{"min":1.23,"max":16.0}}`)),
	})
	assert.True(t, errors.Is(err, ErrInvalidGoalAttributes))
}

// TestGoalUsecase_CreateConstAttributeBoundary は譜面定数の範囲の境界値を検証します。
// 仕様は docs/goals-api-current-specification.md の「1.0 <= min <= max <= 16.0」であり、
// 本番も同じ範囲で拒否します。受理側は検索条件に範囲が渡ることも確かめます。
func TestGoalUsecase_CreateConstAttributeBoundary(t *testing.T) {
	tests := []struct {
		name string
		// Given: 前提条件
		attributes []byte
		// Then: 期待する結果
		expectedAttributes map[string]any
		wantConstMin       float64
		wantConstMax       float64
		wantErr            bool
	}{
		{
			name:               "下限ちょうどを受理する",
			attributes:         []byte(`{"const":{"min":1.0,"max":14.0}}`),
			expectedAttributes: map[string]any{"const": map[string]any{"min": float64(1), "max": float64(14)}},
			wantConstMin:       1.0,
			wantConstMax:       14.0,
		},
		{
			name:               "上限ちょうどを受理する",
			attributes:         []byte(`{"const":{"min":14.0,"max":16.0}}`),
			expectedAttributes: map[string]any{"const": map[string]any{"min": float64(14), "max": float64(16)}},
			wantConstMin:       14.0,
			wantConstMax:       16.0,
		},
		{
			name:       "下限のすぐ外を拒否する",
			attributes: []byte(`{"const":{"min":0.9,"max":14.0}}`),
			wantErr:    true,
		},
		{
			name:       "上限のすぐ外を拒否する",
			attributes: []byte(`{"const":{"min":14.0,"max":16.1}}`),
			wantErr:    true,
		},
		{
			name:               "下限と上限が等しい指定を受理する",
			attributes:         []byte(`{"const":{"min":14.0,"max":14.0}}`),
			expectedAttributes: map[string]any{"const": map[string]any{"min": float64(14), "max": float64(14)}},
			wantConstMin:       14.0,
			wantConstMax:       14.0,
		},
		{
			name:       "下限が上限を超える指定を拒否する",
			attributes: []byte(`{"const":{"min":14.1,"max":14.0}}`),
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := &stubGoalRepo{}
			u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

			// When
			out, err := u.Create(context.Background(), 1, &GoalInput{
				Title:             "test",
				AchievementType:   "score_count",
				AchievementParams: goalParamsInput(t, []byte(`{"score":1000000,"count":1}`)),
				Attributes:        goalAttributesInput(t, tt.attributes),
			})

			// Then
			if tt.wantErr {
				assert.True(t, errors.Is(err, ErrInvalidGoalAttributes))
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expectedAttributes, goalAttributesObject(t, out.Attributes))
			// 受理した範囲が検索条件にそのまま渡ることを固定値で確かめる。
			require.NotNil(t, repo.lastFilter.ConstMin)
			require.NotNil(t, repo.lastFilter.ConstMax)
			assert.Equal(t, tt.wantConstMin, *repo.lastFilter.ConstMin)
			assert.Equal(t, tt.wantConstMax, *repo.lastFilter.ConstMax)
		})
	}
}

func TestGoalUsecase_CreateKeepsConstFilterMode(t *testing.T) {
	constMin := 13.7
	constMax := 14.2
	tests := []struct {
		name         string
		attributes   []byte
		want         map[string]any
		wantConstMin *float64
		wantConstMax *float64
	}{
		{
			name:         "レベル指定を保持し、レベル境界と一致しない範囲もそのまま絞り込みに使う",
			attributes:   []byte(`{"const":{"min":13.7,"max":14.2},"const_filter_mode":"level"}`),
			want:         map[string]any{"const": map[string]any{"min": 13.7, "max": 14.2}, "const_filter_mode": "level"},
			wantConstMin: &constMin,
			wantConstMax: &constMax,
		},
		{
			name:         "譜面定数指定を保持する",
			attributes:   []byte(`{"const":{"min":13.7,"max":14.2},"const_filter_mode":"number"}`),
			want:         map[string]any{"const": map[string]any{"min": 13.7, "max": 14.2}, "const_filter_mode": "number"},
			wantConstMin: &constMin,
			wantConstMax: &constMax,
		},
		{
			name:       "譜面定数範囲がなくても入力モードを保持し、定数で絞り込まない",
			attributes: []byte(`{"const_filter_mode":"level"}`),
			want:       map[string]any{"const_filter_mode": "level"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := &stubGoalRepo{}
			u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

			// When
			out, err := u.Create(context.Background(), 1, &GoalInput{
				Title:             "test",
				AchievementType:   "score_count",
				AchievementParams: goalParamsInput(t, []byte(`{"score":1000000,"count":1}`)),
				Attributes:        goalAttributesInput(t, tt.attributes),
			})

			// Then
			require.NoError(t, err)
			assert.Equal(t, tt.want, goalAttributesObject(t, out.Attributes))
			assert.Equal(t, tt.wantConstMin, repo.lastFilter.ConstMin)
			assert.Equal(t, tt.wantConstMax, repo.lastFilter.ConstMax)
		})
	}
}

func TestGoalUsecase_CreateRejectsInvalidConstFilterMode(t *testing.T) {
	tests := []struct {
		name       string
		attributes []byte
	}{
		{name: "未定義の値を拒否する", attributes: []byte(`{"const":{"min":14.0,"max":14.4},"const_filter_mode":"LEVEL"}`)},
		{name: "空文字を拒否する", attributes: []byte(`{"const":{"min":14.0,"max":14.4},"const_filter_mode":""}`)},
		{name: "nullを拒否する", attributes: []byte(`{"const":{"min":14.0,"max":14.4},"const_filter_mode":null}`)},
		{name: "数値を拒否する", attributes: []byte(`{"const":{"min":14.0,"max":14.4},"const_filter_mode":1}`)},
		{name: "配列を拒否する", attributes: []byte(`{"const":{"min":14.0,"max":14.4},"const_filter_mode":["level"]}`)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := &stubGoalRepo{}
			u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

			// When
			_, err := u.Create(context.Background(), 1, &GoalInput{
				Title:             "test",
				AchievementType:   "score_count",
				AchievementParams: goalParamsInput(t, []byte(`{"score":1000000,"count":1}`)),
				Attributes:        goalAttributesInput(t, tt.attributes),
			})

			// Then
			assert.True(t, errors.Is(err, ErrInvalidGoalAttributes))
		})
	}
}

func TestGoalUsecase_CreateOverpowerPercentRejectsOver100(t *testing.T) {
	repo := &stubGoalRepo{}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})
	_, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             "test",
		AchievementType:   "overpower_percent",
		AchievementParams: goalParamsInput(t, []byte(`{"total":123.456}`)),
		Attributes:        goalAttributesInput(t, []byte(`{}`)),
	})
	assert.True(t, errors.Is(err, ErrInvalidAchievementParam))
}

func TestGoalUsecase_CreateRejectsControlCharacterInTitle(t *testing.T) {
	repo := &stubGoalRepo{}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})
	_, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             "bad\ntitle",
		AchievementType:   "score_count",
		AchievementParams: goalParamsInput(t, []byte(`{"score":1000000,"count":1}`)),
		Attributes:        goalAttributesInput(t, []byte(`{}`)),
	})
	assert.True(t, errors.Is(err, ErrInvalidGoalTitle))
}

func TestGoalUsecase_CreateRejectsUnknownAttributeKey(t *testing.T) {
	repo := &stubGoalRepo{}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})
	_, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             "test",
		AchievementType:   "score_count",
		AchievementParams: goalParamsInput(t, []byte(`{"score":1000000,"count":1}`)),
		Attributes:        goalAttributesInput(t, []byte(`{"unknown":1}`)),
	})
	assert.True(t, errors.Is(err, ErrInvalidGoalAttributes))
}

func TestGoalUsecase_CreateRejectsCountOverDynamicUpperBound(t *testing.T) {
	repo := &stubGoalRepo{stats: &repository.GoalTargetStats{ChartCount: 2, TotalChartConst: 20.0}}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})
	_, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             "test",
		AchievementType:   "score_count",
		AchievementParams: goalParamsInput(t, []byte(`{"score":1000000,"count":3}`)),
		Attributes:        goalAttributesInput(t, []byte(`{}`)),
	})
	assert.True(t, errors.Is(err, ErrInvalidAchievementParam))
}

func TestGoalUsecase_CreateRatingCount(t *testing.T) {
	tests := []struct {
		name    string
		params  []byte
		wantErr bool
	}{
		{name: "countを受理する", params: []byte(`{"rating":18.00,"count":1}`)},
		{name: "remainingを受理する", params: []byte(`{"rating":18.00,"remaining":0}`)},
		{name: "percentを受理する", params: []byte(`{"rating":18.00,"percent":100}`)},
		{name: "件数指定の省略を受理する", params: []byte(`{"rating":18.00}`)},
		{name: "小数第2位までを受理する", params: []byte(`{"rating":17.99,"count":1}`)},
		{name: "countのnullを受理する", params: []byte(`{"rating":18.00,"count":null}`)},
		{name: "0を拒否する", params: []byte(`{"rating":0,"count":1}`), wantErr: true},
		{name: "負数を拒否する", params: []byte(`{"rating":-0.01,"count":1}`), wantErr: true},
		{name: "小数第3位を拒否する", params: []byte(`{"rating":17.991,"count":1}`), wantErr: true},
		{name: "rating省略を拒否する", params: []byte(`{"count":1}`), wantErr: true},
		{name: "未知キーを拒否する", params: []byte(`{"rating":18.00,"count":1,"unknown":true}`), wantErr: true},
		{name: "countとremainingの同時指定を拒否する", params: []byte(`{"rating":18.00,"count":1,"remaining":0}`), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &stubGoalRepo{stats: &repository.GoalTargetStats{ChartCount: 1}}
			u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

			out, err := u.Create(context.Background(), 1, &GoalInput{
				Title:             "単曲レート18",
				AchievementType:   "rating_count",
				AchievementParams: goalParamsInput(t, tt.params),
				Attributes:        goalAttributesInput(t, []byte(`{}`)),
			})

			if tt.wantErr {
				assert.ErrorIs(t, err, ErrInvalidAchievementParam)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "rating_count", out.AchievementType)
			require.NotNil(t, repo.lastFilter.MinTheoreticalRatingHundredths)
			assert.Equal(t, int64(math.Round(goalParamsObject(t, out.AchievementParams)["rating"].(float64)*100)), *repo.lastFilter.MinTheoreticalRatingHundredths)
		})
	}
}

func TestGoalUsecase_CreateRejectsRatingCountWithoutReachableCharts(t *testing.T) {
	repo := &stubGoalRepo{stats: &repository.GoalTargetStats{ChartCount: 0}}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

	_, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             "到達不能",
		AchievementType:   "rating_count",
		AchievementParams: goalParamsInput(t, []byte(`{"rating":18.00}`)),
		Attributes:        goalAttributesInput(t, []byte(`{}`)),
	})

	assert.ErrorIs(t, err, ErrInvalidAchievementParam)
}

func TestGoalUsecase_CreateRejectsRatingCountOverReachableChartUpperBound(t *testing.T) {
	tests := []struct {
		name   string
		params []byte
	}{
		{name: "countが到達可能譜面数を超える", params: []byte(`{"rating":18.00,"count":2}`)},
		{name: "remainingが到達可能譜面数を超える", params: []byte(`{"rating":18.00,"remaining":2}`)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &stubGoalRepo{stats: &repository.GoalTargetStats{ChartCount: 1}}
			u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

			_, err := u.Create(context.Background(), 1, &GoalInput{
				Title:             "単曲レート18",
				AchievementType:   "rating_count",
				AchievementParams: goalParamsInput(t, tt.params),
				Attributes:        goalAttributesInput(t, []byte(`{}`)),
			})

			assert.ErrorIs(t, err, ErrInvalidAchievementParam)
		})
	}
}

func TestGoalUsecase_CreateFullChainCount(t *testing.T) {
	tests := []struct {
		name    string
		params  []byte
		wantErr bool
	}{
		{name: "GOLDとcountを受理する", params: []byte(`{"lamp":"GOLD","count":1}`)},
		{name: "PLATINUMとremainingを受理する", params: []byte(`{"lamp":"PLATINUM","remaining":1}`)},
		{name: "RAINBOWとcountを受理する", params: []byte(`{"lamp":"RAINBOW","count":1}`)},
		{name: "count省略を受理する", params: []byte(`{"lamp":"GOLD"}`)},
		{name: "countのnullを受理する", params: []byte(`{"lamp":"GOLD","count":null}`)},
		{name: "percentを受理する", params: []byte(`{"lamp":"PLATINUM","percent":50.5}`)},
		{name: "未知のランプを拒否する", params: []byte(`{"lamp":"SILVER","count":1}`), wantErr: true},
		{name: "小文字のランプを拒否する", params: []byte(`{"lamp":"gold","count":1}`), wantErr: true},
		{name: "未知キーを拒否する", params: []byte(`{"lamp":"GOLD","count":1,"unknown":true}`), wantErr: true},
		{name: "countとremainingの同時指定を拒否する", params: []byte(`{"lamp":"GOLD","count":1,"remaining":1}`), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := &stubGoalRepo{stats: &repository.GoalTargetStats{ChartCount: 2}}
			u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

			// When
			out, err := u.Create(context.Background(), 1, &GoalInput{
				Title:             "FULL CHAIN",
				AchievementType:   "fullchain_count",
				AchievementParams: goalParamsInput(t, tt.params),
				Attributes:        goalAttributesInput(t, []byte(`{}`)),
			})

			// Then
			if tt.wantErr {
				assert.ErrorIs(t, err, ErrInvalidAchievementParam)
				return
			}
			require.NoError(t, err)
			assert.NotNil(t, out)
		})
	}
}

func TestGoalUsecase_CreateRejectsFullChainCountOverDynamicUpperBound(t *testing.T) {
	tests := []struct {
		name   string
		params []byte
	}{
		{name: "countが対象譜面数を超える", params: []byte(`{"lamp":"GOLD","count":3}`)},
		{name: "remainingが対象譜面数を超える", params: []byte(`{"lamp":"PLATINUM","remaining":3}`)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := &stubGoalRepo{stats: &repository.GoalTargetStats{ChartCount: 2}}
			u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

			// When
			_, err := u.Create(context.Background(), 1, &GoalInput{
				Title:             "FULL CHAIN",
				AchievementType:   "fullchain_count",
				AchievementParams: goalParamsInput(t, tt.params),
				Attributes:        goalAttributesInput(t, []byte(`{}`)),
			})

			// Then
			assert.ErrorIs(t, err, ErrInvalidAchievementParam)
		})
	}
}

func TestGoalUsecase_CreateRejectsRainbowCountOverSongUpperBound(t *testing.T) {
	// Given
	repo := &stubGoalRepo{stats: &repository.GoalTargetStats{ChartCount: 10, SongCount: 2}}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

	// When
	_, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             "虹枠",
		AchievementType:   "rainbow_count",
		AchievementParams: goalParamsInput(t, []byte(`{"count":3}`)),
		Attributes:        goalAttributesInput(t, []byte(`{"genre":1,"ver":20}`)),
	})

	// Then
	assert.True(t, errors.Is(err, ErrInvalidAchievementParam))
}

func TestGoalUsecase_CreateRejectsRainbowRemainingOverSongUpperBound(t *testing.T) {
	// Given
	repo := &stubGoalRepo{stats: &repository.GoalTargetStats{ChartCount: 10, SongCount: 2}}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

	// When
	_, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             "虹枠",
		AchievementType:   "rainbow_count",
		AchievementParams: goalParamsInput(t, []byte(`{"remaining":3}`)),
		Attributes:        goalAttributesInput(t, []byte(`{}`)),
	})

	// Then
	assert.True(t, errors.Is(err, ErrInvalidAchievementParam))
}

func TestGoalUsecase_CreateRejectsChartAttributesForRainbowCount(t *testing.T) {
	tests := []struct {
		name       string
		attributes []byte
	}{
		{name: "難易度を拒否する", attributes: []byte(`{"diff":4}`)},
		{name: "譜面定数を拒否する", attributes: []byte(`{"const":{"min":1.0,"max":16.0}}`)},
		{name: "OP対象を拒否する", attributes: []byte(`{"chart_target":"OP_TARGET"}`)},
		{name: "譜面定数の入力モードを拒否する", attributes: []byte(`{"const_filter_mode":"level"}`)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := &stubGoalRepo{}
			u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

			// When
			_, err := u.Create(context.Background(), 1, &GoalInput{
				Title:             "虹枠",
				AchievementType:   "rainbow_count",
				AchievementParams: goalParamsInput(t, []byte(`{}`)),
				Attributes:        goalAttributesInput(t, tt.attributes),
			})

			// Then
			assert.True(t, errors.Is(err, ErrInvalidGoalAttributes))
		})
	}
}

func TestGoalUsecase_CreateRejectsTotalScoreOverDynamicUpperBound(t *testing.T) {
	repo := &stubGoalRepo{stats: &repository.GoalTargetStats{ChartCount: 2, TotalChartConst: 20.0}}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})
	_, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             "test",
		AchievementType:   "total_score",
		AchievementParams: goalParamsInput(t, []byte(`{"total":2020001}`)),
		Attributes:        goalAttributesInput(t, []byte(`{}`)),
	})
	assert.True(t, errors.Is(err, ErrInvalidAchievementParam))
}

func TestGoalUsecase_CreateRejectsOverpowerValueOverDynamicUpperBound(t *testing.T) {
	repo := &stubGoalRepo{stats: &repository.GoalTargetStats{ChartCount: 2, TotalChartConst: 10.0}}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})
	_, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             "test",
		AchievementType:   "overpower_value",
		AchievementParams: goalParamsInput(t, []byte(`{"total":100.0}`)),
		Attributes:        goalAttributesInput(t, []byte(`{}`)),
	})
	assert.True(t, errors.Is(err, ErrInvalidAchievementParam))
}

// TestGoalUsecase_CreateAcceptsValueAtDynamicUpperBound は動的上限ちょうどの入力を受理することを検証します。
// 対になる拒否テストと同じ準備で、入力値だけを上限ちょうどにしています。
// 比較を `>` から `>=` に変えるリグレッションを検知するためのテストです。
func TestGoalUsecase_CreateAcceptsValueAtDynamicUpperBound(t *testing.T) {
	tests := []struct {
		name string
		// Given: 前提条件
		achievementType string
		params          []byte
		attributes      []byte
		stats           *repository.GoalTargetStats
		// Then: 期待する保存結果
		expectedParams string
	}{
		{
			name:            "score_countのcountが対象譜面数ちょうどを受理する",
			achievementType: "score_count",
			params:          []byte(`{"score":1000000,"count":2}`),
			attributes:      []byte(`{}`),
			stats:           &repository.GoalTargetStats{ChartCount: 2, TotalChartConst: 20.0},
			expectedParams:  `{"score":1000000,"count":2}`,
		},
		{
			name:            "score_countのremainingが対象譜面数ちょうどを受理する",
			achievementType: "score_count",
			params:          []byte(`{"score":1000000,"remaining":2}`),
			attributes:      []byte(`{}`),
			stats:           &repository.GoalTargetStats{ChartCount: 2, TotalChartConst: 20.0},
			expectedParams:  `{"score":1000000,"remaining":2}`,
		},
		{
			name:            "fullchain_countのcountが対象譜面数ちょうどを受理する",
			achievementType: "fullchain_count",
			params:          []byte(`{"lamp":"GOLD","count":2}`),
			attributes:      []byte(`{}`),
			stats:           &repository.GoalTargetStats{ChartCount: 2},
			expectedParams:  `{"lamp":"GOLD","count":2}`,
		},
		{
			name:            "fullchain_countのremainingが対象譜面数ちょうどを受理する",
			achievementType: "fullchain_count",
			params:          []byte(`{"lamp":"PLATINUM","remaining":2}`),
			attributes:      []byte(`{}`),
			stats:           &repository.GoalTargetStats{ChartCount: 2},
			expectedParams:  `{"lamp":"PLATINUM","remaining":2}`,
		},
		{
			name:            "rating_countのremainingが到達可能譜面数ちょうどを受理する",
			achievementType: "rating_count",
			params:          []byte(`{"rating":18.00,"remaining":1}`),
			attributes:      []byte(`{}`),
			stats:           &repository.GoalTargetStats{ChartCount: 1},
			expectedParams:  `{"rating":18,"remaining":1}`,
		},
		{
			name:            "rainbow_countのcountが対象楽曲数ちょうどを受理する",
			achievementType: "rainbow_count",
			params:          []byte(`{"count":2}`),
			attributes:      []byte(`{"genre":1,"ver":20}`),
			stats:           &repository.GoalTargetStats{ChartCount: 10, SongCount: 2},
			expectedParams:  `{"count":2}`,
		},
		{
			name:            "rainbow_countのremainingが対象楽曲数ちょうどを受理する",
			achievementType: "rainbow_count",
			params:          []byte(`{"remaining":2}`),
			attributes:      []byte(`{}`),
			stats:           &repository.GoalTargetStats{ChartCount: 10, SongCount: 2},
			expectedParams:  `{"remaining":2}`,
		},
		{
			name:            "total_scoreのtotalが上限ちょうどを受理する",
			achievementType: "total_score",
			params:          []byte(`{"total":2020000}`),
			attributes:      []byte(`{}`),
			stats:           &repository.GoalTargetStats{ChartCount: 2, TotalChartConst: 20.0},
			expectedParams:  `{"total":2020000}`,
		},
		{
			name:            "total_scoreのremainingが上限ちょうどを受理する",
			achievementType: "total_score",
			params:          []byte(`{"remaining":2020000}`),
			attributes:      []byte(`{}`),
			stats:           &repository.GoalTargetStats{ChartCount: 2, TotalChartConst: 20.0},
			expectedParams:  `{"remaining":2020000}`,
		},
		{
			name:            "overpower_valueのtotalが上限ちょうどを受理する",
			achievementType: "overpower_value",
			params:          []byte(`{"total":80.0}`),
			attributes:      []byte(`{}`),
			stats:           &repository.GoalTargetStats{ChartCount: 2, TotalChartConst: 10.0},
			expectedParams:  `{"total":80}`,
		},
		{
			name:            "overpower_valueのremainingが上限ちょうどを受理する",
			achievementType: "overpower_value",
			params:          []byte(`{"remaining":80.0}`),
			attributes:      []byte(`{}`),
			stats:           &repository.GoalTargetStats{ChartCount: 2, TotalChartConst: 10.0},
			expectedParams:  `{"remaining":80}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := &stubGoalRepo{stats: tt.stats}
			u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

			// When
			out, err := u.Create(context.Background(), 1, &GoalInput{
				Title:             "test",
				AchievementType:   tt.achievementType,
				AchievementParams: goalParamsInput(t, tt.params),
				Attributes:        goalAttributesInput(t, tt.attributes),
			})

			// Then: エラーが無く、保存された達成条件パラメータに入力値がそのまま入っている
			require.NoError(t, err)
			require.NotNil(t, out)
			assert.JSONEq(t, tt.expectedParams, goalParamsJSON(t, repo.goal.AchievementParams))
		})
	}
}

func TestGoalUsecase_CreateRejectsUnknownKeyInScoreCountParams(t *testing.T) {
	repo := &stubGoalRepo{stats: &repository.GoalTargetStats{ChartCount: 2, TotalChartConst: 20.0}}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})
	_, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             "test",
		AchievementType:   "score_count",
		AchievementParams: goalParamsInput(t, []byte(`{"score":1000000,"coutn":1}`)),
		Attributes:        goalAttributesInput(t, []byte(`{}`)),
	})
	assert.True(t, errors.Is(err, ErrInvalidAchievementParam))
}

func TestGoalUsecase_CreateRejectsUnknownKeyInTotalScoreParams(t *testing.T) {
	repo := &stubGoalRepo{stats: &repository.GoalTargetStats{ChartCount: 2, TotalChartConst: 20.0}}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})
	_, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             "test",
		AchievementType:   "total_score",
		AchievementParams: goalParamsInput(t, []byte(`{"totla":100}`)),
		Attributes:        goalAttributesInput(t, []byte(`{}`)),
	})
	assert.True(t, errors.Is(err, ErrInvalidAchievementParam))
}

func TestGoalUsecase_CreateRejectsUnknownKeyInOverpowerValueParams(t *testing.T) {
	repo := &stubGoalRepo{stats: &repository.GoalTargetStats{ChartCount: 2, TotalChartConst: 20.0}}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})
	_, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             "test",
		AchievementType:   "overpower_value",
		AchievementParams: goalParamsInput(t, []byte(`{"totla":12.345}`)),
		Attributes:        goalAttributesInput(t, []byte(`{}`)),
	})
	assert.True(t, errors.Is(err, ErrInvalidAchievementParam))
}

func TestGoalUsecase_CreateAcceptsOmittedCountForScoreCount(t *testing.T) {
	repo := &stubGoalRepo{stats: &repository.GoalTargetStats{ChartCount: 2, TotalChartConst: 20.0}}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})
	out, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             "test",
		AchievementType:   "score_count",
		AchievementParams: goalParamsInput(t, []byte(`{"score":1000000}`)),
		Attributes:        goalAttributesInput(t, []byte(`{}`)),
	})
	require.NoError(t, err)
	assert.NotNil(t, out)
}

func TestGoalUsecase_CreateAcceptsNullCountForScoreCount(t *testing.T) {
	repo := &stubGoalRepo{stats: &repository.GoalTargetStats{ChartCount: 2, TotalChartConst: 20.0}}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})
	out, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             "test",
		AchievementType:   "score_count",
		AchievementParams: goalParamsInput(t, []byte(`{"score":1000000,"count":null}`)),
		Attributes:        goalAttributesInput(t, []byte(`{}`)),
	})
	require.NoError(t, err)
	assert.NotNil(t, out)
}

func TestGoalUsecase_CreateAcceptsOmittedTotalForTotalScore(t *testing.T) {
	repo := &stubGoalRepo{stats: &repository.GoalTargetStats{ChartCount: 2, TotalChartConst: 20.0}}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})
	out, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             "test",
		AchievementType:   "total_score",
		AchievementParams: goalParamsInput(t, []byte(`{}`)),
		Attributes:        goalAttributesInput(t, []byte(`{}`)),
	})
	require.NoError(t, err)
	assert.NotNil(t, out)
}

func TestGoalUsecase_CreateAcceptsNullTotalForOverpowerValue(t *testing.T) {
	repo := &stubGoalRepo{stats: &repository.GoalTargetStats{ChartCount: 2, TotalChartConst: 20.0}}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})
	out, err := u.Create(context.Background(), 1, &GoalInput{
		Title:             "test",
		AchievementType:   "overpower_value",
		AchievementParams: goalParamsInput(t, []byte(`{"total":null}`)),
		Attributes:        goalAttributesInput(t, []byte(`{}`)),
	})
	require.NoError(t, err)
	assert.NotNil(t, out)
}

func TestGoalUsecase_CreateRemainingValidation(t *testing.T) {
	tests := []struct {
		name            string
		achievementType string
		params          []byte
		stats           *repository.GoalTargetStats
		wantErr         bool
		// 受理する行は保存値と出力値の両方を固定値で確かめる。
		// 検証通過後にremainingが欠落するリグレッションを検知するためである。
		expectedParams string
		expectedOutput map[string]any
	}{
		{
			name:            "件数系の整数remainingを受理する",
			achievementType: "score_count",
			params:          []byte(`{"score":1000000,"remaining":1}`),
			expectedParams:  `{"score":1000000,"remaining":1}`,
			expectedOutput:  map[string]any{"score": float64(1000000), "remaining": float64(1)},
		},
		{
			name:            "件数系の小数remainingを拒否する",
			achievementType: "score_count",
			params:          []byte(`{"score":1000000,"remaining":1.5}`),
			wantErr:         true,
		},
		{
			name:            "合計スコアの整数remainingを受理する",
			achievementType: "total_score",
			params:          []byte(`{"remaining":1000000}`),
			expectedParams:  `{"remaining":1000000}`,
			expectedOutput:  map[string]any{"remaining": float64(1000000)},
		},
		{
			name:            "合計スコアの小数remainingを拒否する",
			achievementType: "total_score",
			params:          []byte(`{"remaining":1.5}`),
			wantErr:         true,
		},
		{
			name:            "OP値の小数remainingを受理する",
			achievementType: "overpower_value",
			params:          []byte(`{"remaining":1.234}`),
			expectedParams:  `{"remaining":1.234}`,
			expectedOutput:  map[string]any{"remaining": float64(1.234)},
		},
		{
			name:            "動的上限を超えるremainingを拒否する",
			achievementType: "score_count",
			params:          []byte(`{"score":1000000,"remaining":3}`),
			stats:           &repository.GoalTargetStats{ChartCount: 2, TotalChartConst: 20},
			wantErr:         true,
		},
		{
			name:            "絶対値とremainingの同時指定を拒否する",
			achievementType: "total_score",
			params:          []byte(`{"total":1000000,"remaining":100}`),
			wantErr:         true,
		},
		{
			name:            "nullの件数とremainingの同時指定を受理する",
			achievementType: "score_count",
			params:          []byte(`{"score":1000000,"count":null,"remaining":1}`),
			expectedParams:  `{"score":1000000,"count":null,"remaining":1}`,
			expectedOutput:  map[string]any{"score": float64(1000000), "count": nil, "remaining": float64(1)},
		},
		{
			name:            "nullの合計値とremainingの同時指定を受理する",
			achievementType: "total_score",
			params:          []byte(`{"total":null,"remaining":100}`),
			expectedParams:  `{"total":null,"remaining":100}`,
			expectedOutput:  map[string]any{"total": nil, "remaining": float64(100)},
		},
		{
			name:            "nullの合計値とremainingの同時指定を受理する_OP値",
			achievementType: "overpower_value",
			params:          []byte(`{"total":null,"remaining":1.234}`),
			expectedParams:  `{"total":null,"remaining":1.234}`,
			expectedOutput:  map[string]any{"total": nil, "remaining": float64(1.234)},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := &stubGoalRepo{stats: tt.stats}
			u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

			// When
			out, err := u.Create(context.Background(), 1, &GoalInput{
				Title:             "test",
				AchievementType:   tt.achievementType,
				AchievementParams: goalParamsInput(t, tt.params),
				Attributes:        goalAttributesInput(t, []byte(`{}`)),
			})

			// Then
			if tt.wantErr {
				assert.True(t, errors.Is(err, ErrInvalidAchievementParam))
				return
			}
			require.NoError(t, err)
			require.NotNil(t, out)
			// 保存値と出力値の両方にremainingが残っていることを固定値で確かめる。
			assert.JSONEq(t, tt.expectedParams, goalParamsJSON(t, repo.goal.AchievementParams))
			assert.Equal(t, tt.expectedOutput, goalParamsObject(t, out.AchievementParams))
		})
	}
}

func TestGoalUsecase_CreatePercentValidation(t *testing.T) {
	tests := []struct {
		name            string
		achievementType string
		params          []byte
		wantErr         bool
		// 受理する行は保存値と出力値の両方を固定値で確かめる。
		// 検証通過後にpercentが欠落するリグレッションを検知するためである。
		expectedParams string
		expectedOutput map[string]any
	}{
		{
			name:            "件数系の割合を受理する",
			achievementType: "score_count",
			params:          []byte(`{"score":1000000,"percent":50.5}`),
			expectedParams:  `{"score":1000000,"percent":50.5}`,
			expectedOutput:  map[string]any{"score": float64(1000000), "percent": float64(50.5)},
		},
		{
			name:            "0パーセントを受理する",
			achievementType: "total_score",
			params:          []byte(`{"percent":0}`),
			expectedParams:  `{"percent":0}`,
			expectedOutput:  map[string]any{"percent": float64(0)},
		},
		{
			name:            "100パーセントを受理する",
			achievementType: "overpower_value",
			params:          []byte(`{"percent":100}`),
			expectedParams:  `{"percent":100}`,
			expectedOutput:  map[string]any{"percent": float64(100)},
		},
		{
			name:            "100を超える割合を拒否する",
			achievementType: "score_count",
			params:          []byte(`{"score":1000000,"percent":100.1}`),
			wantErr:         true,
		},
		{
			name:            "負の割合を拒否する",
			achievementType: "total_score",
			params:          []byte(`{"percent":-0.1}`),
			wantErr:         true,
		},
		{
			name:            "件数と割合の同時指定を拒否する",
			achievementType: "score_count",
			params:          []byte(`{"score":1000000,"count":1,"percent":50}`),
			wantErr:         true,
		},
		{
			name:            "OP値の小数第4位の割合を拒否する",
			achievementType: "overpower_value",
			params:          []byte(`{"percent":50.1234}`),
			wantErr:         true,
		},
		{
			name:            "nullの件数と割合の同時指定を受理する",
			achievementType: "score_count",
			params:          []byte(`{"score":1000000,"count":null,"percent":50}`),
			expectedParams:  `{"score":1000000,"count":null,"percent":50}`,
			expectedOutput:  map[string]any{"score": float64(1000000), "count": nil, "percent": float64(50)},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := &stubGoalRepo{}
			u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

			// When
			out, err := u.Create(context.Background(), 1, &GoalInput{
				Title:             "test",
				AchievementType:   tt.achievementType,
				AchievementParams: goalParamsInput(t, tt.params),
				Attributes:        goalAttributesInput(t, []byte(`{}`)),
			})

			// Then
			if tt.wantErr {
				assert.True(t, errors.Is(err, ErrInvalidAchievementParam))
				return
			}
			require.NoError(t, err)
			require.NotNil(t, out)
			// 保存値と出力値の両方にpercentが残っていることを固定値で確かめる。
			assert.JSONEq(t, tt.expectedParams, goalParamsJSON(t, repo.goal.AchievementParams))
			assert.Equal(t, tt.expectedOutput, goalParamsObject(t, out.AchievementParams))
		})
	}
}

func TestGoalUsecase_CreateGaugeStartValidation(t *testing.T) {
	tests := []struct {
		name            string
		achievementType string
		params          []byte
		gaugeStart      float64
		wantErr         bool
	}{
		{
			name:            "件数系の整数のスタート位置を受理する",
			achievementType: "score_count",
			params:          []byte(`{"score":1000000}`),
			gaugeStart:      50,
		},
		{
			name:            "件数系の小数のスタート位置を拒否する",
			achievementType: "score_count",
			params:          []byte(`{"score":1000000}`),
			gaugeStart:      50.5,
			wantErr:         true,
		},
		{
			name:            "負のスタート位置を拒否する",
			achievementType: "rainbow_count",
			params:          []byte(`{}`),
			gaugeStart:      -1,
			wantErr:         true,
		},
		{
			name:            "平均スコアの理論値をスタート位置として受理する",
			achievementType: "avg_score",
			params:          []byte(`{"score":1010000}`),
			gaugeStart:      1010000,
		},
		{
			name:            "平均スコアの理論値を超えるスタート位置を拒否する",
			achievementType: "avg_score",
			params:          []byte(`{"score":1010000}`),
			gaugeStart:      1010001,
			wantErr:         true,
		},
		{
			name:            "列の上限を超える総スコアのスタート位置を拒否する",
			achievementType: "total_score",
			params:          []byte(`{}`),
			gaugeStart:      10_000_000_000_000,
			wantErr:         true,
		},
		{
			name:            "OP値の小数第3位までのスタート位置を受理する",
			achievementType: "overpower_value",
			params:          []byte(`{}`),
			gaugeStart:      1234.567,
		},
		{
			name:            "OP値の小数第4位のスタート位置を拒否する",
			achievementType: "overpower_value",
			params:          []byte(`{}`),
			gaugeStart:      1234.5678,
			wantErr:         true,
		},
		{
			name:            "16384以上のOP値でも小数第3位までのスタート位置を受理する",
			achievementType: "overpower_value",
			params:          []byte(`{}`),
			gaugeStart:      16384.007,
		},
		{
			name:            "131072以上のOP値でも小数第3位までのスタート位置を受理する",
			achievementType: "overpower_value",
			params:          []byte(`{}`),
			gaugeStart:      131072.02,
		},
		{
			name:            "平均スコアの小数のスタート位置を拒否する",
			achievementType: "avg_score",
			params:          []byte(`{"score":1010000}`),
			gaugeStart:      1007000.5,
			wantErr:         true,
		},
		{
			name:            "OP達成率の小数第4位のスタート位置を拒否する",
			achievementType: "overpower_percent",
			params:          []byte(`{"total":99.8}`),
			gaugeStart:      99.6123,
			wantErr:         true,
		},
		{
			name:            "OP達成率の小数第3位までのスタート位置を受理する",
			achievementType: "overpower_percent",
			params:          []byte(`{"total":99.8}`),
			gaugeStart:      99.6,
		},
		{
			name:            "NaNのスタート位置を拒否する",
			achievementType: "score_count",
			params:          []byte(`{"score":1000000}`),
			gaugeStart:      math.NaN(),
			wantErr:         true,
		},
		{
			name:            "OP達成率の100を超えるスタート位置を拒否する",
			achievementType: "overpower_percent",
			params:          []byte(`{"total":99.8}`),
			gaugeStart:      100.001,
			wantErr:         true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := &stubGoalRepo{}
			u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

			// When
			out, err := u.Create(context.Background(), 1, &GoalInput{
				Title:             "test",
				AchievementType:   tt.achievementType,
				AchievementParams: goalParamsInput(t, tt.params),
				Attributes:        goalAttributesInput(t, []byte(`{}`)),
				GaugeStart:        tt.gaugeStart,
			})

			// Then
			if tt.wantErr {
				assert.ErrorIs(t, err, ErrInvalidGoalGaugeStart)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.gaugeStart, out.GaugeStart)
		})
	}
}

func TestGoalUsecase_CreateGaugeStartPercentageFlag(t *testing.T) {
	tests := []struct {
		name            string
		achievementType string
		params          []byte
		gaugeStart      float64
		expected        bool
	}{
		{
			name:            "スタート位置があれば達成率への適用指定を保存する",
			achievementType: "overpower_percent",
			params:          []byte(`{"total":99.8}`),
			gaugeStart:      99.6,
			expected:        true,
		},
		{
			name:            "スタート位置が0なら達成率への適用指定をfalseに揃える",
			achievementType: "overpower_percent",
			params:          []byte(`{"total":99.8}`),
			gaugeStart:      0,
			expected:        false,
		},
		{
			name:            "割合を表示しない平均スコア目標では達成率への適用指定をfalseに揃える",
			achievementType: "avg_score",
			params:          []byte(`{"score":1008000}`),
			gaugeStart:      1007000,
			expected:        false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := &stubGoalRepo{}
			u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

			// When
			out, err := u.Create(context.Background(), 1, &GoalInput{
				Title:                       "test",
				AchievementType:             tt.achievementType,
				AchievementParams:           goalParamsInput(t, tt.params),
				Attributes:                  goalAttributesInput(t, []byte(`{}`)),
				GaugeStart:                  tt.gaugeStart,
				ApplyGaugeStartToPercentage: true,
			})

			// Then
			require.NoError(t, err)
			assert.Equal(t, tt.expected, repo.goal.ApplyGaugeStartToPercentage)
			assert.Equal(t, tt.expected, out.ApplyGaugeStartToPercentage)
		})
	}
}

func TestGoalUsecase_UpdateOverwritesGaugeStart(t *testing.T) {
	// Given: スタート位置を持つ既存の Goal
	repo := &stubGoalRepo{goal: &entity.Goal{ID: 1, UserID: 1, AchievementTypeID: 8, AchievementParams: storedGoalParams(t, []byte(`{"total":99.8}`)), Attributes: storedGoalAttributes(t, []byte(`{}`)), GaugeStart: 99.5, ApplyGaugeStartToPercentage: true}}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

	// When: 別のスタート位置で更新する
	out, err := u.Update(context.Background(), 1, 1, &GoalInput{
		Title:             "updated",
		AchievementType:   "overpower_percent",
		AchievementParams: goalParamsInput(t, []byte(`{"total":99.8}`)),
		Attributes:        goalAttributesInput(t, []byte(`{}`)),
		GaugeStart:        99.6,
	})

	// Then: 完全上書きのため、省略した適用指定は false になる
	require.NoError(t, err)
	assert.Equal(t, 99.6, repo.goal.GaugeStart)
	assert.False(t, repo.goal.ApplyGaugeStartToPercentage)
	assert.Equal(t, 99.6, out.GaugeStart)
	assert.False(t, out.ApplyGaugeStartToPercentage)
}

func TestGoalUsecase_Update(t *testing.T) {
	// Given: 既存の Goal が存在する状態
	repo := &stubGoalRepo{goal: &entity.Goal{ID: 1, UserID: 1, AchievementTypeID: 2, AchievementParams: storedGoalParams(t, []byte(`{"score":1000000,"count":1}`)), Attributes: storedGoalAttributes(t, []byte(`{}`))}}
	tm := &trackingTM{passedFloor: nil}
	u := NewGoalUsecase(nil, tm, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

	// When: Update を呼び出す
	out, err := u.Update(context.Background(), 1, 1, &GoalInput{
		Title:             "updated",
		AchievementType:   "score_count",
		AchievementParams: goalParamsInput(t, []byte(`{"score":1000000,"count":1}`)),
		Attributes:        goalAttributesInput(t, []byte(`{"diff":4,"genre":1,"ver":20}`)),
	})

	// Then: トランザクションマネージャが使用され、更新された内容が返却される
	require.NoError(t, err)
	require.NotNil(t, out)
	assert.Equal(t, "updated", out.Title)
	assert.Equal(t, "score_count", out.AchievementType)
	assert.True(t, tm.called, "Update は Transactional を経由すべき")
}

func TestGoalUsecase_UpdateSavesConstFilterMode(t *testing.T) {
	// Given: 入力モードを持たない既存の Goal
	repo := &stubGoalRepo{goal: &entity.Goal{ID: 1, UserID: 1, AchievementTypeID: 2, AchievementParams: storedGoalParams(t, []byte(`{"score":1000000,"count":1}`)), Attributes: storedGoalAttributes(t, []byte(`{"const":{"min":13.7,"max":14.2}}`))}}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

	// When: 入力モード付きの属性で更新する
	out, err := u.Update(context.Background(), 1, 1, &GoalInput{
		Title:             "updated",
		AchievementType:   "score_count",
		AchievementParams: goalParamsInput(t, []byte(`{"score":1000000,"count":1}`)),
		Attributes:        goalAttributesInput(t, []byte(`{"const":{"min":14.0,"max":14.9},"const_filter_mode":"level"}`)),
	})

	// Then: 保存値と返却値の両方に入力モードが含まれる
	require.NoError(t, err)
	assert.JSONEq(t, `{"const":{"min":14,"max":14.9},"const_filter_mode":"level"}`, goalAttributesJSON(t, repo.goal.Attributes))
	assert.Equal(t, map[string]any{"const": map[string]any{"min": float64(14), "max": 14.9}, "const_filter_mode": "level"}, goalAttributesObject(t, out.Attributes))
}

func TestGoalUsecase_ListReturnsConstFilterModeAsStored(t *testing.T) {
	// Given: 入力モードを持つ目標と、入力モード追加前に保存した目標
	repo := &stubGoalRepo{goals: []*entity.Goal{
		{ID: 1, UserID: 1, Title: "level", AchievementTypeID: 2, AchievementParams: storedGoalParams(t, []byte(`{"score":1000000,"count":1}`)), Attributes: storedGoalAttributes(t, []byte(`{"const":{"min":14,"max":14.9},"const_filter_mode":"level"}`))},
		{ID: 2, UserID: 1, Title: "legacy", AchievementTypeID: 2, AchievementParams: storedGoalParams(t, []byte(`{"score":1000000,"count":1}`)), Attributes: storedGoalAttributes(t, []byte(`{"const":{"min":13.7,"max":14.2}}`))},
	}}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

	// When
	outs, err := u.List(context.Background(), 1)

	// Then: 入力モードは保存値のまま返し、未設定の目標には補完しない
	require.NoError(t, err)
	require.Len(t, outs, 2)
	assert.Equal(t, map[string]any{"const": map[string]any{"min": float64(14), "max": 14.9}, "const_filter_mode": "level"}, goalAttributesObject(t, outs[0].Attributes))
	assert.Equal(t, map[string]any{"const": map[string]any{"min": 13.7, "max": 14.2}}, goalAttributesObject(t, outs[1].Attributes))
}

func TestGoalUsecase_UpdateReturnsNotFoundWhenGoalMissing(t *testing.T) {
	// Given: 対象 Goal が存在しない
	repo := &stubGoalRepo{}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

	// When
	_, err := u.Update(context.Background(), 1, 999, &GoalInput{
		Title:             "updated",
		AchievementType:   "score_count",
		AchievementParams: goalParamsInput(t, []byte(`{"score":1000000,"count":1}`)),
		Attributes:        goalAttributesInput(t, []byte(`{}`)),
	})

	// Then
	assert.True(t, errors.Is(err, ErrGoalNotFound))
}

func TestGoalUsecase_ListReturnsInternalErrorWhenAchievementTypeMissing(t *testing.T) {
	repo := &stubGoalRepo{goal: &entity.Goal{ID: 1, UserID: 1, Title: "test", AchievementTypeID: 2, AchievementParams: storedGoalParams(t, []byte(`{"score":1000000,"count":1}`)), Attributes: storedGoalAttributes(t, []byte(`{}`))}}
	u := NewGoalUsecase(nil, &stubTM{}, repo, &stubMissingTypeMasterProvider{}, &stubGoalGroupRepo{})
	_, err := u.List(context.Background(), 1)
	assert.True(t, errors.Is(err, ErrInternalError))
}

// TestGoalUsecase_CreateReportsFirstInvalidField は型として解釈できない条件を含む入力でも、
// 従来の検証順（タイトル、成果種別、絞り込み条件、達成条件、スタート位置）でエラーを返すことを検証します。
func TestGoalUsecase_CreateReportsFirstInvalidField(t *testing.T) {
	tests := []struct {
		name            string
		title           string
		achievementType string
		params          []byte
		attributes      []byte
		wantErr         error
	}{
		{name: "タイトルを最初に報告する", achievementType: "unknown", params: []byte(`{"x":1}`), attributes: []byte(`{"x":1}`), wantErr: ErrInvalidGoalTitle},
		{name: "成果種別を条件より先に報告する", title: "test", achievementType: "unknown", params: []byte(`{"x":1}`), attributes: []byte(`{"x":1}`), wantErr: ErrInvalidAchievementType},
		{name: "絞り込み条件を達成条件より先に報告する", title: "test", achievementType: "score_count", params: []byte(`{"x":1}`), attributes: []byte(`{"x":1}`), wantErr: ErrInvalidGoalAttributes},
		{name: "達成条件をスタート位置より先に報告する", title: "test", achievementType: "score_count", params: []byte(`{"x":1}`), attributes: []byte(`{}`), wantErr: ErrInvalidAchievementParam},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			u := NewGoalUsecase(nil, &stubTM{}, &stubGoalRepo{}, &stubGoalMasterProvider{}, &stubGoalGroupRepo{})

			// When
			_, err := u.Create(context.Background(), 1, &GoalInput{
				Title:             tt.title,
				AchievementType:   tt.achievementType,
				AchievementParams: goalParamsInput(t, tt.params),
				Attributes:        goalAttributesInput(t, tt.attributes),
				GaugeStart:        -1,
			})

			// Then
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}
