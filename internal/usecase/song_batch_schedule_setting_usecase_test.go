package usecase

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/songbatch"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type songBatchScheduleSettingRepositoryStub struct {
	found   *entity.SongBatchScheduleSetting
	findErr error
	saveErr error
	saved   []entity.SongBatchScheduleSetting
}

func (r *songBatchScheduleSettingRepositoryStub) Find(context.Context) (*entity.SongBatchScheduleSetting, error) {
	return r.found, r.findErr
}

func (r *songBatchScheduleSettingRepositoryStub) Save(_ context.Context, setting *entity.SongBatchScheduleSetting) error {
	r.saved = append(r.saved, *setting)
	return r.saveErr
}

func restoreTestSongBatchScheduleSetting(t *testing.T, paused bool, updatedAt time.Time) *entity.SongBatchScheduleSetting {
	t.Helper()
	setting, err := entity.RestoreSongBatchScheduleSetting(entity.SongBatchScheduleSettingID, paused, nil, updatedAt)
	require.NoError(t, err)
	return setting
}

func newTestSongBatchScheduleSettingUsecase(repo *songBatchScheduleSettingRepositoryStub, now time.Time) *SongBatchScheduleSettingUsecase {
	return &SongBatchScheduleSettingUsecase{repo: repo, clock: fixedClock{now: now}, logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

func TestSongBatchScheduleSettingUsecase_Update(t *testing.T) {
	before := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	now := time.Date(2026, 12, 7, 1, 2, 3, 456789123, time.FixedZone("JST", 9*60*60))
	nowUTC := now.UTC().Truncate(time.Microsecond)
	saveErr := errors.New("save failed")
	findErr := errors.New("find failed")
	tests := []struct {
		name string
		// Given
		initialPaused bool
		findErr       error
		saveErr       error
		// When
		paused bool
		// Then
		wantPaused    bool
		wantUpdatedAt time.Time
		wantErr       error
		wantSaves     int
	}{
		{name: "停止にすると保存する", paused: true, wantPaused: true, wantUpdatedAt: nowUTC, wantSaves: 1},
		{name: "再開すると保存する", initialPaused: true, paused: false, wantPaused: false, wantUpdatedAt: nowUTC, wantSaves: 1},
		{name: "同じ状態なら保存しない", initialPaused: true, paused: true, wantPaused: true, wantUpdatedAt: before},
		{name: "読み込みに失敗したらエラーを返す", findErr: findErr, paused: true, wantErr: findErr},
		{name: "保存に失敗したらエラーを返す", saveErr: saveErr, paused: true, wantErr: saveErr, wantSaves: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := &songBatchScheduleSettingRepositoryStub{found: restoreTestSongBatchScheduleSetting(t, tt.initialPaused, before), findErr: tt.findErr, saveErr: tt.saveErr}
			uc := newTestSongBatchScheduleSettingUsecase(repo, now)

			// When
			setting, err := uc.Update(context.Background(), 10, tt.paused)

			// Then
			require.Len(t, repo.saved, tt.wantSaves)
			if tt.wantSaves > 0 {
				assert.Equal(t, new(10), repo.saved[0].UpdatedByUserID)
			}
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, setting)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantPaused, setting.Paused)
			assert.Equal(t, tt.wantUpdatedAt, setting.UpdatedAt)
		})
	}
}

func TestSongBatchScheduleSettingUsecase_ShouldSkipCLIRun(t *testing.T) {
	findErr := errors.New("find failed")
	tests := []struct {
		name string
		// Given
		paused  bool
		findErr error
		req     songbatch.RunRequest
		// Then
		want    bool
		wantErr error
	}{
		{name: "停止中の通常実行はスキップする", paused: true, req: songbatch.NewRunRequest(false, false), want: true},
		{name: "設定を読めなければエラーを返す", findErr: findErr, req: songbatch.NewRunRequest(false, false), wantErr: findErr},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := &songBatchScheduleSettingRepositoryStub{found: restoreTestSongBatchScheduleSetting(t, tt.paused, time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)), findErr: tt.findErr}
			uc := newTestSongBatchScheduleSettingUsecase(repo, time.Now())

			// When
			got, err := uc.ShouldSkipCLIRun(context.Background(), tt.req)

			// Then
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
