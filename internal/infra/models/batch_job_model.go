package models

import (
	"fmt"
	"time"
	"uuid"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/username"
)

// BatchJobModel は実行条件を取らないバッチジョブのデータベースモデルです。
// 譜面統計バッチとプレイヤーデータ再計算バッチのジョブテーブルは同じ列を持つため共有します。
// RequestedByUsername は users との JOIN で取得する読み取り専用の値です。
type BatchJobModel struct {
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
func (m *BatchJobModel) ToEntity() (*entity.BatchJob, error) {
	if len(m.ID) != len(uuid.UUID{}) {
		return nil, fmt.Errorf("invalid batch job id length: %d", len(m.ID))
	}
	var requester *entity.BatchJobRequester
	if m.RequestedByUserID != nil && m.RequestedByUsername != nil {
		name, err := username.NewUserName(*m.RequestedByUsername)
		if err != nil {
			return nil, err
		}
		requester = &entity.BatchJobRequester{UserID: *m.RequestedByUserID, Username: name}
	}
	var errorMessage string
	if m.ErrorMessage != nil {
		errorMessage = *m.ErrorMessage
	}
	return entity.ReconstructBatchJob(
		uuid.UUID(m.ID),
		entity.BatchJobTrigger(m.TriggerType),
		requester,
		entity.BatchJobStatus(m.Status),
		m.StartedAt,
		m.FinishedAt,
		errorMessage,
	)
}

// FromBatchJobEntity はジョブをデータベースモデルへ変換します。
func FromBatchJobEntity(job *entity.BatchJob) *BatchJobModel {
	id := job.ID()
	model := &BatchJobModel{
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
