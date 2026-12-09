package usecase

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewSystemMaintenanceUsecase_起動時の状態を読み込む(t *testing.T) {
	// Given
	updatedAt := time.Date(2026, time.July, 26, 3, 0, 0, 0, time.UTC)
	initial := mustRestoreSystemMaintenance(t, true, "データ更新中です", new(10), updatedAt)
	repo := &systemMaintenanceRepositoryStub{found: initial}

	// When
	maintenanceUsecase, err := NewSystemMaintenanceUsecase(context.Background(), repo)

	// Then
	require.NoError(t, err)
	assert.Equal(t, 1, repo.findCalls)
	assert.Equal(t, MaintenanceState{
		Enabled:   true,
		Comment:   "データ更新中です",
		UpdatedAt: updatedAt,
	}, maintenanceUsecase.Current())

	initial.Enabled = false
	initial.UpdatedAt = updatedAt.Add(time.Hour)
	assert.True(t, maintenanceUsecase.Current().Enabled)
	assert.Equal(t, updatedAt, maintenanceUsecase.Current().UpdatedAt)
	assert.Equal(t, 1, repo.findCalls)
}

func TestNewSystemMaintenanceUsecase_初期化失敗を返す(t *testing.T) {
	findErr := errors.New("find failed")
	tests := []struct {
		name    string
		repo    repository.SystemMaintenanceRepository
		wantErr error
	}{
		{
			name:    "リポジトリがnil",
			wantErr: ErrInternalError,
		},
		{
			name:    "Findが失敗",
			repo:    &systemMaintenanceRepositoryStub{findErr: findErr},
			wantErr: findErr,
		},
		{
			name:    "Findがnilを返す",
			repo:    &systemMaintenanceRepositoryStub{},
			wantErr: ErrInternalError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			got, err := NewSystemMaintenanceUsecase(context.Background(), tt.repo)

			// Then
			require.Error(t, err)
			assert.ErrorIs(t, err, tt.wantErr)
			assert.Nil(t, got)
		})
	}
}

func TestSystemMaintenanceUsecase_Update_開始状態を保存後に公開する(t *testing.T) {
	// Given
	initialAt := time.Date(2026, time.July, 26, 3, 0, 0, 0, time.UTC)
	updateAt := initialAt.Add(time.Hour)
	initial := mustRestoreSystemMaintenance(t, false, "", nil, initialAt)
	repo := &systemMaintenanceRepositoryStub{found: initial}
	var logBuffer bytes.Buffer
	maintenanceUsecase := mustNewSystemMaintenanceUsecase(
		t,
		repo,
		fixedClock{now: updateAt},
		slog.New(slog.NewTextHandler(&logBuffer, nil)),
	)

	// When
	got, err := maintenanceUsecase.Update(
		context.Background(),
		42,
		true,
		"  データ更新中です\r\nしばらくお待ちください。  ",
	)

	// Then
	require.NoError(t, err)
	assert.Equal(t, MaintenanceState{
		Enabled:   true,
		Comment:   "データ更新中です\nしばらくお待ちください。",
		UpdatedAt: updateAt,
	}, got)
	assert.Equal(t, got, maintenanceUsecase.Current())
	require.Len(t, repo.saved, 1)
	assert.True(t, repo.saved[0].Enabled)
	assert.Equal(t, "データ更新中です\nしばらくお待ちください。", repo.saved[0].Comment.String())
	assert.Equal(t, new(42), repo.saved[0].UpdatedByUserID)
	assert.Equal(t, updateAt, repo.saved[0].UpdatedAt)
	assert.Contains(t, logBuffer.String(), "メンテナンス状態を更新しました")
	assert.Contains(t, logBuffer.String(), "actor_user_id=42")
	assert.NotContains(t, logBuffer.String(), "データ更新中です")
}

func TestSystemMaintenanceUsecase_Update_終了時は入力コメントを保存しない(t *testing.T) {
	// Given
	initialAt := time.Date(2026, time.July, 26, 3, 0, 0, 0, time.UTC)
	updateAt := initialAt.Add(time.Hour)
	initial := mustRestoreSystemMaintenance(t, true, "データ更新中です", new(10), initialAt)
	repo := &systemMaintenanceRepositoryStub{found: initial}
	maintenanceUsecase := mustNewSystemMaintenanceUsecase(
		t,
		repo,
		fixedClock{now: updateAt},
		discardMaintenanceLogger(),
	)

	// When
	got, err := maintenanceUsecase.Update(context.Background(), 42, false, "この入力は保存しない")

	// Then
	require.NoError(t, err)
	assert.Equal(t, MaintenanceState{Enabled: false, Comment: "", UpdatedAt: updateAt}, got)
	require.Len(t, repo.saved, 1)
	assert.False(t, repo.saved[0].Enabled)
	assert.Empty(t, repo.saved[0].Comment.String())
	assert.Equal(t, new(42), repo.saved[0].UpdatedByUserID)
	assert.Equal(t, got, maintenanceUsecase.Current())
}

