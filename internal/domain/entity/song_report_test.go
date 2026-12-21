package entity

import (
	"strings"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/vo/notes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testSongReportID = "00000000000000aa"

func newSongForReportTest() *Song {
	designer := "譜面作者"
	return &Song{
		ID:        10,
		DisplayID: "0000000000000010",
		Title:     "楽曲名",
		Charts: []*Chart{
			{ID: 100, SongID: 10, DifficultyID: 4, Notes: new(notes.Notes(2017)), NotesDesigner: &designer},
			{ID: 101, SongID: 10, DifficultyID: 3},
			{ID: 102, SongID: 10, DifficultyID: DifficultyIDBasic},
			{ID: 103, SongID: 10, DifficultyID: DifficultyIDAdvanced},
		},
	}
}

func newWorldsendForReportTest() *WorldsendSongWithChart {
	return &WorldsendSongWithChart{
		Song:  &Song{ID: 20, DisplayID: "0000000000000020", Title: "WE楽曲", IsWorldsend: true, Charts: []*Chart{}},
		Chart: &WorldsendChart{ID: 200, SongID: 20, Notes: new(notes.Notes(3028))},
	}
}

func TestNewSongReportForSong(t *testing.T) {
	master := 4
	expert := 3
	tests := []struct {
		name string
		// Given
		field        string
		difficultyID *int
		value        string
		// Then
		wantChartID       *int
		wantReportedValue *string
		wantProposedValue string
		wantErr           error
	}{
		{
			name:              "楽曲名は譜面を持たず現在の楽曲名を記録する",
			field:             "title",
			value:             " 新しい楽曲名 ",
			wantReportedValue: new("楽曲名"),
			wantProposedValue: "新しい楽曲名",
		},
		{
			name:              "ノーツ数は対象譜面と登録済みのノーツ数を記録し、提案値を正規化する",
			field:             "notes",
			difficultyID:      &master,
			value:             "02018",
			wantChartID:       new(100),
			wantReportedValue: new("2017"),
			wantProposedValue: "2018",
		},
		{
			name:              "未登録の譜面製作者は報告時の値をNULLにする",
			field:             "notes_designer",
			difficultyID:      &expert,
			value:             "新しい作者",
			wantChartID:       new(101),
			wantProposedValue: "新しい作者",
		},
		{name: "未知の項目はエラー", field: "bpm", value: "200", wantErr: ErrSongReportFieldInvalid},
		{name: "楽曲名に難易度を指定するとエラー", field: "title", difficultyID: &master, value: "新しい楽曲名", wantErr: ErrSongReportTargetInvalid},
		{name: "譜面の項目に難易度がないとエラー", field: "notes", value: "2018", wantErr: ErrSongReportTargetInvalid},
		{name: "BASICの譜面製作者は存在しないためエラー", field: "notes_designer", difficultyID: new(DifficultyIDBasic), value: "作者", wantErr: ErrSongReportTargetInvalid},
		{name: "ADVANCEDの譜面製作者は存在しないためエラー", field: "notes_designer", difficultyID: new(DifficultyIDAdvanced), value: "作者", wantErr: ErrSongReportTargetInvalid},
		{name: "存在しない難易度の譜面はエラー", field: "notes", difficultyID: new(5), value: "2018", wantErr: ErrChartNotFound},
		{name: "空の楽曲名はエラー", field: "title", value: "  ", wantErr: ErrSongReportValueInvalid},
		{name: "300文字を超える楽曲名はエラー", field: "title", value: strings.Repeat("あ", 301), wantErr: ErrSongReportValueInvalid},
		{name: "数値でないノーツ数はエラー", field: "notes", difficultyID: &master, value: "abc", wantErr: ErrSongReportValueInvalid},
		{name: "0のノーツ数は未登録を表すためエラー", field: "notes", difficultyID: &master, value: "0", wantErr: ErrSongReportValueInvalid},
		{name: "100文字を超える譜面製作者はエラー", field: "notes_designer", difficultyID: &master, value: strings.Repeat("あ", 101), wantErr: ErrSongReportValueInvalid},
		{name: "現在の値と同じ提案はエラー", field: "notes", difficultyID: &master, value: "2017", wantErr: ErrSongReportValueUnchanged},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			song := newSongForReportTest()
			reporter := 7

			// When
			report, err := NewSongReportForSong(testSongReportID, song, tt.field, tt.difficultyID, tt.value, &reporter)

			// Then
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testSongReportID, report.DisplayID.String())
			assert.Equal(t, 10, report.SongID)
			assert.Equal(t, tt.wantChartID, report.ChartID)
			assert.Nil(t, report.WorldsendChartID)
			assert.Equal(t, SongReportField(tt.field), report.Field)
			assert.Equal(t, tt.wantReportedValue, report.ReportedValue)
			assert.Equal(t, tt.wantProposedValue, report.ProposedValue)
			assert.Equal(t, &reporter, report.ReporterUserID)
		})
	}
}

