package testutil

import (
	"context"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
)

// MockSongUsecase は楽曲ユースケースのテスト用モックです。
type MockSongUsecase struct {
	GetAllSongsExcludingWorldsendFunc func(ctx context.Context, includeDeleted bool, requesterAccountTypeID *int) ([]*entity.Song, error)
	GetSongByDisplayIDFunc            func(ctx context.Context, displayID string, requesterAccountTypeID *int) (*entity.Song, error)
	GetSongsUpdatedAtFunc             func(ctx context.Context) (*usecase.SongsUpdatedAtOutput, error)
	DeleteUltimaChartFunc             func(ctx context.Context, displayID string) error
	DeleteSongFunc                    func(ctx context.Context, displayID string) error
	RestoreSongFunc                   func(ctx context.Context, displayID string) error
	UpdateSongsFunc                   func(ctx context.Context, requests []*usecase.UpdateSongInput) error
	UpdateChartConstantFunc           func(ctx context.Context, input usecase.UpdateChartConstantInput) (*entity.Song, error)
	CalcSongMaxOPFunc                 func(song *entity.Song) float64
	CreateSongFunc                    func(ctx context.Context, input *usecase.CreateSongInput) (*entity.Song, error)
}

func (m *MockSongUsecase) GetAllSongsExcludingWorldsend(ctx context.Context, includeDeleted bool, requesterAccountTypeID *int) ([]*entity.Song, error) {
	if m.GetAllSongsExcludingWorldsendFunc != nil {
		return m.GetAllSongsExcludingWorldsendFunc(ctx, includeDeleted, requesterAccountTypeID)
	}
	return nil, nil
}

func (m *MockSongUsecase) GetSongByDisplayID(ctx context.Context, displayID string, requesterAccountTypeID *int) (*entity.Song, error) {
	if m.GetSongByDisplayIDFunc != nil {
		return m.GetSongByDisplayIDFunc(ctx, displayID, requesterAccountTypeID)
	}
	return nil, nil
}

func (m *MockSongUsecase) GetSongsUpdatedAt(ctx context.Context) (*usecase.SongsUpdatedAtOutput, error) {
	if m.GetSongsUpdatedAtFunc != nil {
		return m.GetSongsUpdatedAtFunc(ctx)
	}
	return nil, nil
}

func (m *MockSongUsecase) DeleteSong(ctx context.Context, displayID string) error {
	if m.DeleteSongFunc != nil {
		return m.DeleteSongFunc(ctx, displayID)
	}
	return nil
}

func (m *MockSongUsecase) DeleteUltimaChart(ctx context.Context, displayID string) error {
	if m.DeleteUltimaChartFunc != nil {
		return m.DeleteUltimaChartFunc(ctx, displayID)
	}
	return nil
}

func (m *MockSongUsecase) RestoreSong(ctx context.Context, displayID string) error {
	if m.RestoreSongFunc != nil {
		return m.RestoreSongFunc(ctx, displayID)
	}
	return nil
}

func (m *MockSongUsecase) UpdateSongs(ctx context.Context, requests []*usecase.UpdateSongInput) error {
	if m.UpdateSongsFunc != nil {
		return m.UpdateSongsFunc(ctx, requests)
	}
	return nil
}

func (m *MockSongUsecase) UpdateChartConstant(ctx context.Context, input usecase.UpdateChartConstantInput) (*entity.Song, error) {
	if m.UpdateChartConstantFunc != nil {
		return m.UpdateChartConstantFunc(ctx, input)
	}
	return nil, nil
}

func (m *MockSongUsecase) CalcSongMaxOP(song *entity.Song) float64 {
	if m.CalcSongMaxOPFunc != nil {
		return m.CalcSongMaxOPFunc(song)
	}
	if song == nil {
		return 0
	}
	return 90
}

func (m *MockSongUsecase) CreateSong(ctx context.Context, input *usecase.CreateSongInput) (*entity.Song, error) {
	if m.CreateSongFunc != nil {
		return m.CreateSongFunc(ctx, input)
	}
	return nil, nil
}
