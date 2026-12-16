package usecase

import (
	"context"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/songcatalog"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/notes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubMissingNotesSongCatalogProvider struct {
	catalog *songcatalog.Catalog
	err     error
}

func (s *stubMissingNotesSongCatalogProvider) Snapshot(ctx context.Context) (*songcatalog.Catalog, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.catalog, nil
}

func (s *stubMissingNotesSongCatalogProvider) Refresh(ctx context.Context) error {
	return s.err
}

func TestMissingNotesChartUsecase_List(t *testing.T) {
	zeroNotes, err := notes.NewNotes(0)
	require.NoError(t, err)
	filledNotes, err := notes.NewNotes(1500)
	require.NoError(t, err)

	jacketA := "jacket_a"
	jacketWE := "jacket_we"
	catalog := songcatalog.New(
		1,
		[]*entity.Song{
			{
				ID:     1,
				Jacket: &jacketA,
				Charts: []*entity.Chart{
					{ID: 10, SongID: 1, DifficultyID: entity.DifficultyIDMaster, Notes: nil},
					{ID: 11, SongID: 1, DifficultyID: entity.DifficultyIDUltima, Notes: &zeroNotes},
					{ID: 12, SongID: 1, DifficultyID: entity.DifficultyIDExpert, Notes: &filledNotes},
				},
			},
		},
		[]*entity.WorldsendSongWithChart{
			{
				Song:  &entity.Song{ID: 2, Jacket: &jacketWE, Charts: []*entity.Chart{}},
				Chart: &entity.WorldsendChart{ID: 20, SongID: 2, Notes: nil},
			},
		},
		nil,
	)

	t.Run("公開中の楽曲カタログからノーツ数不足譜面の一覧を返す", func(t *testing.T) {
		// Given
		uc := NewMissingNotesChartUsecase(&stubMissingNotesSongCatalogProvider{catalog: catalog})

		// When
		got, err := uc.List(context.Background())

		// Then
		require.NoError(t, err)
		assert.Equal(t, []MissingNotesChartOutput{
			{JacketImgID: "jacket_a", Difficulty: "MASTER"},
			{JacketImgID: "jacket_a", Difficulty: "ULTIMA"},
			{JacketImgID: "jacket_we", Difficulty: "WORLDSEND"},
		}, got)
	})

	t.Run("楽曲カタログが未設定の場合は内部エラーを返す", func(t *testing.T) {
		// Given
		uc := NewMissingNotesChartUsecase(nil)

		// When
		got, err := uc.List(context.Background())

		// Then
		assert.Nil(t, got)
		assert.ErrorIs(t, err, ErrInternalError)
	})

	t.Run("カタログ取得が失敗した場合は原因エラーを保持して返す", func(t *testing.T) {
		// Given
		uc := NewMissingNotesChartUsecase(&stubMissingNotesSongCatalogProvider{err: context.Canceled})

		// When
		got, err := uc.List(context.Background())

		// Then
		assert.Nil(t, got)
		assert.ErrorIs(t, err, context.Canceled)
	})
}