func TestSystemMaintenanceUsecase_Update_更新日時をUTCのマイクロ秒精度へ揃える(t *testing.T) {
	// Given
	initialAt := time.Date(2026, time.July, 26, 3, 0, 0, 0, time.UTC)
	location := time.FixedZone("JST", 9*60*60)
	clockTime := time.Date(2026, time.July, 26, 12, 30, 0, 123456789, location)
	expectedAt := time.Date(2026, time.July, 26, 3, 30, 0, 123456000, time.UTC)
	initial := mustRestoreSystemMaintenance(t, false, "", nil, initialAt)
	repo := &systemMaintenanceRepositoryStub{found: initial}
	maintenanceUsecase := mustNewSystemMaintenanceUsecase(
		t,
		repo,
		fixedClock{now: clockTime},
		discardMaintenanceLogger(),
	)

	// When
	got, err := maintenanceUsecase.Update(context.Background(), 42, true, "データ更新中です")

	// Then
	require.NoError(t, err)
	assert.Equal(t, expectedAt, got.UpdatedAt)
	assert.Equal(t, expectedAt, maintenanceUsecase.Current().UpdatedAt)
	require.Len(t, repo.saved, 1)
	assert.Equal(t, expectedAt, repo.saved[0].UpdatedAt)
}

func TestSystemMaintenanceUsecase_Update_不正な開始コメントなら保存も公開もしない(t *testing.T) {
	// Given
	initialAt := time.Date(2026, time.July, 26, 3, 0, 0, 0, time.UTC)
	initial := mustRestoreSystemMaintenance(t, false, "", nil, initialAt)
	repo := &systemMaintenanceRepositoryStub{found: initial}
	maintenanceUsecase := mustNewSystemMaintenanceUsecase(
		t,
		repo,
		fixedClock{now: initialAt.Add(time.Hour)},
		discardMaintenanceLogger(),
	)

	// When
	got, err := maintenanceUsecase.Update(context.Background(), 42, true, " \r\n ")

	// Then
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrInvalidMaintenanceComment)
	assert.Zero(t, got)
	assert.Empty(t, repo.saved)
	assert.Equal(t, MaintenanceState{Enabled: false, Comment: "", UpdatedAt: initialAt}, maintenanceUsecase.Current())
}

func TestSystemMaintenanceUsecase_Update_DB保存失敗時は公開状態を変更しない(t *testing.T) {
	// Given
	initialAt := time.Date(2026, time.July, 26, 3, 0, 0, 0, time.UTC)
	saveErr := errors.New("save failed")
	initial := mustRestoreSystemMaintenance(t, false, "", nil, initialAt)
	repo := &systemMaintenanceRepositoryStub{found: initial, saveErr: saveErr}
	var logBuffer bytes.Buffer
	maintenanceUsecase := mustNewSystemMaintenanceUsecase(
		t,
		repo,
		fixedClock{now: initialAt.Add(time.Hour)},
		slog.New(slog.NewTextHandler(&logBuffer, nil)),
	)

	// When
	got, err := maintenanceUsecase.Update(context.Background(), 42, true, "データ更新中です")

	// Then
	require.Error(t, err)
	assert.ErrorIs(t, err, saveErr)
	assert.Zero(t, got)
	assert.Equal(t, MaintenanceState{Enabled: false, Comment: "", UpdatedAt: initialAt}, maintenanceUsecase.Current())
	assert.Empty(t, logBuffer.String())
}

