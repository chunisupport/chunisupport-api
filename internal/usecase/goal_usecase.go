package usecase

import (
	"context"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/vo/goalcondition"
)

// GoalUsecase は目標機能のユースケースです。
type GoalUsecase interface {
	List(ctx context.Context, userID int) ([]*GoalOutput, error)
	Create(ctx context.Context, userID int, input *GoalInput) (*GoalOutput, error)
	Update(ctx context.Context, userID int, id uint32, input *GoalInput) (*GoalOutput, error)
	Delete(ctx context.Context, userID int, id uint32) error
	Reorder(ctx context.Context, userID int, groupID *uint32, orderedGoalIDs []uint32) error
}

// GoalInput は目標の作成・更新入力です。
type GoalInput struct {
	GroupID         *uint32
	Title           string
	AchievementType string
	// AchievementParams は未検証の達成条件です。型として解釈できない入力は nil で表します。
	// タイトルや成果種別の不正を先に報告するため、解釈の失敗も検証の順番が来るまで保留します。
	AchievementParams *goalcondition.ParamsFields
	// Attributes は未検証の絞り込み条件です。nil の意味は AchievementParams と同じで、条件なしは空の値で表します。
	Attributes                  *goalcondition.AttributesFields
	InvertValue                 bool
	InvertPercentage            bool
	GaugeStart                  float64
	ApplyGaugeStartToPercentage bool
}

// GoalOutput は目標API向けの出力です。
type GoalOutput struct {
	ID                          uint32
	GroupID                     *uint32
	Title                       string
	AchievementType             string
	AchievementParams           goalcondition.Params
	Attributes                  goalcondition.Attributes
	InvertValue                 bool
	InvertPercentage            bool
	GaugeStart                  float64
	ApplyGaugeStartToPercentage bool
	SortOrder                   uint16
	CreatedAt                   time.Time
}
