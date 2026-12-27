package models

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/goaljson"
)

// GoalModel はデータベース用のGoalモデルです。
type GoalModel struct {
	ID                          uint32          `db:"id"`
	UserID                      int             `db:"user_id"`
	GroupID                     *uint32         `db:"group_id"`
	Title                       string          `db:"title"`
	AchievementTypeID           int             `db:"achievement_type_id"`
	AchievementParams           json.RawMessage `db:"achievement_params"`
	Attributes                  json.RawMessage `db:"attributes"`
	InvertValue                 bool            `db:"invert_value"`
	InvertPercentage            bool            `db:"invert_percentage"`
	GaugeStart                  float64         `db:"gauge_start"`
	ApplyGaugeStartToPercentage bool            `db:"apply_gauge_start_to_percentage"`
	SortOrder                   uint16          `db:"sort_order"`
	CreatedAt                   time.Time       `db:"created_at"`
}

// ToEntity は保存済みJSONをドメインの型へ変換してエンティティを復元します。
func (m *GoalModel) ToEntity() (*entity.Goal, error) {
	params, err := goaljson.RestoreParams(m.AchievementParams)
	if err != nil {
		return nil, fmt.Errorf("failed to decode achievement params: %w", err)
	}
	attributes, err := goaljson.RestoreAttributes(m.Attributes)
	if err != nil {
		return nil, fmt.Errorf("failed to decode attributes: %w", err)
	}
	return &entity.Goal{
		ID:                          m.ID,
		UserID:                      m.UserID,
		GroupID:                     m.GroupID,
		Title:                       m.Title,
		AchievementTypeID:           m.AchievementTypeID,
		AchievementParams:           params,
		Attributes:                  attributes,
		InvertValue:                 m.InvertValue,
		InvertPercentage:            m.InvertPercentage,
		GaugeStart:                  m.GaugeStart,
		ApplyGaugeStartToPercentage: m.ApplyGaugeStartToPercentage,
		SortOrder:                   m.SortOrder,
		CreatedAt:                   m.CreatedAt,
	}, nil
}

// FromGoalEntity はエンティティを保存用のJSONを含むモデルへ変換します。
func FromGoalEntity(e *entity.Goal) (*GoalModel, error) {
	params, err := goaljson.EncodeParams(e.AchievementParams)
	if err != nil {
		return nil, fmt.Errorf("failed to encode achievement params: %w", err)
	}
	attributes, err := goaljson.EncodeAttributes(e.Attributes)
	if err != nil {
		return nil, fmt.Errorf("failed to encode attributes: %w", err)
	}
	return &GoalModel{
		ID:                          e.ID,
		UserID:                      e.UserID,
		GroupID:                     e.GroupID,
		Title:                       e.Title,
		AchievementTypeID:           e.AchievementTypeID,
		AchievementParams:           params,
		Attributes:                  attributes,
		InvertValue:                 e.InvertValue,
		InvertPercentage:            e.InvertPercentage,
		GaugeStart:                  e.GaugeStart,
		ApplyGaugeStartToPercentage: e.ApplyGaugeStartToPercentage,
		SortOrder:                   e.SortOrder,
		CreatedAt:                   e.CreatedAt,
	}, nil
}