func TestSystemMaintenanceUsecase_Update_同一の最終状態は何も更新しない(t *testing.T) {
	tests := []struct {
		name           string
		initialEnabled bool
		initialComment string
		enabled        bool
		comment        string
	}{
		{
			name:           "正規化後の開始コメントが同じ",
			initialEnabled: true,
			initialComment: "データ更新中です\nしばらくお待ちください。",
			enabled:        true,
			comment:        "  データ更新中です\r\nしばらくお待ちください。  ",
		},
		{
			name:           "終了済みの場合は入力コメントを無視して同じ状態になる",
			initialEnabled: false,
			initialComment: "",
			enabled:        false,
			comment:        "保存されないコメント",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			initialAt := time.Date(2026, time.July, 26, 3, 0, 0, 0, time.UTC)
			initial := mustRestoreSystemMaintenance(t, tt.initialEnabled, tt.initialComment, new(10), initialAt)
			repo := &systemMaintenanceRepositoryStub{found: initial}
			var logBuffer bytes.Buffer
			maintenanceUsecase := mustNewSystemMaintenanceUsecase(
				t,
				repo,
				fixedClock{now: initialAt.Add(time.Hour)},
				slog.New(slog.NewTextHandler(&logBuffer, nil)),
			)

			// When
			got, err := maintenanceUsecase.Update(context.Background(), 42, tt.enabled, tt.comment)

			// Then
			require.NoError(t, err)
			assert.Equal(t, MaintenanceState{
				Enabled:   tt.initialEnabled,
				Comment:   tt.initialComment,
				UpdatedAt: initialAt,
			}, got)
			assert.Empty(t, repo.saved)
			assert.Empty(t, logBuffer.String())
			assert.Equal(t, got, maintenanceUsecase.Current())
		})
	}
}

func TestSystemMaintenanceUsecase_Update_並行更新を保存完了順に直列化する(t *testing.T) {
	// Given
	initialAt := time.Date(2026, time.July, 26, 3, 0, 0, 0, time.UTC)
	firstAt := initialAt.Add(time.Hour)
	secondAt := firstAt.Add(time.Hour)
	initial := mustRestoreSystemMaintenance(t, false, "", nil, initialAt)
	repo := newBlockingSystemMaintenanceRepository(initial)
	clock := &settableMaintenanceClock{now: firstAt}
	maintenanceUsecase := mustNewSystemMaintenanceUsecase(
		t,
		repo,
		clock,
		discardMaintenanceLogger(),
	)

	firstDone := make(chan error, 1)
	go func() {
		_, err := maintenanceUsecase.Update(context.Background(), 10, true, "データ更新中です")
		firstDone <- err
	}()
	require.Equal(t, 1, <-repo.entered)
	clock.set(secondAt)

	secondDone := make(chan error, 1)
	go func() {
		_, err := maintenanceUsecase.Update(context.Background(), 20, false, "無視されます")
		secondDone <- err
	}()

	// Then: 1件目のSave中は公開状態を変えず、2件目もSaveへ進みません。
	assert.Equal(t, MaintenanceState{Enabled: false, Comment: "", UpdatedAt: initialAt}, maintenanceUsecase.Current())
	select {
	case call := <-repo.entered:
		require.Fail(t, "2件目の更新が直列化されていません", "save call %d", call)
	case <-time.After(50 * time.Millisecond):
	}

	repo.release <- struct{}{}
	require.NoError(t, <-firstDone)
	require.Equal(t, 2, <-repo.entered)
	assert.Equal(t, MaintenanceState{Enabled: true, Comment: "データ更新中です", UpdatedAt: firstAt}, maintenanceUsecase.Current())
	repo.release <- struct{}{}
	require.NoError(t, <-secondDone)

	require.Len(t, repo.savedEntities(), 2)
	assert.True(t, repo.savedEntities()[0].Enabled)
	assert.False(t, repo.savedEntities()[1].Enabled)
	assert.Equal(t, secondAt, repo.savedEntities()[1].UpdatedAt)
	assert.Equal(t, MaintenanceState{Enabled: false, Comment: "", UpdatedAt: secondAt}, maintenanceUsecase.Current())
}

