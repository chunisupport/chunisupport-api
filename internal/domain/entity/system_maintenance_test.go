package entity

import (
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/vo/maintenancecomment"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRestoreSystemMaintenance(t *testing.T) {
	updatedAt := time.Date(2026, 7, 26, 12, 0, 0, 123000000, time.UTC)
	updaterID := 10

	tests := []struct {
		name            string
		id              int
		enabled         bool
		comment         string
		updatedByUserID *int
		updatedAt       time.Time
		wantErr         error
	}{
		{
			name:      "初期状態を復元できる",
			id:        SystemMaintenanceID,
			enabled:   false,
			comment:   "",
			updatedAt: updatedAt,
		},
		{
			name:            "有効状態を復元できる",
			id:              SystemMaintenanceID,
			enabled:         true,
			comment:         "更新中です",
			updatedByUserID: &updaterID,
			updatedAt:       updatedAt,
		},
		{
			name:      "singleton以外のIDを拒否する",
			id:        2,
			enabled:   false,
			comment:   "",
			updatedAt: updatedAt,
			wantErr:   ErrSystemMaintenanceIDInvalid,
		},
		{
			name:      "有効状態の空コメントを拒否する",
			id:        SystemMaintenanceID,
			enabled:   true,
			comment:   "",
			updatedAt: updatedAt,
			wantErr:   ErrSystemMaintenanceCommentRequired,
		},
		{
			name:      "無効状態の非空コメントを拒否する",
			id:        SystemMaintenanceID,
			enabled:   false,
			comment:   "更新中です",
			updatedAt: updatedAt,
			wantErr:   ErrSystemMaintenanceCommentMustBeEmpty,
		},
		{
			name:      "更新日時がない状態を拒否する",
			id:        SystemMaintenanceID,
			enabled:   false,
			comment:   "",
			updatedAt: time.Time{},
			wantErr:   ErrSystemMaintenanceUpdatedAtRequired,
		},
		{
			name:            "不正な更新者IDを拒否する",
			id:              SystemMaintenanceID,
			enabled:         false,
			comment:         "",
			updatedByUserID: new(int),
			updatedAt:       updatedAt,
			wantErr:         ErrSystemMaintenanceUpdaterIDInvalid,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			maintenance, err := RestoreSystemMaintenance(
				tt.id,
				tt.enabled,
				tt.comment,
				nil,
				tt.updatedByUserID,
				tt.updatedAt,
			)

			// Then
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.id, maintenance.ID)
			assert.Equal(t, tt.enabled, maintenance.Enabled)
			assert.Equal(t, tt.comment, maintenance.Comment.String())
			assert.Equal(t, tt.updatedByUserID, maintenance.UpdatedByUserID)
			assert.Equal(t, tt.updatedAt, maintenance.UpdatedAt)
			assert.Equal(t, tt.enabled, maintenance.IsEnabledAt(tt.updatedAt))
		})
	}
}

func TestSystemMaintenance_Enable(t *testing.T) {
	// Given
	previousAt := time.Date(2026, 7, 26, 11, 0, 0, 0, time.UTC)
	maintenance, err := RestoreSystemMaintenance(SystemMaintenanceID, false, "", nil, nil, previousAt)
	require.NoError(t, err)
	updatedAt := previousAt.Add(time.Hour)

	// When
	err = maintenance.Enable(" 更新中\r\nしばらくお待ちください。 ", 10, updatedAt)

	// Then
	require.NoError(t, err)
	assert.True(t, maintenance.IsEnabledAt(updatedAt))
	assert.Equal(t, "更新中\nしばらくお待ちください。", maintenance.Comment.String())
	require.NotNil(t, maintenance.UpdatedByUserID)
	assert.Equal(t, 10, *maintenance.UpdatedByUserID)
	assert.Equal(t, updatedAt, maintenance.UpdatedAt)
}

