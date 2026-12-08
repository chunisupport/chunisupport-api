package models

import (
	"fmt"
	"time"
	"uuid"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/username"
)

// PlayerDataBatchJobModel はプレイヤーデータ再計算バッチジョブのデータベースモデルです。
// RequestedByUsername は users との JOIN で取得する読み取り専用の値です。
type PlayerDataBatchJobModel struct {
	ID                  []byte     `db:"id"`
	TriggerType         string     `db:"trigger_type"`
	Status              string     `db:"status"`
	RequestedByUserID   *int       `db:"requested_by_user_id"`
	RequestedByUsername *string    `db:"requested_by_username"`
	StartedAt           time.Time  `db:"started_at"`
	FinishedAt          *time.Time `db:"finished_at"`
	ErrorMessage        *string    `db:"error_message"`
}

// ToEntity は永続化モデルを不変条件が検証されたジョブへ変換します。
func (m *PlayerDataBatchJobModel) ToEntity() (*entity.PlayerDataBatchJob, error) {
	if len(m.ID) != len(uuid.UUID{}) {
		return nil, fmt.Errorf("invalid player data batch job id length: %d", len(m.ID))
	}
	var requester *entity.PlayerDataBatchJobRequester
	if m.RequestedByUserID != nil && m.RequestedByUsername != nil {
		name, err := username.NewUserName(*m.RequestedByUsername)
		if err != nil {
			return nil, err
		}
		requester = &entity.PlayerDataBatchJobRequester{UserID: *m.RequestedByUserID, Username: name}
	}
	var errorMessage string
	if m.ErrorMessage != nil {
		errorMessage = *m.ErrorMessage
	}
	return entity.ReconstructPlayerDataBatchJob(
		uuid.UUID(m.ID),
		entity.PlayerDataBatchJobTrigger(m.TriggerType),
		requester,
		entity.PlayerDataBatchJobStatus(m.Status),
		m.StartedAt,
		m.FinishedAt,
		errorMessage,
	)
}

// FromPlayerDataBatchJobEntity はジョブをデータベースモデルへ変換します。
func FromPlayerDataBatchJobEntity(job *entity.PlayerDataBatchJob) *PlayerDataBatchJobModel {
	id := job.ID()
	model := &PlayerDataBatchJobModel{
		ID:          id[:],
		TriggerType: string(job.Trigger()),
		Status:      string(job.Status()),
		StartedAt:   job.StartedAt(),
		FinishedAt:  job.FinishedAt(),
	}
	if requester := job.Requester(); requester != nil {
		model.RequestedByUserID = &requester.UserID
	}
	if message := job.ErrorMessage(); message != "" {
		model.ErrorMessage = &message
	}
	return model
}