func TestSystemMaintenanceUsecase_Schedule_予約日時からメンテナンス中として公開する(t *testing.T) {
	// Given
	initialAt := time.Date(2026, time.July, 26, 3, 0, 0, 0, time.UTC)
	scheduledAt := initialAt.Add(time.Hour)
	location := time.FixedZone("JST", 9*60*60)
	startAt := time.Date(2026, time.July, 26, 15, 0, 0, 123456789, location)
	expectedStartAt := time.Date(2026, time.July, 26, 6, 0, 0, 123456000, time.UTC)
	initial := mustRestoreSystemMaintenance(t, false, "", nil, initialAt)
	repo := &systemMaintenanceRepositoryStub{found: initial}
	clock := &settableMaintenanceClock{now: scheduledAt}
	var logBuffer bytes.Buffer
	maintenanceUsecase := mustNewSystemMaintenanceUsecase(
		t,
		repo,
		clock,
		slog.New(slog.NewTextHandler(&logBuffer, nil)),
	)

	// When
	got, err := maintenanceUsecase.Schedule(context.Background(), 42, " データ更新予定です\r\n ", startAt)

	// Then: 予約日時までは通常運用のまま予約内容を公開します。
	require.NoError(t, err)
	scheduled := MaintenanceState{
		Enabled:          false,
		Comment:          "データ更新予定です",
		ScheduledStartAt: expectedStartAt,
		UpdatedAt:        scheduledAt,
	}
	assert.Equal(t, scheduled, got)
	assert.Equal(t, scheduled, maintenanceUsecase.Current())
	require.Len(t, repo.saved, 1)
	assert.False(t, repo.saved[0].Enabled)
	assert.Equal(t, "データ更新予定です", repo.saved[0].Comment.String())
	require.NotNil(t, repo.saved[0].ScheduledStartAt)
	assert.Equal(t, expectedStartAt, *repo.saved[0].ScheduledStartAt)
	assert.Contains(t, logBuffer.String(), "scheduled_start_at=")
	assert.NotContains(t, logBuffer.String(), "データ更新予定です")

	// When: 予約日時の直前
	clock.set(expectedStartAt.Add(-time.Microsecond))

	// Then
	assert.False(t, maintenanceUsecase.Current().Enabled)

	// When: 予約日時に到達
	clock.set(expectedStartAt)

	// Then: DBを更新せず、予約日時に開始したメンテナンスとして公開します。
	assert.Equal(t, MaintenanceState{
		Enabled:   true,
		Comment:   "データ更新予定です",
		UpdatedAt: expectedStartAt,
	}, maintenanceUsecase.Current())
	assert.Len(t, repo.saved, 1)
}

func TestNewSystemMaintenanceUsecase_予約日時を過ぎた予約はメンテナンス中として読み込む(t *testing.T) {
	// Given
	updatedAt := time.Date(2026, time.July, 26, 3, 0, 0, 0, time.UTC)
	startAt := updatedAt.Add(time.Hour)
	initial, err := entity.RestoreSystemMaintenance(1, false, "データ更新中です", &startAt, new(10), updatedAt)
	require.NoError(t, err)
	repo := &systemMaintenanceRepositoryStub{found: initial}

	// When
	maintenanceUsecase := mustNewSystemMaintenanceUsecase(
		t,
		repo,
		fixedClock{now: startAt.Add(time.Minute)},
		discardMaintenanceLogger(),
	)

	// Then
	assert.Equal(t, MaintenanceState{
		Enabled:   true,
		Comment:   "データ更新中です",
		UpdatedAt: startAt,
	}, maintenanceUsecase.Current())
}

func TestSystemMaintenanceUsecase_Schedule_予約できない場合は保存も公開もしない(t *testing.T) {
	initialAt := time.Date(2026, time.July, 26, 3, 0, 0, 0, time.UTC)
	now := initialAt.Add(time.Hour)

	tests := []struct {
		name    string
		enabled bool
		comment string
		startAt time.Time
		wantErr error
	}{
		{
			name:    "開始日時が現在以前",
			startAt: now,
			wantErr: ErrInvalidMaintenanceSchedule,
		},
		{
			name:    "メンテナンス中",
			enabled: true,
			comment: "データ更新中です",
			startAt: now.Add(time.Hour),
			wantErr: ErrMaintenanceAlreadyStarted,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			initial := mustRestoreSystemMaintenance(t, tt.enabled, tt.comment, new(10), initialAt)
			repo := &systemMaintenanceRepositoryStub{found: initial}
			maintenanceUsecase := mustNewSystemMaintenanceUsecase(
				t,
				repo,
				fixedClock{now: now},
				discardMaintenanceLogger(),
			)
			before := maintenanceUsecase.Current()

			// When
			got, err := maintenanceUsecase.Schedule(context.Background(), 42, "データ更新予定です", tt.startAt)

			// Then
			require.Error(t, err)
			assert.ErrorIs(t, err, tt.wantErr)
			assert.Zero(t, got)
			assert.Empty(t, repo.saved)
			assert.Equal(t, before, maintenanceUsecase.Current())
		})
	}
}

