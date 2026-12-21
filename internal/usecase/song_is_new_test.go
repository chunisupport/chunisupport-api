package usecase

import (
	"context"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestUpdateSongs_IsNew(t *testing.T) {
	tests := []struct {
		name string
		// Given: 更新入力。Then: 同じ値をリポジトリへ渡す
		isNew *bool
	}{
		{name: "指定がない場合は既存値維持としてリポジトリへ渡す", isNew: nil},
		{name: "trueの場合は新曲への更新としてリポジトリへ渡す", isNew: new(true)},
		{name: "falseの場合は新曲でない状態への更新としてリポジトリへ渡す", isNew: new(false)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			mockRepo := new(MockSongRepository)
			mockMasterCache := new(MockSongMasterProvider)
			mockExec := new(MockExecutor)
			mockMasterCache.On("SongMasters").Return(&masterdata.SongMasters{})
			var saved []*repository.SongUpdate
			mockRepo.On("UpdateSongs", mock.Anything, mockExec, mock.Anything).
				Run(func(args mock.Arguments) { saved = args.Get(2).([]*repository.SongUpdate) }).
				Return(nil)
			uc := NewSongUsecase(mockRepo, mockMasterCache, &passthroughTransactionManager{tx: mockExec}, mockExec)

			// When
			err := uc.UpdateSongs(context.Background(), []*UpdateSongInput{{
				DisplayID: "1234567890abcdef",
				Title:     "楽曲",
				Artist:    "アーティスト",
				IsNew:     tt.isNew,
			}})

			// Then
			require.NoError(t, err)
			require.Len(t, saved, 1)
			assert.Equal(t, tt.isNew, saved[0].IsNew)
		})
	}
}
