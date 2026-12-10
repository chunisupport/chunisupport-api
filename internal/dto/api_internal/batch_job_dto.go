package api_internal

import (
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
)

// BatchJobDTO は実行条件を取らないバッチ（譜面統計・プレイヤーデータ再計算）のジョブの状態です。
// 要求者は内部のユーザーIDではなくユーザー名で返します。
type BatchJobDTO struct {
	ID           string     `json:"id"`
	Trigger      string     `json:"trigger"`
	RequestedBy  *string    `json:"requested_by"`
	Status       string     `json:"status"`
	StartedAt    time.Time  `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at"`
	ErrorMessage *string    `json:"error_message"`
}

// BatchJobListDTO はバッチジョブの履歴です。
type BatchJobListDTO struct {
	Jobs []*BatchJobDTO `json:"jobs"`
}

// ToBatchJobDTO はジョブをレスポンス形式へ変換します。
func ToBatchJobDTO(job *entity.BatchJob) *BatchJobDTO {
	result := &BatchJobDTO{
		ID:         job.ID().String(),
		Trigger:    string(job.Trigger()),
		Status:     string(job.Status()),
		StartedAt:  job.StartedAt(),
		FinishedAt: job.FinishedAt(),
	}
	if requester := job.Requester(); requester != nil {
		name := requester.Username.String()
		result.RequestedBy = &name
	}
	if message := job.ErrorMessage(); message != "" {
		result.ErrorMessage = &message
	}
	return result
}

// ToBatchJobListDTO はジョブ一覧をレスポンス形式へ変換します。
func ToBatchJobListDTO(jobs []*entity.BatchJob) *BatchJobListDTO {
	dtos := make([]*BatchJobDTO, len(jobs))
	for i, job := range jobs {
		dtos[i] = ToBatchJobDTO(job)
	}
	return &BatchJobListDTO{Jobs: dtos}
}