func TestSystemMaintenanceUsecase_予約後の操作(t *testing.T) {
	initialAt := time.Date(2026, time.July, 26, 3, 0, 0, 0, time.UTC)
	startAt := initialAt.Add(2 * time.Hour)
	beforeStart := initialAt.Add(time.Hour)
	afterStart := startAt.Add(time.Minute)

	tests := []struct {
		name string
		// Given: 前提条件
		now     time.Time
		operate func(SystemMaintenanceUsecase) (MaintenanceState, error)
		// Then: 期待する結果
		want     MaintenanceState
		wantSave bool
	}{
		{
			name: "同じ予約の再送は何も更新しない",
			now:  beforeStart,
			operate: func(u SystemMaintenanceUsecase) (MaintenanceState, error) {
				return u.Schedule(context.Background(), 42, "データ更新予定です", startAt)
			},
			want: MaintenanceState{
				Comment:          "データ更新予定です",
				ScheduledStartAt: startAt,
				UpdatedAt:        initialAt,
			},
		},
		{
			name: "予約日時を変更する",
			now:  beforeStart,
			operate: func(u SystemMaintenanceUsecase) (MaintenanceState, error) {
				return u.Schedule(context.Background(), 42, "データ更新予定です", startAt.Add(time.Hour))
			},
			want: MaintenanceState{
				Comment:          "データ更新予定です",
				ScheduledStartAt: startAt.Add(time.Hour),
				UpdatedAt:        beforeStart,
			},
			wantSave: true,
		},
		{
			name: "開始前の終了操作で予約を取り消す",
			now:  beforeStart,
			operate: func(u SystemMaintenanceUsecase) (MaintenanceState, error) {
				return u.Update(context.Background(), 42, false, "")
			},
			want:     MaintenanceState{UpdatedAt: beforeStart},
			wantSave: true,
		},
		{
			name: "開始前の即時開始で予約を置き換える",
			now:  beforeStart,
			operate: func(u SystemMaintenanceUsecase) (MaintenanceState, error) {
				return u.Update(context.Background(), 42, true, "データ更新中です")
			},
			want:     MaintenanceState{Enabled: true, Comment: "データ更新中です", UpdatedAt: beforeStart},
			wantSave: true,
		},
		{
			name: "開始後に同じコメントで更新しても何も更新しない",
			now:  afterStart,
			operate: func(u SystemMaintenanceUsecase) (MaintenanceState, error) {
				return u.Update(context.Background(), 42, true, "データ更新予定です")
			},
			want: MaintenanceState{Enabled: true, Comment: "データ更新予定です", UpdatedAt: startAt},
		},
		{
			name: "開始後の終了操作でメンテナンスを終了する",
			now:  afterStart,
			operate: func(u SystemMaintenanceUsecase) (MaintenanceState, error) {
				return u.Update(context.Background(), 42, false, "")
			},
			want:     MaintenanceState{UpdatedAt: afterStart},
			wantSave: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			initial, err := entity.RestoreSystemMaintenance(1, false, "データ更新予定です", &startAt, new(10), initialAt)
			require.NoError(t, err)
			repo := &systemMaintenanceRepositoryStub{found: initial}
			maintenanceUsecase := mustNewSystemMaintenanceUsecase(
				t,
				repo,
				fixedClock{now: tt.now},
				discardMaintenanceLogger(),
			)

			// When
			got, err := tt.operate(maintenanceUsecase)

			// Then
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.want, maintenanceUsecase.Current())
			if tt.wantSave {
				require.Len(t, repo.saved, 1)
				assert.Equal(t, tt.want.ScheduledStartAt.IsZero(), repo.saved[0].ScheduledStartAt == nil)
			} else {
				assert.Empty(t, repo.saved)
			}
		})
	}
}