func TestSystemMaintenance_Enable_不正なコメントでは状態を変更しない(t *testing.T) {
	// Given
	updatedAt := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	maintenance, err := RestoreSystemMaintenance(SystemMaintenanceID, false, "", nil, nil, updatedAt)
	require.NoError(t, err)

	// When
	err = maintenance.Enable(" \r\n ", 10, updatedAt.Add(time.Hour))

	// Then
	assert.ErrorIs(t, err, maintenancecomment.ErrRequired)
	assert.False(t, maintenance.Enabled)
	assert.True(t, maintenance.Comment.IsEmpty())
	assert.Nil(t, maintenance.UpdatedByUserID)
	assert.Equal(t, updatedAt, maintenance.UpdatedAt)
}

func TestSystemMaintenance_Disable(t *testing.T) {
	// Given
	previousAt := time.Date(2026, 7, 26, 11, 0, 0, 0, time.UTC)
	previousUpdaterID := 10
	maintenance, err := RestoreSystemMaintenance(
		SystemMaintenanceID,
		true,
		"更新中です",
		nil,
		&previousUpdaterID,
		previousAt,
	)
	require.NoError(t, err)
	updatedAt := previousAt.Add(time.Hour)

	// When
	err = maintenance.Disable(20, updatedAt)

	// Then
	require.NoError(t, err)
	assert.False(t, maintenance.IsEnabledAt(updatedAt))
	assert.True(t, maintenance.Comment.IsEmpty())
	require.NotNil(t, maintenance.UpdatedByUserID)
	assert.Equal(t, 20, *maintenance.UpdatedByUserID)
	assert.Equal(t, updatedAt, maintenance.UpdatedAt)
}

func TestSystemMaintenance_更新者と時刻の不正値では状態を変更しない(t *testing.T) {
	previousAt := time.Date(2026, 7, 26, 11, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		enable  bool
		updater int
		now     time.Time
		wantErr error
	}{
		{
			name:    "有効化で更新者IDが不正",
			enable:  true,
			updater: 0,
			now:     previousAt.Add(time.Hour),
			wantErr: ErrSystemMaintenanceUpdaterIDInvalid,
		},
		{
			name:    "有効化で更新日時が不正",
			enable:  true,
			updater: 10,
			now:     time.Time{},
			wantErr: ErrSystemMaintenanceUpdatedAtRequired,
		},
		{
			name:    "無効化で更新者IDが不正",
			enable:  false,
			updater: 0,
			now:     previousAt.Add(time.Hour),
			wantErr: ErrSystemMaintenanceUpdaterIDInvalid,
		},
		{
			name:    "無効化で更新日時が不正",
			enable:  false,
			updater: 10,
			now:     time.Time{},
			wantErr: ErrSystemMaintenanceUpdatedAtRequired,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			var maintenance *SystemMaintenance
			var err error
			if tt.enable {
				maintenance, err = RestoreSystemMaintenance(SystemMaintenanceID, false, "", nil, nil, previousAt)
			} else {
				updaterID := 5
				maintenance, err = RestoreSystemMaintenance(SystemMaintenanceID, true, "更新中です", nil, &updaterID, previousAt)
			}
			require.NoError(t, err)
			before := *maintenance

			// When
			if tt.enable {
				err = maintenance.Enable("更新中です", tt.updater, tt.now)
			} else {
				err = maintenance.Disable(tt.updater, tt.now)
			}

			// Then
			assert.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, before, *maintenance)
		})
	}
}

func TestRestoreSystemMaintenance_開始予約(t *testing.T) {
	updatedAt := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	startAt := updatedAt.Add(time.Hour)

	tests := []struct {
		name    string
		enabled bool
		comment string
		wantErr error
	}{
		{
			name:    "予約中の状態を復元できる",
			enabled: false,
			comment: "更新予定です",
		},
		{
			name:    "予約中の空コメントを拒否する",
			enabled: false,
			comment: "",
			wantErr: ErrSystemMaintenanceCommentRequired,
		},
		{
			name:    "メンテナンス中の予約を拒否する",
			enabled: true,
			comment: "更新中です",
			wantErr: ErrSystemMaintenanceScheduledWhileEnabled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			maintenance, err := RestoreSystemMaintenance(
				SystemMaintenanceID,
				tt.enabled,
				tt.comment,
				&startAt,
				nil,
				updatedAt,
			)

			// Then
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, maintenance.ScheduledStartAt)
			assert.Equal(t, startAt, *maintenance.ScheduledStartAt)
			assert.Equal(t, tt.comment, maintenance.Comment.String())
		})
	}
}

