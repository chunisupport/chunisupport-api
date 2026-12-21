package repository

import (
	"context"
	"testing"

	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSongRepository_UpdateSongs_IsNew(t *testing.T) {
	tests := []struct {
		name string
		// Given: DISPLAY001 の更新内容。DISPLAY002 は常に指定なしで同時に更新する
		isNew *bool
		// Then: 永続化される値（初期値はどちらも true）
		expectedSong1 bool
		expectedSong2 bool
	}{
		{
			name:          "falseを指定した楽曲はfalseで更新し、指定がない楽曲は既存値を維持する",
			isNew:         new(false),
			expectedSong1: false,
			expectedSong2: true,
		},
		{
			name:          "すべての楽曲で指定がない場合は既存値を維持する",
			isNew:         nil,
			expectedSong1: true,
			expectedSong2: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			db := setupTestDB(t)
			defer db.Close()
			insertSongsForUnlockRequiredTest(t, db, false)
			_, err := db.Exec(`UPDATE songs SET is_new = 1`)
			require.NoError(t, err)
			repo := &songRepository{db: db}

			// When
			err = repo.UpdateSongs(context.Background(), db, []*domainrepo.SongUpdate{
				{Song: newSongForUnlockRequiredTest("DISPLAY001"), IsNew: tt.isNew},
				{Song: newSongForUnlockRequiredTest("DISPLAY002")},
			})

			// Then
			require.NoError(t, err)
			for displayID, expected := range map[string]bool{"DISPLAY001": tt.expectedSong1, "DISPLAY002": tt.expectedSong2} {
				var isNew bool
				require.NoError(t, db.Get(&isNew, `SELECT is_new FROM songs WHERE display_id = ?`, displayID))
				assert.Equal(t, expected, isNew, displayID)
			}
		})
	}
}
