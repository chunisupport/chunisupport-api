package usecase

import (
	"context"
	"fmt"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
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