func TestSystemMaintenance_IsEnabledAt_予約日時からメンテナンス中になる(t *testing.T) {
	updatedAt := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	startAt := updatedAt.Add(time.Hour)
	maintenance, err := RestoreSystemMaintenance(SystemMaintenanceID, false, "更新予定です", &startAt, nil, updatedAt)
	require.NoError(t, err)

	tests := []struct {
		name string
		now  time.Time
		want bool
	}{
		{name: "予約日時より前は通常運用", now: startAt.Add(-time.Microsecond), want: false},
		{name: "予約日時ちょうどはメンテナンス中", now: startAt, want: true},
		{name: "予約日時より後はメンテナンス中", now: startAt.Add(time.Minute), want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			got := maintenance.IsEnabledAt(tt.now)

			// Then
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSystemMaintenance_Schedule(t *testing.T) {
	// Given
	previousAt := time.Date(2026, 7, 26, 11, 0, 0, 0, time.UTC)
	previousStartAt := previousAt.Add(3 * time.Hour)
	maintenance, err := RestoreSystemMaintenance(SystemMaintenanceID, false, "旧予定", &previousStartAt, new(5), previousAt)
	require.NoError(t, err)
	now := previousAt.Add(time.Hour)
	startAt := now.Add(2 * time.Hour)

	// When
	err = maintenance.Schedule(" 更新予定\r\nです ", startAt, 10, now)

	// Then
	require.NoError(t, err)
	assert.False(t, maintenance.Enabled)
	assert.False(t, maintenance.IsEnabledAt(now))
	assert.Equal(t, "更新予定\nです", maintenance.Comment.String())
	require.NotNil(t, maintenance.ScheduledStartAt)
	assert.Equal(t, startAt, *maintenance.ScheduledStartAt)
	assert.Equal(t, new(10), maintenance.UpdatedByUserID)
	assert.Equal(t, now, maintenance.UpdatedAt)
}

func TestSystemMaintenance_Schedule_予約できない場合は状態を変更しない(t *testing.T) {
	previousAt := time.Date(2026, 7, 26, 11, 0, 0, 0, time.UTC)
	now := previousAt.Add(time.Hour)
	pastStartAt := previousAt.Add(30 * time.Minute)

	tests := []struct {
		name             string
		enabled          bool
		comment          string
		scheduledStartAt *time.Time
		scheduleComment  string
		startAt          time.Time
		wantErr          error
	}{
		{
			name:            "開始日時が現在と同じ",
			scheduleComment: "更新予定です",
			startAt:         now,
			wantErr:         ErrSystemMaintenanceScheduledStartNotFuture,
		},
		{
			name:            "開始日時が過去",
			scheduleComment: "更新予定です",
			startAt:         now.Add(-time.Minute),
			wantErr:         ErrSystemMaintenanceScheduledStartNotFuture,
		},
		{
			name:            "即時開始したメンテナンス中",
			enabled:         true,
			comment:         "更新中です",
			scheduleComment: "更新予定です",
			startAt:         now.Add(time.Hour),
			wantErr:         ErrSystemMaintenanceAlreadyStarted,
		},
		{
			name:             "予約日時を過ぎてメンテナンス中",
			comment:          "更新中です",
			scheduledStartAt: &pastStartAt,
			scheduleComment:  "更新予定です",
			startAt:          now.Add(time.Hour),
			wantErr:          ErrSystemMaintenanceAlreadyStarted,
		},
		{
			name:            "コメントが空",
			scheduleComment: " \n ",
			startAt:         now.Add(time.Hour),
			wantErr:         maintenancecomment.ErrRequired,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			maintenance, err := RestoreSystemMaintenance(
				SystemMaintenanceID,
				tt.enabled,
				tt.comment,
				tt.scheduledStartAt,
				nil,
				previousAt,
			)
			require.NoError(t, err)
			before := *maintenance

			// When
			err = maintenance.Schedule(tt.scheduleComment, tt.startAt, 10, now)

			// Then
			assert.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, before, *maintenance)
		})
	}
}

func TestSystemMaintenance_即時開始と終了は開始予約を取り消す(t *testing.T) {
	tests := []struct {
		name        string
		enable      bool
		wantEnabled bool
		wantComment string
	}{
		{name: "即時開始", enable: true, wantEnabled: true, wantComment: "更新中です"},
		{name: "終了", enable: false, wantEnabled: false, wantComment: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			previousAt := time.Date(2026, 7, 26, 11, 0, 0, 0, time.UTC)
			startAt := previousAt.Add(3 * time.Hour)
			maintenance, err := RestoreSystemMaintenance(SystemMaintenanceID, false, "更新予定です", &startAt, nil, previousAt)
			require.NoError(t, err)
			now := previousAt.Add(time.Hour)

			// When
			if tt.enable {
				err = maintenance.Enable("更新中です", 10, now)
			} else {
				err = maintenance.Disable(10, now)
			}

			// Then
			require.NoError(t, err)
			assert.Equal(t, tt.wantEnabled, maintenance.Enabled)
			assert.Equal(t, tt.wantComment, maintenance.Comment.String())
			assert.Nil(t, maintenance.ScheduledStartAt)
			assert.Equal(t, tt.wantEnabled, maintenance.IsEnabledAt(startAt))
		})
	}
}

