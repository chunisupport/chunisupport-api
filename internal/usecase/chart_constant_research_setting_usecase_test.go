package usecase

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type chartConstantResearchSettingRepositoryStub struct {
	found   *entity.ChartConstantResearchSetting
	findErr error
	saveErr error
	saved   []entity.ChartConstantResearchSetting
}

func (r *chartConstantResearchSettingRepositoryStub) Find(context.Context) (*entity.ChartConstantResearchSetting, error) {
	return r.found, r.findErr
}

func (r *chartConstantResearchSettingRepositoryStub) Save(_ context.Context, setting *entity.ChartConstantResearchSetting) error {
	r.saved = append(r.saved, *setting)
	return r.saveErr
}

func restoreTestChartConstantResearchSetting(t *testing.T, enabled bool, updatedAt time.Time) *entity.ChartConstantResearchSetting {
	t.Helper()
	setting, err := entity.RestoreChartConstantResearchSetting(entity.ChartConstantResearchSettingID, enabled, nil, updatedAt)
	require.NoError(t, err)
	return setting
}

func newTestChartConstantResearchSettingUsecase(t *testing.T, repo *chartConstantResearchSettingRepositoryStub, available bool, now time.Time) ChartConstantResearchSettingUsecase {
	t.Helper()
	uc, err := newChartConstantResearchSettingUsecase(context.Background(), repo, available, fixedClock{now: now}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	require.NoError(t, err)
	return uc
}

func TestNewChartConstantResearchSettingUsecase_起動時の状態を読み込む(t *testing.T) {
	// Given
	updatedAt := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	repo := &chartConstantResearchSettingRepositoryStub{found: restoreTestChartConstantResearchSetting(t, true, updatedAt)}

	// When
	uc, err := NewChartConstantResearchSettingUsecase(context.Background(), repo, true)

	// Then
	require.NoError(t, err)
	assert.Equal(t, ChartConstantResearchSettingState{Enabled: true, Available: true, UpdatedAt: updatedAt}, uc.Current())
}

func TestNewChartConstantResearchSettingUsecase_読み込みに失敗したらエラーを返す(t *testing.T) {
	findErr := errors.New("find failed")
	tests := []struct {
		name    string
		repo    *chartConstantResearchSettingRepositoryStub
		wantErr error
	}{
		{name: "Findが失敗", repo: &chartConstantResearchSettingRepositoryStub{findErr: findErr}, wantErr: findErr},
		{name: "Findがnilを返す", repo: &chartConstantResearchSettingRepositoryStub{}, wantErr: ErrInternalError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			uc, err := NewChartConstantResearchSettingUsecase(context.Background(), tt.repo, true)

			// Then
			assert.ErrorIs(t, err, tt.wantErr)
			assert.Nil(t, uc)
		})
	}
}

func TestChartConstantResearchSettingUsecase_Update(t *testing.T) {
	before := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	now := time.Date(2026, 12, 4, 1, 2, 3, 456789123, time.FixedZone("JST", 9*60*60))
	nowUTC := now.UTC().Truncate(time.Microsecond)
	saveErr := errors.New("save failed")
	tests := []struct {
		name string
		// Given
		initialEnabled bool
		available      bool
		saveErr        error
		// When
		enabled bool
		// Then
		want      ChartConstantResearchSettingState
		wantErr   error
		wantSaves int
	}{
		{
			name: "有効にすると保存して公開する", available: true, enabled: true,
			want: ChartConstantResearchSettingState{Enabled: true, Available: true, UpdatedAt: nowUTC}, wantSaves: 1,
		},
		{
			name: "無効にすると保存して公開する", initialEnabled: true, available: true, enabled: false,
			want: ChartConstantResearchSettingState{Enabled: false, Available: true, UpdatedAt: nowUTC}, wantSaves: 1,
		},
		{
			name: "同じ状態なら保存しない", available: true, enabled: false,
			want: ChartConstantResearchSettingState{Enabled: false, Available: true, UpdatedAt: before},
		},
		{
			name: "送信先が未設定なら有効にできない", enabled: true,
			want: ChartConstantResearchSettingState{UpdatedAt: before}, wantErr: ErrChartConstantResearchUnavailable,
		},
		{
			name: "送信先が未設定でも無効にはできる", initialEnabled: true, enabled: false,
			want: ChartConstantResearchSettingState{UpdatedAt: nowUTC}, wantSaves: 1,
		},
		{
			name: "保存に失敗したら公開状態を変えない", available: true, saveErr: saveErr, enabled: true,
			want: ChartConstantResearchSettingState{Available: true, UpdatedAt: before}, wantErr: saveErr, wantSaves: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := &chartConstantResearchSettingRepositoryStub{found: restoreTestChartConstantResearchSetting(t, tt.initialEnabled, before), saveErr: tt.saveErr}
			uc := newTestChartConstantResearchSettingUsecase(t, repo, tt.available, now)

			// When
			state, err := uc.Update(context.Background(), 10, tt.enabled)

			// Then
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tt.want, state)
			}
			assert.Equal(t, tt.want, uc.Current())
			require.Len(t, repo.saved, tt.wantSaves)
			if tt.wantSaves > 0 {
				assert.Equal(t, new(10), repo.saved[0].UpdatedByUserID)
			}
		})
	}
}
