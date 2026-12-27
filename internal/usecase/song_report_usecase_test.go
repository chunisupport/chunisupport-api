package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/displayid"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/master"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/notes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// fakeSongReportRepository は未処理の報告を表示用IDで保持します。
type fakeSongReportRepository struct {
	reports map[displayid.DisplayID]*entity.SongReport
}

func newFakeSongReportRepository(reports ...*entity.SongReport) *fakeSongReportRepository {
	repo := &fakeSongReportRepository{reports: map[displayid.DisplayID]*entity.SongReport{}}
	for _, report := range reports {
		repo.reports[report.DisplayID] = report
	}
	return repo
}

func (r *fakeSongReportRepository) FindAllSummaries(context.Context) ([]*repository.SongReportSummary, error) {
	return nil, nil
}

func (r *fakeSongReportRepository) FindByDisplayIDForUpdate(_ context.Context, _ repository.Executor, displayID displayid.DisplayID) (*entity.SongReport, error) {
	report, ok := r.reports[displayID]
	if !ok {
		return nil, repository.ErrSongReportNotFound
	}
	return report, nil
}

func (r *fakeSongReportRepository) Create(_ context.Context, report *entity.SongReport) error {
	r.reports[report.DisplayID] = report
	return nil
}

func (r *fakeSongReportRepository) Delete(_ context.Context, _ repository.Executor, displayID displayid.DisplayID) error {
	if _, ok := r.reports[displayID]; !ok {
		return repository.ErrSongReportNotFound
	}
	delete(r.reports, displayID)
	return nil
}

const songReportTestID = "00000000000000aa"

func newSongForReportUsecaseTest() *entity.Song {
	return &entity.Song{
		ID:        10,
		DisplayID: "0000000000000010",
		Title:     "楽曲名",
		Charts:    []*entity.Chart{{ID: 100, SongID: 10, DifficultyID: 4, Notes: new(notes.Notes(2017))}},
	}
}

func newWorldsendForReportUsecaseTest() *entity.WorldsendSongWithChart {
	return &entity.WorldsendSongWithChart{
		Song:  &entity.Song{ID: 20, DisplayID: "0000000000000020", Title: "WE楽曲", IsWorldsend: true, Charts: []*entity.Chart{}},
		Chart: &entity.WorldsendChart{ID: 200, SongID: 20},
	}
}

func newSongReportUsecaseForTest(reportRepo repository.SongReportRepository, songRepo *MockSongRepository, worldsendRepo *MockWorldsendChartRepository) SongReportUsecase {
	masterProvider := new(MockSongMasterProvider)
	masterProvider.On("SongMasters").Return(&masterdata.SongMasters{
		Difficulties: map[string]master.ChartDifficulty{"MASTER": {ID: 4, Name: "MASTER", SortOrder: 4}},
	}).Maybe()
	return NewSongReportUsecase(reportRepo, songRepo, worldsendRepo, masterProvider, &passthroughTransactionManager{}, nil, nil)
}

func TestSongReportUsecase_ReportSong(t *testing.T) {
	tests := []struct {
		name string
		// Given
		song  *entity.Song
		input SongReportInput
		// Then
		wantErr error
	}{
		{name: "譜面の項目を報告できる", song: newSongForReportUsecaseTest(), input: SongReportInput{Field: "notes", Difficulty: new("MASTER"), Value: "2018"}},
		{name: "未知の難易度は入力エラー", song: newSongForReportUsecaseTest(), input: SongReportInput{Field: "notes", Difficulty: new("master"), Value: "2018"}, wantErr: ErrInvalidSongReportInput},
		{name: "不正な提案値は入力エラー", song: newSongForReportUsecaseTest(), input: SongReportInput{Field: "notes", Difficulty: new("MASTER"), Value: "abc"}, wantErr: ErrInvalidSongReportInput},
		{
			name:    "削除済みの楽曲は存在しない楽曲として扱う",
			song:    func() *entity.Song { song := newSongForReportUsecaseTest(); song.IsDeleted = true; return song }(),
			input:   SongReportInput{Field: "title", Value: "新しい楽曲名"},
			wantErr: repository.ErrSongNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			reportRepo := newFakeSongReportRepository()
			songRepo := new(MockSongRepository)
			songRepo.On("FindByDisplayID", mock.Anything, mock.Anything, "0000000000000010").Return(tt.song, nil)
			uc := newSongReportUsecaseForTest(reportRepo, songRepo, new(MockWorldsendChartRepository))

			// When
			report, err := uc.ReportSong(context.Background(), 7, "0000000000000010", tt.input)

			// Then
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				assert.Empty(t, reportRepo.reports)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, new(7), report.ReporterUserID)
			assert.Equal(t, new(100), report.ChartID)
			assert.Equal(t, new("2017"), report.ReportedValue)
			assert.Equal(t, report, reportRepo.reports[report.DisplayID])
		})
	}
}