func TestSystemMaintenance_CancelSchedule_開始前の予約だけを取り消す(t *testing.T) {
	// Given
	previousAt := time.Date(2026, 7, 26, 11, 0, 0, 0, time.UTC)
	startAt := previousAt.Add(3 * time.Hour)
	maintenance, err := RestoreSystemMaintenance(SystemMaintenanceID, false, "更新予定です", &startAt, nil, previousAt)
	require.NoError(t, err)
	now := startAt.Add(-time.Microsecond)

	// When
	err = maintenance.CancelSchedule(10, now)

	// Then
	require.NoError(t, err)
	assert.False(t, maintenance.Enabled)
	assert.True(t, maintenance.Comment.IsEmpty())
	assert.Nil(t, maintenance.ScheduledStartAt)
	assert.Equal(t, new(10), maintenance.UpdatedByUserID)
	assert.Equal(t, now, maintenance.UpdatedAt)
}

func TestSystemMaintenance_CancelSchedule_開始前の予約がなければ状態を変更しない(t *testing.T) {
	previousAt := time.Date(2026, 7, 26, 11, 0, 0, 0, time.UTC)
	startAt := previousAt.Add(time.Hour)

	tests := []struct {
		name             string
		enabled          bool
		comment          string
		scheduledStartAt *time.Time
		now              time.Time
	}{
		{name: "予約なしの通常運用", now: previousAt.Add(time.Minute)},
		{name: "即時開始したメンテナンス中", enabled: true, comment: "更新中です", now: previousAt.Add(time.Minute)},
		{name: "予約日時ちょうど", comment: "更新予定です", scheduledStartAt: &startAt, now: startAt},
		{name: "予約日時を過ぎて開始済み", comment: "更新予定です", scheduledStartAt: &startAt, now: startAt.Add(time.Minute)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			maintenance, err := RestoreSystemMaintenance(
				SystemMaintenanceID,
				tt.enabled,
				tt.comment,
				tt.scheduledStartAt,
				nil,
				previousAt,
			)
			require.NoError(t, err)
			before := *maintenance

			// When
			err = maintenance.CancelSchedule(10, tt.now)

			// Then
			assert.ErrorIs(t, err, ErrSystemMaintenanceNoPendingSchedule)
			assert.Equal(t, before, *maintenance)
		})
	}
}