func TestSystemMaintenanceUsecase_CancelSchedule(t *testing.T) {
	initialAt := time.Date(2026, time.July, 26, 3, 0, 0, 0, time.UTC)
	startAt := initialAt.Add(2 * time.Hour)

	tests := []struct {
		name string
		// Given: 前提条件
		now time.Time
		// Then: 期待する結果
		want    MaintenanceState
		wantErr error
	}{
		{
			name: "開始前の予約を取り消す",
			now:  startAt.Add(-time.Minute),
			want: MaintenanceState{UpdatedAt: startAt.Add(-time.Minute)},
		},
		{
			name:    "予約日時を過ぎた後は開始済みのメンテナンスを終了しない",
			now:     startAt,
			want:    MaintenanceState{Enabled: true, Comment: "データ更新予定です", UpdatedAt: startAt},
			wantErr: ErrNoPendingMaintenanceSchedule,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			initial, err := entity.RestoreSystemMaintenance(1, false, "データ更新予定です", &startAt, new(10), initialAt)
			require.NoError(t, err)
			repo := &systemMaintenanceRepositoryStub{found: initial}
			maintenanceUsecase := mustNewSystemMaintenanceUsecase(
				t,
				repo,
				fixedClock{now: tt.now},
				discardMaintenanceLogger(),
			)

			// When
			got, err := maintenanceUsecase.CancelSchedule(context.Background(), 42)

			// Then
			if tt.wantErr != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tt.wantErr)
				assert.Zero(t, got)
				assert.Empty(t, repo.saved)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tt.want, got)
				require.Len(t, repo.saved, 1)
				assert.Nil(t, repo.saved[0].ScheduledStartAt)
			}
			assert.Equal(t, tt.want, maintenanceUsecase.Current())
		})
	}
}

func TestSystemMaintenanceUsecase_CancelSchedule_保存中に予約日時を迎えてもメンテナンス中から戻さない(t *testing.T) {
	// Given
	initialAt := time.Date(2026, time.July, 26, 3, 0, 0, 0, time.UTC)
	startAt := initialAt.Add(2 * time.Hour)
	canceledAt := startAt.Add(-time.Millisecond)
	initial, err := entity.RestoreSystemMaintenance(1, false, "データ更新予定です", &startAt, new(10), initialAt)
	require.NoError(t, err)
	repo := newBlockingSystemMaintenanceRepository(initial)
	clock := &settableMaintenanceClock{now: canceledAt}
	maintenanceUsecase := mustNewSystemMaintenanceUsecase(t, repo, clock, discardMaintenanceLogger())

	// When: 取り消しのDB保存中に予約日時を迎えます。
	done := make(chan error, 1)
	go func() {
		_, err := maintenanceUsecase.CancelSchedule(context.Background(), 42)
		done <- err
	}()
	require.Equal(t, 1, <-repo.entered)
	clock.set(startAt)

	// Then: 保存中は開始前の予約を返し、保存後は取り消し後の通常運用を返します。
	assert.Equal(t, MaintenanceState{
		Comment:          "データ更新予定です",
		ScheduledStartAt: startAt,
		UpdatedAt:        initialAt,
	}, maintenanceUsecase.Current())
	repo.release <- struct{}{}
	require.NoError(t, <-done)
	assert.Equal(t, MaintenanceState{UpdatedAt: canceledAt}, maintenanceUsecase.Current())
	require.Len(t, repo.savedEntities(), 1)
	assert.Nil(t, repo.savedEntities()[0].ScheduledStartAt)
}

func TestSystemMaintenanceUsecase_CancelSchedule_メンテナンス中を返した後は取り消さない(t *testing.T) {
	// Given: 予約日時を過ぎた時点で状態が参照されます。
	initialAt := time.Date(2026, time.July, 26, 3, 0, 0, 0, time.UTC)
	startAt := initialAt.Add(2 * time.Hour)
	initial, err := entity.RestoreSystemMaintenance(1, false, "データ更新予定です", &startAt, new(10), initialAt)
	require.NoError(t, err)
	repo := &systemMaintenanceRepositoryStub{found: initial}
	clock := &settableMaintenanceClock{now: startAt}
	maintenanceUsecase := mustNewSystemMaintenanceUsecase(t, repo, clock, discardMaintenanceLogger())
	started := MaintenanceState{Enabled: true, Comment: "データ更新予定です", UpdatedAt: startAt}
	require.Equal(t, started, maintenanceUsecase.Current())

	// When
	got, err := maintenanceUsecase.CancelSchedule(context.Background(), 42)

	// Then: 取り消さず、開始済みのメンテナンスを維持します。
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrNoPendingMaintenanceSchedule)
	assert.Zero(t, got)
	assert.Empty(t, repo.saved)
	assert.Equal(t, started, maintenanceUsecase.Current())
}

