package songcatalog

import (
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/service"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/chartconstant"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/notes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestCatalog() *Catalog {
	updatedAt := time.Date(2026, time.November, 13, 10, 0, 0, 0, time.UTC)
	songs := []*entity.Song{
		{ID: 1, DisplayID: "active", Charts: []*entity.Chart{{ID: 10, SongID: 1, DifficultyID: entity.DifficultyIDMaster}}},
		{ID: 2, DisplayID: "deleted", IsDeleted: true, Charts: []*entity.Chart{{ID: 20, SongID: 2}}},
	}
	worldsendSongs := []*entity.WorldsendSongWithChart{
		{Song: &entity.Song{ID: 3, DisplayID: "we-active", Charts: []*entity.Chart{}}, Chart: &entity.WorldsendChart{ID: 30, SongID: 3}},
		{Song: &entity.Song{ID: 4, DisplayID: "we-deleted", IsDeleted: true, Charts: []*entity.Chart{}}, Chart: &entity.WorldsendChart{ID: 40, SongID: 4}},
	}
	return New(7, songs, worldsendSongs, &updatedAt)
}

func TestCatalog_Songs(t *testing.T) {
	tests := []struct {
		name           string
		includeDeleted bool
		expected       []string
	}{
		{name: "削除済みを除くと有効な楽曲だけを返す", includeDeleted: false, expected: []string{"active"}},
		{name: "削除済みを含めると全楽曲を元の順で返す", includeDeleted: true, expected: []string{"active", "deleted"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			catalog := newTestCatalog()

			// When
			songs := catalog.Songs(tt.includeDeleted)

			// Then
			actual := make([]string, 0, len(songs))
			for _, song := range songs {
				actual = append(actual, song.DisplayID)
			}
			assert.Equal(t, tt.expected, actual)
		})
	}
}

func TestCatalog_WorldsendSongs(t *testing.T) {
	tests := []struct {
		name           string
		includeDeleted bool
		expected       []string
	}{
		{name: "削除済みを除くと有効な楽曲だけを返す", includeDeleted: false, expected: []string{"we-active"}},
		{name: "削除済みを含めると全楽曲を元の順で返す", includeDeleted: true, expected: []string{"we-active", "we-deleted"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			catalog := newTestCatalog()

			// When
			songs := catalog.WorldsendSongs(tt.includeDeleted)

			// Then
			actual := make([]string, 0, len(songs))
			for _, song := range songs {
				actual = append(actual, song.Song.DisplayID)
			}
			assert.Equal(t, tt.expected, actual)
		})
	}
}

func TestCatalog_取得結果を変更しても共有データは汚染されない(t *testing.T) {
	// Given
	catalog := newTestCatalog()

	// When
	songs := catalog.Songs(true)
	songs[0].Title = "変更"
	songs[0].Charts[0].IsConstUnknown = true
	songs[0] = nil
	worldsendSongs := catalog.WorldsendSongs(true)
	worldsendSongs[0].Song.Title = "変更"
	worldsendSongs[0].Chart.SongID = 999
	updatedAt := catalog.UpdatedAt()
	*updatedAt = time.Time{}

	// Then
	again := catalog.Songs(true)
	require.NotNil(t, again[0])
	assert.Empty(t, again[0].Title)
	assert.False(t, again[0].Charts[0].IsConstUnknown)
	againWorldsend := catalog.WorldsendSongs(true)
	assert.Empty(t, againWorldsend[0].Song.Title)
	assert.Equal(t, 3, againWorldsend[0].Chart.SongID)
	assert.Equal(t, time.Date(2026, time.November, 13, 10, 0, 0, 0, time.UTC), *catalog.UpdatedAt())
}

func TestNew_構築に渡した値を後から変更しても公開データは変わらない(t *testing.T) {
	// Given
	songs := []*entity.Song{{ID: 1, DisplayID: "song", Charts: []*entity.Chart{}}}
	worldsendSongs := []*entity.WorldsendSongWithChart{{Song: &entity.Song{ID: 2, DisplayID: "we", Charts: []*entity.Chart{}}, Chart: &entity.WorldsendChart{ID: 20}}}
	updatedAt := time.Date(2026, time.November, 13, 10, 0, 0, 0, time.UTC)

	// When
	catalog := New(1, songs, worldsendSongs, &updatedAt)
	songs[0].DisplayID = "changed"
	worldsendSongs[0].Song.DisplayID = "changed"
	updatedAt = time.Time{}

	// Then
	assert.Equal(t, "song", catalog.Songs(false)[0].DisplayID)
	assert.Equal(t, "we", catalog.WorldsendSongs(false)[0].Song.DisplayID)
	assert.Equal(t, time.Date(2026, time.November, 13, 10, 0, 0, 0, time.UTC), *catalog.UpdatedAt())
}

func TestCatalog_RevisionとUpdatedAt(t *testing.T) {
	// Given
	catalog := newTestCatalog()
	empty := New(0, nil, nil, nil)

	// When / Then
	assert.Equal(t, uint64(7), catalog.Revision())
	assert.Nil(t, empty.UpdatedAt())
	assert.Empty(t, empty.Songs(true))
	assert.Empty(t, empty.WorldsendSongs(true))
}

func TestNew_楽曲IDの昇順に並べ替えて保持する(t *testing.T) {
	// Given
	songs := []*entity.Song{
		{ID: 2, DisplayID: "song2", Charts: []*entity.Chart{}},
		{ID: 1, DisplayID: "song1", Charts: []*entity.Chart{}},
	}
	worldsendSongs := []*entity.WorldsendSongWithChart{
		{Song: &entity.Song{ID: 4, DisplayID: "we4", Charts: []*entity.Chart{}}, Chart: &entity.WorldsendChart{ID: 40}},
		{Song: &entity.Song{ID: 3, DisplayID: "we3", Charts: []*entity.Chart{}}, Chart: &entity.WorldsendChart{ID: 30}},
	}

	// When
	catalog := New(1, songs, worldsendSongs, nil)

	// Then
	actualSongs := catalog.Songs(true)
	require.Len(t, actualSongs, 2)
	assert.Equal(t, []string{"song1", "song2"}, []string{actualSongs[0].DisplayID, actualSongs[1].DisplayID})
	actualWorldsend := catalog.WorldsendSongs(true)
	require.Len(t, actualWorldsend, 2)
	assert.Equal(t, []string{"we3", "we4"}, []string{actualWorldsend[0].Song.DisplayID, actualWorldsend[1].Song.DisplayID})
}

func TestCatalog_OverpowerDenominator(t *testing.T) {
	// Given: ULTIMA付きの楽曲、通常譜面のみの楽曲、削除済み楽曲
	newChart := func(songID, difficultyID int, value float64) *entity.Chart {
		constant, err := chartconstant.NewChartConstant(value)
		require.NoError(t, err)
		return &entity.Chart{SongID: songID, DifficultyID: difficultyID, Const: constant}
	}
	songs := []*entity.Song{
		{ID: 1, Charts: []*entity.Chart{newChart(1, entity.DifficultyIDMaster, 13.0), newChart(1, entity.DifficultyIDUltima, 15.0)}},
		{ID: 2, Charts: []*entity.Chart{newChart(2, entity.DifficultyIDMaster, 14.0)}},
		{ID: 3, IsDeleted: true, Charts: []*entity.Chart{newChart(3, entity.DifficultyIDMaster, 15.5)}},
	}

	// When
	catalog := New(1, songs, nil, nil)

	// Then
	got := map[int]SongMaxOverpower{}
	for songID, maxOP := range catalog.SongMaxOverpowers() {
		got[songID] = maxOP
	}
	assert.Equal(t, map[int]SongMaxOverpower{
		1: {All: service.CalcSongMaxOP(15.0), WithoutUltima: service.CalcSongMaxOP(13.0)},
		2: {All: service.CalcSongMaxOP(14.0), WithoutUltima: service.CalcSongMaxOP(14.0)},
	}, got)
	assert.InDelta(t, service.CalcSongMaxOP(15.0)+service.CalcSongMaxOP(14.0), catalog.OverpowerTotal(), 1e-9)
}

func TestCatalog_MissingNotesCharts(t *testing.T) {
	zeroNotes, err := notes.NewNotes(0)
	require.NoError(t, err)
	filledNotes, err := notes.NewNotes(2017)
	require.NoError(t, err)

	jacketA := "jacket_a"
	jacketB := "jacket_b"
	jacketDeleted := "jacket_deleted"
	jacketBlank := "   "
	jacketWE1 := "jacket_we_1"
	jacketWE2 := "jacket_we_2"
	jacketWEDeleted := "jacket_we_deleted"

	// Given
	songs := []*entity.Song{
		{
			ID:     1,
			Jacket: &jacketA,
			Charts: []*entity.Chart{
				// 難易度IDの並びが昇順でなくても、出力は難易度ID昇順になる
				{ID: 14, SongID: 1, DifficultyID: entity.DifficultyIDUltima, Notes: &zeroNotes},
				{ID: 11, SongID: 1, DifficultyID: entity.DifficultyIDBasic, Notes: nil},
				{ID: 12, SongID: 1, DifficultyID: entity.DifficultyIDAdvanced, Notes: &filledNotes},
				{ID: 13, SongID: 1, DifficultyID: entity.DifficultyIDMaster, Notes: nil},
			},
		},
		{
			ID:     2,
			Jacket: &jacketB,
			Charts: []*entity.Chart{
				{ID: 21, SongID: 2, DifficultyID: entity.DifficultyIDExpert, Notes: &filledNotes},
			},
		},
		{
			ID:        3,
			IsDeleted: true,
			Jacket:    &jacketDeleted,
			Charts: []*entity.Chart{
				{ID: 31, SongID: 3, DifficultyID: entity.DifficultyIDMaster, Notes: nil},
			},
		},
		{
			ID:     4,
			Jacket: nil,
			Charts: []*entity.Chart{
				{ID: 41, SongID: 4, DifficultyID: entity.DifficultyIDMaster, Notes: nil},
			},
		},
		{
			ID:     5,
			Jacket: &jacketBlank,
			Charts: []*entity.Chart{
				{ID: 51, SongID: 5, DifficultyID: entity.DifficultyIDMaster, Notes: nil},
			},
		},
	}
	worldsendSongs := []*entity.WorldsendSongWithChart{
		{
			Song:  &entity.Song{ID: 10, Jacket: &jacketWE1, Charts: []*entity.Chart{}},
			Chart: &entity.WorldsendChart{ID: 100, SongID: 10, Notes: nil},
		},
		{
			Song:  &entity.Song{ID: 11, Jacket: &jacketWE2, Charts: []*entity.Chart{}},
			Chart: &entity.WorldsendChart{ID: 110, SongID: 11, Notes: &zeroNotes},
		},
		{
			Song:  &entity.Song{ID: 12, Jacket: &jacketB, Charts: []*entity.Chart{}},
			Chart: &entity.WorldsendChart{ID: 120, SongID: 12, Notes: &filledNotes},
		},
		{
			Song:  &entity.Song{ID: 13, IsDeleted: true, Jacket: &jacketWEDeleted, Charts: []*entity.Chart{}},
			Chart: &entity.WorldsendChart{ID: 130, SongID: 13, Notes: nil},
		},
	}

	// When
	catalog := New(1, songs, worldsendSongs, nil)
	got := catalog.MissingNotesCharts()

	// Then
	assert.Equal(t, []MissingNotesChart{
		{JacketImgID: "jacket_a", Difficulty: "BASIC"},
		{JacketImgID: "jacket_a", Difficulty: "MASTER"},
		{JacketImgID: "jacket_a", Difficulty: "ULTIMA"},
		{JacketImgID: "jacket_we_1", Difficulty: "WORLDSEND"},
		{JacketImgID: "jacket_we_2", Difficulty: "WORLDSEND"},
	}, got)

	// 取得結果を書き換えても共有データが汚染されない
	got[0].JacketImgID = "mutated"
	assert.Equal(t, "jacket_a", catalog.MissingNotesCharts()[0].JacketImgID)

	// 該当なしの場合は非nilの空スライスを返す
	emptyCatalog := New(2, nil, nil, nil)
	emptyGot := emptyCatalog.MissingNotesCharts()
	assert.NotNil(t, emptyGot)
	assert.Empty(t, emptyGot)
}

func TestCatalog_SongByDisplayIDとWorldsendSongByDisplayID(t *testing.T) {
	// Given
	catalog := newTestCatalog()

	// When / Then: 通常楽曲の検索と削除済み除外、複製の独立性
	song, ok := catalog.SongByDisplayID("active", false)
	require.True(t, ok)
	assert.Equal(t, "active", song.DisplayID)
	song.Title = "変更"
	songAgain, ok := catalog.SongByDisplayID("active", false)
	require.True(t, ok)
	assert.Empty(t, songAgain.Title)

	_, ok = catalog.SongByDisplayID("deleted", false)
	assert.False(t, ok)
	deletedSong, ok := catalog.SongByDisplayID("deleted", true)
	require.True(t, ok)
	assert.Equal(t, "deleted", deletedSong.DisplayID)
	_, ok = catalog.SongByDisplayID("unknown", true)
	assert.False(t, ok)

	// When / Then: WORLD'S END楽曲の検索と削除済み除外、複製の独立性
	weSong, ok := catalog.WorldsendSongByDisplayID("we-active", false)
	require.True(t, ok)
	assert.Equal(t, "we-active", weSong.Song.DisplayID)
	weSong.Song.Title = "変更"
	weAgain, ok := catalog.WorldsendSongByDisplayID("we-active", false)
	require.True(t, ok)
	assert.Empty(t, weAgain.Song.Title)

	_, ok = catalog.WorldsendSongByDisplayID("we-deleted", false)
	assert.False(t, ok)
	deletedWE, ok := catalog.WorldsendSongByDisplayID("we-deleted", true)
	require.True(t, ok)
	assert.Equal(t, "we-deleted", deletedWE.Song.DisplayID)
	_, ok = catalog.WorldsendSongByDisplayID("unknown", true)
	assert.False(t, ok)
}