func TestSongReportUsecase_ReportWorldsendSong(t *testing.T) {
	// Given
	reportRepo := newFakeSongReportRepository()
	worldsendRepo := new(MockWorldsendChartRepository)
	worldsendRepo.On("FindByDisplayID", mock.Anything, mock.Anything, "0000000000000020").Return(newWorldsendForReportUsecaseTest(), nil)
	uc := newSongReportUsecaseForTest(reportRepo, new(MockSongRepository), worldsendRepo)

	// When
	report, err := uc.ReportWorldsendSong(context.Background(), 7, "0000000000000020", SongReportInput{Field: "notes", Value: "3028"})

	// Then: 未登録のノーツ数への報告として、WORLD'S END 譜面を対象に保存する
	require.NoError(t, err)
	assert.Equal(t, new(200), report.WorldsendChartID)
	assert.Nil(t, report.ReportedValue)
	assert.Len(t, reportRepo.reports, 1)
}

func TestSongReportUsecase_ReportWorldsendSong_削除済みの楽曲は存在しない楽曲として扱う(t *testing.T) {
	// Given
	reportRepo := newFakeSongReportRepository()
	ws := newWorldsendForReportUsecaseTest()
	ws.Song.IsDeleted = true
	worldsendRepo := new(MockWorldsendChartRepository)
	worldsendRepo.On("FindByDisplayID", mock.Anything, mock.Anything, "0000000000000020").Return(ws, nil)
	uc := newSongReportUsecaseForTest(reportRepo, new(MockSongRepository), worldsendRepo)

	// When
	_, err := uc.ReportWorldsendSong(context.Background(), 7, "0000000000000020", SongReportInput{Field: "notes", Value: "3028"})

	// Then
	assert.ErrorIs(t, err, repository.ErrSongNotFound)
	assert.Empty(t, reportRepo.reports)
}

func TestSongReportUsecase_Accept_通常楽曲の譜面に反映して報告を削除する(t *testing.T) {
	// Given
	report, err := entity.RestoreSongReport(songReportTestID, 10, new(100), nil, "notes", new("2017"), "2018", nil)
	require.NoError(t, err)
	report.SongDisplayID = "0000000000000010"
	reportRepo := newFakeSongReportRepository(report)
	songRepo := new(MockSongRepository)
	songRepo.On("FindByDisplayIDForChange", mock.Anything, mock.Anything, "0000000000000010").Return(newSongForReportUsecaseTest(), nil)
	songRepo.On("Save", mock.Anything, mock.Anything, mock.MatchedBy(func(song *entity.Song) bool {
		return *song.Charts[0].Notes == notes.Notes(2018)
	})).Return(nil)
	uc := newSongReportUsecaseForTest(reportRepo, songRepo, new(MockWorldsendChartRepository))

	// When
	err = uc.Accept(context.Background(), songReportTestID)

	// Then
	require.NoError(t, err)
	songRepo.AssertExpectations(t)
	assert.Empty(t, reportRepo.reports)
}

func TestSongReportUsecase_Accept_WORLD_END譜面に反映して報告を削除する(t *testing.T) {
	// Given
	report, err := entity.RestoreSongReport(songReportTestID, 20, nil, new(200), "notes_designer", nil, "作者", nil)
	require.NoError(t, err)
	report.SongDisplayID = "0000000000000020"
	report.IsWorldsend = true
	reportRepo := newFakeSongReportRepository(report)
	worldsendRepo := new(MockWorldsendChartRepository)
	worldsendRepo.On("FindByDisplayIDForChange", mock.Anything, mock.Anything, "0000000000000020").Return(newWorldsendForReportUsecaseTest(), nil)
	worldsendRepo.On("UpdateSongs", mock.Anything, mock.Anything, mock.MatchedBy(func(updates []*repository.WorldsendUpdate) bool {
		return len(updates) == 1 && *updates[0].Chart.NotesDesigner == "作者"
	})).Return(nil)
	uc := newSongReportUsecaseForTest(reportRepo, new(MockSongRepository), worldsendRepo)

	// When
	err = uc.Accept(context.Background(), songReportTestID)

	// Then
	require.NoError(t, err)
	worldsendRepo.AssertExpectations(t)
	assert.Empty(t, reportRepo.reports)
}