func TestSystemMaintenanceUsecase_Current_開始確定後に更新中でも古い予約を返さない(t *testing.T) {
	// Given
	initialAt := time.Date(2026, time.July, 26, 3, 0, 0, 0, time.UTC)
	startAt := initialAt.Add(2 * time.Hour)
	initial, err := entity.RestoreSystemMaintenance(1, false, "データ更新予定です", &startAt, new(10), initialAt)
	require.NoError(t, err)
	repo := newBlockingSystemMaintenanceRepository(initial)
	clock := &gatedMaintenanceClock{now: startAt, entered: make(chan struct{})}
	maintenanceUsecase := mustNewSystemMaintenanceUsecase(t, repo, clock, discardMaintenanceLogger())
	started := MaintenanceState{Enabled: true, Comment: "データ更新予定です", UpdatedAt: startAt}

	// When: 1件目の読み取りが予約中のスナップショットを読んだ直後に止まります。
	release := clock.gateNext()
	staleRead := make(chan MaintenanceState, 1)
	go func() {
		staleRead <- maintenanceUsecase.Current()
	}()
	<-clock.entered

	// 2件目の読み取りが開始を確定し、続くコメント更新が保存中にロックを保持します。
	require.Equal(t, started, maintenanceUsecase.Current())
	updateDone := make(chan error, 1)
	go func() {
		_, err := maintenanceUsecase.Update(context.Background(), 42, true, "作業を延長します")
		updateDone <- err
	}()
	require.Equal(t, 1, <-repo.entered)
	close(release)

	// Then: 再開した1件目の読み取りも、確定済みのメンテナンス中を返します。
	assert.Equal(t, started, <-staleRead)
	repo.release <- struct{}{}
	require.NoError(t, <-updateDone)
}

func TestSystemMaintenanceUsecase_Schedule_置き換えの保存中に旧予約の日時を迎えてもメンテナンス中を返さない(t *testing.T) {
	// Given
	initialAt := time.Date(2026, time.July, 26, 3, 0, 0, 0, time.UTC)
	oldStartAt := initialAt.Add(2 * time.Hour)
	newStartAt := oldStartAt.Add(time.Hour)
	replacedAt := oldStartAt.Add(-time.Millisecond)
	initial, err := entity.RestoreSystemMaintenance(1, false, "データ更新予定です", &oldStartAt, new(10), initialAt)
	require.NoError(t, err)
	repo := newBlockingSystemMaintenanceRepository(initial)
	clock := &settableMaintenanceClock{now: replacedAt}
	maintenanceUsecase := mustNewSystemMaintenanceUsecase(t, repo, clock, discardMaintenanceLogger())

	// When: 予約の置き換えのDB保存中に旧予約の日時を迎えます。
	done := make(chan error, 1)
	go func() {
		_, err := maintenanceUsecase.Schedule(context.Background(), 42, "時刻を変更しました", newStartAt)
		done <- err
	}()
	require.Equal(t, 1, <-repo.entered)
	clock.set(oldStartAt)

	// Then: 保存中は旧予約の開始前の状態を返し、保存後は新しい予約を返します。
	assert.Equal(t, MaintenanceState{
		Comment:          "データ更新予定です",
		ScheduledStartAt: oldStartAt,
		UpdatedAt:        initialAt,
	}, maintenanceUsecase.Current())
	repo.release <- struct{}{}
	require.NoError(t, <-done)
	assert.Equal(t, MaintenanceState{
		Comment:          "時刻を変更しました",
		ScheduledStartAt: newStartAt,
		UpdatedAt:        replacedAt,
	}, maintenanceUsecase.Current())
}

func TestSystemMaintenanceUsecase_CancelSchedule_DB保存失敗時は元の予約に戻す(t *testing.T) {
	// Given
	initialAt := time.Date(2026, time.July, 26, 3, 0, 0, 0, time.UTC)
	startAt := initialAt.Add(2 * time.Hour)
	saveErr := errors.New("save failed")
	initial, err := entity.RestoreSystemMaintenance(1, false, "データ更新予定です", &startAt, new(10), initialAt)
	require.NoError(t, err)
	repo := &systemMaintenanceRepositoryStub{found: initial, saveErr: saveErr}
	var logBuffer bytes.Buffer
	clock := &settableMaintenanceClock{now: startAt.Add(-time.Minute)}
	maintenanceUsecase := mustNewSystemMaintenanceUsecase(
		t,
		repo,
		clock,
		slog.New(slog.NewTextHandler(&logBuffer, nil)),
	)

	// When
	got, err := maintenanceUsecase.CancelSchedule(context.Background(), 42)

	// Then: 予約は残り、予約日時からメンテナンス中になります。
	require.Error(t, err)
	assert.ErrorIs(t, err, saveErr)
	assert.Zero(t, got)
	assert.Empty(t, logBuffer.String())
	assert.Equal(t, MaintenanceState{
		Comment:          "データ更新予定です",
		ScheduledStartAt: startAt,
		UpdatedAt:        initialAt,
	}, maintenanceUsecase.Current())
	clock.set(startAt)
	assert.Equal(t, MaintenanceState{Enabled: true, Comment: "データ更新予定です", UpdatedAt: startAt}, maintenanceUsecase.Current())
}

