package usecase

import (
	"context"
	"fmt"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/master"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestUpdateSongs_入力ミスは入力エラーとして返す(t *testing.T) {
	tests := []struct {
		name string
		// Given: 更新入力とリポジトリの結果
		input   *UpdateSongInput
		repoErr error
		// Then: 期待するエラー
		wantErr error
	}{
		{
			name:    "存在しないジャンル名",
			input:   &UpdateSongInput{DisplayID: "1234567890abcdef", Title: "楽曲", Artist: "アーティスト", Genre: new("UNKNOWN")},
			wantErr: ErrInvalidSongInput,
		},
		{
			name:    "存在しない難易度名",
			input:   &UpdateSongInput{DisplayID: "1234567890abcdef", Title: "楽曲", Artist: "アーティスト", Charts: map[string]*UpdateChartInput{"HARD": {Const: 13.0}}},
			wantErr: ErrInvalidSongInput,
		},
		{
			name:    "楽曲IDの重複",
			input:   &UpdateSongInput{DisplayID: "1234567890abcdef", Title: "楽曲", Artist: "アーティスト"},
			repoErr: fmt.Errorf("%w: display_id=1234567890abcdef", repository.ErrDuplicateDisplayID),
			wantErr: ErrInvalidSongInput,
		},
		{
			name:    "存在しない楽曲IDは楽曲なしのまま返す",
			input:   &UpdateSongInput{DisplayID: "1234567890abcdef", Title: "楽曲", Artist: "アーティスト"},
			repoErr: fmt.Errorf("%w: song with display_id '1234567890abcdef' not found", repository.ErrSongNotFound),
			wantErr: repository.ErrSongNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			mockRepo := new(MockSongRepository)
			mockMasterCache := new(MockSongMasterProvider)
			mockExec := new(MockExecutor)
			mockMasterCache.On("SongMasters").Return(&masterdata.SongMasters{})
			mockRepo.On("UpdateSongs", mock.Anything, mockExec, mock.Anything).Return(tt.repoErr).Maybe()
			uc := NewSongUsecase(mockRepo, mockMasterCache, &passthroughTransactionManager{tx: mockExec}, mockExec)

			// When
			err := uc.UpdateSongs(context.Background(), []*UpdateSongInput{tt.input})

			// Then
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestUpdateSongs_ULTIMA追加ではロック取得した楽曲を更新に共有する(t *testing.T) {
	// Given: ULTIMA 譜面のない既存楽曲
	mockRepo := new(MockSongRepository)
	mockMasterCache := new(MockSongMasterProvider)
	mockExec := new(MockExecutor)
	mockMasterCache.On("SongMasters").Return(&masterdata.SongMasters{Difficulties: map[string]master.ChartDifficulty{
		"ULTIMA": {ID: entity.DifficultyIDUltima, Name: "ULTIMA"},
	}})
	locked := []*entity.Song{{ID: 1, DisplayID: "1234567890abcdef"}}
	mockRepo.On("FindByDisplayIDsForChange", mock.Anything, mockExec, []string{"1234567890abcdef"}).Return(locked, nil).Once()
	mockRepo.On("UpdateLockedSongs", mock.Anything, mockExec, locked, mock.Anything).Return(nil).Once()
	uc := NewSongUsecase(mockRepo, mockMasterCache, &passthroughTransactionManager{tx: mockExec}, mockExec)

	// When
	err := uc.UpdateSongs(context.Background(), []*UpdateSongInput{{
		DisplayID:    "1234567890abcdef",
		Title:        "楽曲",
		Artist:       "アーティスト",
		CreateUltima: true,
		Charts:       map[string]*UpdateChartInput{"ULTIMA": {Const: 14.5}},
	}})

	// Then: 行ロック付きの取得は1回だけで、ロック済みの楽曲がそのまま更新に渡る
	require.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockRepo.AssertNotCalled(t, "UpdateSongs", mock.Anything, mock.Anything, mock.Anything)
	require.Len(t, locked[0].Charts, 1)
	assert.Equal(t, entity.DifficultyIDUltima, locked[0].Charts[0].DifficultyID)
}
