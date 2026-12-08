package entity

import (
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/chunisupport/chunisupport-api/internal/domain/vo/username/usernametest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var playerDataBatchJobStartedAt = time.Date(2026, 9, 28, 3, 0, 0, 0, time.UTC)

func TestStartPlayerDataBatchJob(t *testing.T) {
	requester := PlayerDataBatchJobRequester{UserID: 10, Username: usernametest.New(t, "adminuser")}
	tests := []struct {
		name              string
		job               *PlayerDataBatchJob
		expectedTrigger   PlayerDataBatchJobTrigger
		expectedRequester *PlayerDataBatchJobRequester
	}{
		{
			name:            "CLIから起動したジョブは要求者を持たない",
			job:             StartPlayerDataBatchJobFromCLI(uuid.NewV4(), playerDataBatchJobStartedAt),
			expectedTrigger: PlayerDataBatchJobTriggerCLI,
		},
		{
			name:              "管理画面から起動したジョブは要求者を持つ",
			job:               StartPlayerDataBatchJobFromAdmin(uuid.NewV4(), requester, playerDataBatchJobStartedAt),
			expectedTrigger:   PlayerDataBatchJobTriggerAdmin,
			expectedRequester: &requester,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Then
			assert.Equal(t, tt.expectedTrigger, tt.job.Trigger())
			assert.Equal(t, tt.expectedRequester, tt.job.Requester())
			assert.Equal(t, PlayerDataBatchJobStatusRunning, tt.job.Status())
			assert.True(t, tt.job.IsRunning())
			assert.Equal(t, playerDataBatchJobStartedAt, tt.job.StartedAt())
			assert.Nil(t, tt.job.FinishedAt())
		})
	}
}

func TestPlayerDataBatchJob_Finish(t *testing.T) {
	finishedAt := playerDataBatchJobStartedAt.Add(time.Minute)
	tests := []struct {
		name            string
		finish          func(job *PlayerDataBatchJob) error
		expectedStatus  PlayerDataBatchJobStatus
		expectedMessage string
	}{
		{
			name:           "完了を記録する",
			finish:         func(job *PlayerDataBatchJob) error { return job.Complete(finishedAt) },
			expectedStatus: PlayerDataBatchJobStatusSucceeded,
		},
		{
			name:            "失敗理由の前後の空白を除いて失敗を記録する",
			finish:          func(job *PlayerDataBatchJob) error { return job.Fail("  db down \n", finishedAt) },
			expectedStatus:  PlayerDataBatchJobStatusFailed,
			expectedMessage: "db down",
		},
		{
			name:            "失敗理由は上限文字数で切り詰める",
			finish:          func(job *PlayerDataBatchJob) error { return job.Fail(strings.Repeat("あ", 1001), finishedAt) },
			expectedStatus:  PlayerDataBatchJobStatusFailed,
			expectedMessage: strings.Repeat("あ", PlayerDataBatchJobErrorMessageMaxLength),
		},
		{
			name: "中断の理由とともに中断を記録する",
			finish: func(job *PlayerDataBatchJob) error {
				return job.Interrupt(" read failed: context canceled\n", finishedAt)
			},
			expectedStatus:  PlayerDataBatchJobStatusInterrupted,
			expectedMessage: "read failed: context canceled",
		},
		{
			name:           "取り残されたジョブは理由なしで中断を記録する",
			finish:         func(job *PlayerDataBatchJob) error { return job.Interrupt("", finishedAt) },
			expectedStatus: PlayerDataBatchJobStatusInterrupted,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			job := StartPlayerDataBatchJobFromCLI(uuid.NewV4(), playerDataBatchJobStartedAt)

			// When
			err := tt.finish(job)

			// Then
			require.NoError(t, err)
			assert.Equal(t, tt.expectedStatus, job.Status())
			assert.Equal(t, tt.expectedMessage, job.ErrorMessage())
			require.NotNil(t, job.FinishedAt())
			assert.Equal(t, finishedAt, *job.FinishedAt())
		})
	}
}

func TestPlayerDataBatchJob_Finish_エラー(t *testing.T) {
	tests := []struct {
		name        string
		prepare     func(job *PlayerDataBatchJob)
		finish      func(job *PlayerDataBatchJob) error
		expectedErr error
	}{
		{
			name:        "空の失敗理由は記録できない",
			finish:      func(job *PlayerDataBatchJob) error { return job.Fail(" ", playerDataBatchJobStartedAt) },
			expectedErr: ErrInvalidPlayerDataBatchJob,
		},
		{
			name:        "終了済みのジョブは再度終了できない",
			prepare:     func(job *PlayerDataBatchJob) { _ = job.Complete(playerDataBatchJobStartedAt) },
			finish:      func(job *PlayerDataBatchJob) error { return job.Interrupt("", playerDataBatchJobStartedAt) },
			expectedErr: ErrPlayerDataBatchJobAlreadyFinished,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			job := StartPlayerDataBatchJobFromCLI(uuid.NewV4(), playerDataBatchJobStartedAt)
			if tt.prepare != nil {
				tt.prepare(job)
			}

			// When
			err := tt.finish(job)

			// Then
			assert.ErrorIs(t, err, tt.expectedErr)
		})
	}
}

func TestReconstructPlayerDataBatchJob(t *testing.T) {
	finishedAt := playerDataBatchJobStartedAt.Add(time.Minute)
	tests := []struct {
		name       string
		trigger    PlayerDataBatchJobTrigger
		status     PlayerDataBatchJobStatus
		finishedAt *time.Time
		wantErr    bool
	}{
		{name: "終了済みのジョブを復元できる", trigger: PlayerDataBatchJobTriggerAdmin, status: PlayerDataBatchJobStatusSucceeded, finishedAt: &finishedAt},
		{name: "実行中のジョブを復元できる", trigger: PlayerDataBatchJobTriggerCLI, status: PlayerDataBatchJobStatusRunning},
		{name: "未知の起動元はエラー", trigger: "CRON", status: PlayerDataBatchJobStatusRunning, wantErr: true},
		{name: "未知の状態はエラー", trigger: PlayerDataBatchJobTriggerCLI, status: "SUCCEEDED_WITH_WARNINGS", finishedAt: &finishedAt, wantErr: true},
		{name: "実行中なのに終了日時があるとエラー", trigger: PlayerDataBatchJobTriggerCLI, status: PlayerDataBatchJobStatusRunning, finishedAt: &finishedAt, wantErr: true},
		{name: "終了済みなのに終了日時がないとエラー", trigger: PlayerDataBatchJobTriggerCLI, status: PlayerDataBatchJobStatusFailed, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			job, err := ReconstructPlayerDataBatchJob(uuid.NewV4(), tt.trigger, nil, tt.status, playerDataBatchJobStartedAt, tt.finishedAt, "")

			// Then
			if tt.wantErr {
				assert.ErrorIs(t, err, ErrInvalidPlayerDataBatchJob)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.status, job.Status())
			assert.Equal(t, tt.finishedAt, job.FinishedAt())
		})
	}
}