func mustNewSystemMaintenanceUsecase(
	t *testing.T,
	repo repository.SystemMaintenanceRepository,
	clock clock,
	logger *slog.Logger,
) SystemMaintenanceUsecase {
	t.Helper()

	got, err := newSystemMaintenanceUsecase(context.Background(), repo, clock, logger)
	require.NoError(t, err)
	return got
}

func mustRestoreSystemMaintenance(
	t *testing.T,
	enabled bool,
	comment string,
	updatedByUserID *int,
	updatedAt time.Time,
) *entity.SystemMaintenance {
	t.Helper()

	got, err := entity.RestoreSystemMaintenance(1, enabled, comment, nil, updatedByUserID, updatedAt)
	require.NoError(t, err)
	return got
}

func discardMaintenanceLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type systemMaintenanceRepositoryStub struct {
	found     *entity.SystemMaintenance
	findErr   error
	saveErr   error
	findCalls int
	saved     []*entity.SystemMaintenance
}

func (r *systemMaintenanceRepositoryStub) Find(context.Context) (*entity.SystemMaintenance, error) {
	r.findCalls++
	return r.found, r.findErr
}

func (r *systemMaintenanceRepositoryStub) Save(_ context.Context, maintenance *entity.SystemMaintenance) error {
	r.saved = append(r.saved, cloneSystemMaintenanceForTest(maintenance))
	return r.saveErr
}

type blockingSystemMaintenanceRepository struct {
	found   *entity.SystemMaintenance
	entered chan int
	release chan struct{}
	mu      sync.Mutex
	saved   []*entity.SystemMaintenance
}

func newBlockingSystemMaintenanceRepository(found *entity.SystemMaintenance) *blockingSystemMaintenanceRepository {
	return &blockingSystemMaintenanceRepository{
		found:   found,
		entered: make(chan int, 2),
		release: make(chan struct{}, 2),
	}
}

func (r *blockingSystemMaintenanceRepository) Find(context.Context) (*entity.SystemMaintenance, error) {
	return r.found, nil
}

func (r *blockingSystemMaintenanceRepository) Save(_ context.Context, maintenance *entity.SystemMaintenance) error {
	r.mu.Lock()
	r.saved = append(r.saved, cloneSystemMaintenanceForTest(maintenance))
	call := len(r.saved)
	r.mu.Unlock()
	r.entered <- call
	<-r.release
	return nil
}

func (r *blockingSystemMaintenanceRepository) savedEntities() []*entity.SystemMaintenance {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]*entity.SystemMaintenance(nil), r.saved...)
}

// settableMaintenanceClock はCurrentとUpdateが並行して参照する現在時刻をテストから切り替えます。
type settableMaintenanceClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *settableMaintenanceClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.now
}

func (c *settableMaintenanceClock) set(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.now = now
}

// gatedMaintenanceClock は gateNext の直後の呼び出しだけを止め、テストが解放するまで時刻を返しません。
type gatedMaintenanceClock struct {
	mu      sync.Mutex
	now     time.Time
	gate    chan struct{}
	entered chan struct{}
}

func (c *gatedMaintenanceClock) Now() time.Time {
	c.mu.Lock()
	gate := c.gate
	c.gate = nil
	now := c.now
	c.mu.Unlock()

	if gate != nil {
		c.entered <- struct{}{}
		<-gate
	}
	return now
}

func (c *gatedMaintenanceClock) gateNext() chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.gate = make(chan struct{})
	return c.gate
}

func cloneSystemMaintenanceForTest(source *entity.SystemMaintenance) *entity.SystemMaintenance {
	if source == nil {
		return nil
	}

	cloned := *source
	if source.ScheduledStartAt != nil {
		cloned.ScheduledStartAt = new(*source.ScheduledStartAt)
	}
	if source.UpdatedByUserID != nil {
		updaterUserID := *source.UpdatedByUserID
		cloned.UpdatedByUserID = &updaterUserID
	}
	return &cloned
}

var _ repository.SystemMaintenanceRepository = (*systemMaintenanceRepositoryStub)(nil)
var _ repository.SystemMaintenanceRepository = (*blockingSystemMaintenanceRepository)(nil)