func TestNewSongReportForWorldsend(t *testing.T) {
	tests := []struct {
		name string
		// Given
		field string
		value string
		// Then
		wantWorldsendChartID *int
		wantReportedValue    *string
		wantErr              error
	}{
		{name: "楽曲名は譜面を持たない", field: "title", value: "新しい楽曲名", wantReportedValue: new("WE楽曲")},
		{name: "ノーツ数はWORLD'S END譜面を対象にする", field: "notes", value: "3029", wantWorldsendChartID: new(200), wantReportedValue: new("3028")},
		{name: "現在の値と同じ提案はエラー", field: "notes", value: "3028", wantErr: ErrSongReportValueUnchanged},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			report, err := NewSongReportForWorldsend(testSongReportID, newWorldsendForReportTest(), tt.field, tt.value, nil)

			// Then
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, 20, report.SongID)
			assert.Nil(t, report.ChartID)
			assert.Equal(t, tt.wantWorldsendChartID, report.WorldsendChartID)
			assert.Equal(t, tt.wantReportedValue, report.ReportedValue)
			assert.Nil(t, report.ReporterUserID)
		})
	}
}

func TestRestoreSongReport(t *testing.T) {
	tests := []struct {
		name             string
		displayID        string
		chartID          *int
		worldsendChartID *int
		field            string
		proposedValue    string
		wantErr          bool
	}{
		{name: "楽曲の項目を復元できる", displayID: testSongReportID, field: "title", proposedValue: "楽曲名"},
		{name: "通常譜面の項目を復元できる", displayID: testSongReportID, chartID: new(100), field: "notes", proposedValue: "2018"},
		{name: "WORLD'S END譜面の項目を復元できる", displayID: testSongReportID, worldsendChartID: new(200), field: "notes_designer", proposedValue: "作者"},
		{name: "不正なIDはエラー", displayID: "invalid", field: "title", proposedValue: "楽曲名", wantErr: true},
		{name: "未知の項目はエラー", displayID: testSongReportID, field: "bpm", proposedValue: "200", wantErr: true},
		{name: "譜面IDを持つ楽曲の項目はエラー", displayID: testSongReportID, chartID: new(100), field: "title", proposedValue: "楽曲名", wantErr: true},
		{name: "譜面IDを両方持つ譜面の項目はエラー", displayID: testSongReportID, chartID: new(100), worldsendChartID: new(200), field: "notes", proposedValue: "2018", wantErr: true},
		{name: "不正な提案値はエラー", displayID: testSongReportID, chartID: new(100), field: "notes", proposedValue: "-1", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			_, err := RestoreSongReport(tt.displayID, 10, tt.chartID, tt.worldsendChartID, tt.field, nil, tt.proposedValue, nil)

			// Then
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestSongReport_ApplyToSong(t *testing.T) {
	tests := []struct {
		name    string
		chartID *int
		field   string
		value   string
		// Then
		assertSong func(t *testing.T, song *Song)
		wantErr    error
	}{
		{
			name:  "楽曲名を反映する",
			field: "title",
			value: "新しい楽曲名",
			assertSong: func(t *testing.T, song *Song) {
				assert.Equal(t, "新しい楽曲名", song.Title)
			},
		},
		{
			name:    "対象譜面のノーツ数だけを反映する",
			chartID: new(101),
			field:   "notes",
			value:   "1500",
			assertSong: func(t *testing.T, song *Song) {
				assert.Equal(t, new(notes.Notes(1500)), song.Charts[1].Notes)
				assert.Equal(t, new(notes.Notes(2017)), song.Charts[0].Notes)
			},
		},
		{
			name:    "譜面製作者を反映する",
			chartID: new(100),
			field:   "notes_designer",
			value:   "新しい作者",
			assertSong: func(t *testing.T, song *Song) {
				assert.Equal(t, new("新しい作者"), song.Charts[0].NotesDesigner)
			},
		},
		{name: "楽曲にない譜面はエラー", chartID: new(999), field: "notes", value: "1500", wantErr: ErrChartNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			song := newSongForReportTest()
			report, err := RestoreSongReport(testSongReportID, song.ID, tt.chartID, nil, tt.field, nil, tt.value, nil)
			require.NoError(t, err)

			// When
			err = report.ApplyToSong(song)

			// Then
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			tt.assertSong(t, song)
		})
	}
}

func TestSongReport_ApplyToSong_WORLD_END譜面の報告はエラー(t *testing.T) {
	// Given
	report, err := RestoreSongReport(testSongReportID, 10, nil, new(200), "notes", nil, "1500", nil)
	require.NoError(t, err)

	// When
	err = report.ApplyToSong(newSongForReportTest())

	// Then
	assert.ErrorIs(t, err, ErrSongReportTargetInvalid)
}

func TestSongReport_ApplyToWorldsend(t *testing.T) {
	tests := []struct {
		name             string
		worldsendChartID *int
		field            string
		value            string
		assertSong       func(t *testing.T, ws *WorldsendSongWithChart)
		wantErr          error
	}{
		{
			name:  "楽曲名を反映する",
			field: "title",
			value: "新しい楽曲名",
			assertSong: func(t *testing.T, ws *WorldsendSongWithChart) {
				assert.Equal(t, "新しい楽曲名", ws.Song.Title)
			},
		},
		{
			name:             "ノーツ数を反映する",
			worldsendChartID: new(200),
			field:            "notes",
			value:            "3029",
			assertSong: func(t *testing.T, ws *WorldsendSongWithChart) {
				assert.Equal(t, new(notes.Notes(3029)), ws.Chart.Notes)
			},
		},
		{name: "別の譜面への報告はエラー", worldsendChartID: new(999), field: "notes", value: "3029", wantErr: ErrChartNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			ws := newWorldsendForReportTest()
			report, err := RestoreSongReport(testSongReportID, ws.Song.ID, nil, tt.worldsendChartID, tt.field, nil, tt.value, nil)
			require.NoError(t, err)

			// When
			err = report.ApplyToWorldsend(ws)

			// Then
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			tt.assertSong(t, ws)
		})
	}
}

func TestNewSongReportForSong_登録値の表し方(t *testing.T) {
	// Given: ノーツ数が0（未登録扱い）で、譜面製作者の登録値の前後に空白がある譜面
	song := newSongForReportTest()
	song.Charts[0].Notes = new(notes.Notes(0))
	song.Charts[0].NotesDesigner = new(" 譜面作者 ")
	master := 4

	// When
	notesReport, notesErr := NewSongReportForSong(testSongReportID, song, "notes", &master, "2017", nil)
	_, designerErr := NewSongReportForSong(testSongReportID, song, "notes_designer", &master, "譜面作者", nil)

	// Then: ノーツ数0は報告時の値をNULLにし、空白だけが異なる提案は同じ値として拒否する
	require.NoError(t, notesErr)
	assert.Nil(t, notesReport.ReportedValue)
	assert.ErrorIs(t, designerErr, ErrSongReportValueUnchanged)
}