func TestSongReportUsecase_Accept_反映に失敗したら報告を残す(t *testing.T) {
	// Given
	report, err := entity.RestoreSongReport(songReportTestID, 10, nil, nil, "title", new("楽曲名"), "新しい楽曲名", nil)
	require.NoError(t, err)
	report.SongDisplayID = "0000000000000010"
	reportRepo := newFakeSongReportRepository(report)
	songRepo := new(MockSongRepository)
	songRepo.On("FindByDisplayIDForChange", mock.Anything, mock.Anything, "0000000000000010").Return(newSongForReportUsecaseTest(), nil)
	saveErr := errors.New("save failed")
	songRepo.On("Save", mock.Anything, mock.Anything, mock.Anything).Return(saveErr)
	uc := newSongReportUsecaseForTest(reportRepo, songRepo, new(MockWorldsendChartRepository))

	// When
	err = uc.Accept(context.Background(), songReportTestID)

	// Then
	assert.ErrorIs(t, err, saveErr)
	assert.Len(t, reportRepo.reports, 1)
}

func TestSongReportUsecase_Accept_採用できない報告(t *testing.T) {
	tests := []struct {
		name        string
		id          string
		songDeleted bool
		wantErr     error
	}{
		{name: "存在しない報告はエラー", id: "00000000000000bb", wantErr: repository.ErrSongReportNotFound},
		{name: "形式の不正なIDは存在しない報告として扱う", id: "invalid", wantErr: repository.ErrSongReportNotFound},
		{name: "削除済みの楽曲への報告は採用せずに残す", id: songReportTestID, songDeleted: true, wantErr: repository.ErrSongNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			report, err := entity.RestoreSongReport(songReportTestID, 10, nil, nil, "title", new("楽曲名"), "新しい楽曲名", nil)
			require.NoError(t, err)
			report.SongDisplayID = "0000000000000010"
			reportRepo := newFakeSongReportRepository(report)
			song := newSongForReportUsecaseTest()
			song.IsDeleted = tt.songDeleted
			songRepo := new(MockSongRepository)
			songRepo.On("FindByDisplayIDForChange", mock.Anything, mock.Anything, "0000000000000010").Return(song, nil).Maybe()
			uc := newSongReportUsecaseForTest(reportRepo, songRepo, new(MockWorldsendChartRepository))

			// When
			err = uc.Accept(context.Background(), tt.id)

			// Then: Save は呼ばれず、報告は残る
			assert.ErrorIs(t, err, tt.wantErr)
			songRepo.AssertNotCalled(t, "Save", mock.Anything, mock.Anything, mock.Anything)
			assert.Len(t, reportRepo.reports, 1)
		})
	}
}

func TestSongReportUsecase_Reject(t *testing.T) {
	tests := []struct {
		name    string
		id      string
		wantErr error
	}{
		{name: "報告を削除する", id: songReportTestID},
		{name: "存在しない報告はエラー", id: "00000000000000bb", wantErr: repository.ErrSongReportNotFound},
		{name: "形式の不正なIDは存在しない報告として扱う", id: "invalid", wantErr: repository.ErrSongReportNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			report, err := entity.RestoreSongReport(songReportTestID, 10, nil, nil, "title", nil, "楽曲名", nil)
			require.NoError(t, err)
			reportRepo := newFakeSongReportRepository(report)
			uc := newSongReportUsecaseForTest(reportRepo, new(MockSongRepository), new(MockWorldsendChartRepository))

			// When
			err = uc.Reject(context.Background(), tt.id)

			// Then
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				assert.Len(t, reportRepo.reports, 1)
				return
			}
			require.NoError(t, err)
			assert.Empty(t, reportRepo.reports)
		})
	}
}
