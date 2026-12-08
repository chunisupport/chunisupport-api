package api_internal

import (
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
)

// PlayerDataBatchJobDTO はプレイヤーデータ再計算バッチジョブの状態です。
// 要求者は内部のユーザーIDではなくユーザー名で返します。
type PlayerDataBatchJobDTO struct {
	ID           string     `json:"id"`
	Trigger      string     `json:"trigger"`
	RequestedBy  *string    `json:"requested_by"`
	Status       string     `json:"status"`
	StartedAt    time.Time  `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at"`
	ErrorMessage *string    `json:"error_message"`
}

// PlayerDataBatchJobListDTO はプレイヤーデータ再計算バッチジョブの履歴です。
type PlayerDataBatchJobListDTO struct {
	Jobs []*PlayerDataBatchJobDTO `json:"jobs"`
}

// ToPlayerDataBatchJobDTO はジョブをレスポンス形式へ変換します。
func ToPlayerDataBatchJobDTO(job *entity.PlayerDataBatchJob) *PlayerDataBatchJobDTO {
	result := &PlayerDataBatchJobDTO{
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

// ToPlayerDataBatchJobListDTO はジョブ一覧をレスポンス形式へ変換します。
func ToPlayerDataBatchJobListDTO(jobs []*entity.PlayerDataBatchJob) *PlayerDataBatchJobListDTO {
	dtos := make([]*PlayerDataBatchJobDTO, len(jobs))
	for i, job := range jobs {
		dtos[i] = ToPlayerDataBatchJobDTO(job)
	}
	return &PlayerDataBatchJobListDTO{Jobs: dtos}
}
