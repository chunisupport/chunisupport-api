package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"
	"unicode"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainmasterdata "github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/goalcondition"
	"github.com/chunisupport/chunisupport-api/internal/info"
)

var (
	ErrGoalLimitExceeded       = errors.New("goal limit exceeded")
	ErrGoalNotFound            = errors.New("goal not found")
	ErrInvalidGoalInput        = errors.New("invalid goal input")
	ErrInvalidGoalTitle        = errors.New("invalid goal title")
	ErrInvalidAchievementType  = errors.New("invalid achievement type")
	ErrInvalidAchievementParam = errors.New("invalid achievement params")
	ErrInvalidGoalAttributes   = errors.New("invalid goal attributes")
	ErrInvalidGoalGaugeStart   = errors.New("invalid goal gauge start")
	ErrInvalidGoalOrder        = errors.New("invalid goal order")
)

type goalUsecase struct {
	db             repository.Executor
	tm             TransactionManager
	goalRepo       repository.GoalRepository
	groupRepo      repository.GoalGroupRepository
	masterProvider repository.GoalMasterProvider
}

// NewGoalUsecase は目標ユースケースを生成します。
// グループ所有権の検証漏れを配線時に検出できるよう、関連リポジトリはすべて必須依存とします。
func NewGoalUsecase(db repository.Executor, tm TransactionManager, goalRepo repository.GoalRepository, masterProvider repository.GoalMasterProvider, groupRepo repository.GoalGroupRepository) GoalUsecase {
	return &goalUsecase{db: db, tm: tm, goalRepo: goalRepo, groupRepo: groupRepo, masterProvider: masterProvider}
}

func (u *goalUsecase) List(ctx context.Context, userID int) ([]*GoalOutput, error) {
	goals, err := u.goalRepo.ListByUserID(ctx, u.db, userID)
	if err != nil {
		return nil, err
	}
	return u.toOutputs(ctx, goals)
}

func (u *goalUsecase) Create(ctx context.Context, userID int, input *GoalInput) (*GoalOutput, error) {
	validated, err := u.validateInput(ctx, input)
	if err != nil {
		return nil, err
	}

	var created *entity.Goal
	err = u.tm.Transactional(ctx, func(tx repository.Executor) error {
		if err := u.goalRepo.LockUserByID(ctx, tx, userID); err != nil {
			return err
		}
		count, err := u.goalRepo.CountByUserID(ctx, tx, userID)
		if err != nil {
			return err
		}
		if count >= info.GoalMaxPerUser {
			return ErrGoalLimitExceeded
		}
		if err := u.validateGroupOwnership(ctx, tx, userID, input.GroupID); err != nil {
			return err
		}
		groupCount, err := u.goalRepo.CountByUserIDAndGroupID(ctx, tx, userID, input.GroupID)
		if err != nil {
			return err
		}
		goal := &entity.Goal{
			UserID:                      userID,
			GroupID:                     cloneUint32Pointer(input.GroupID),
			Title:                       validated.Title,
			AchievementTypeID:           validated.AchievementTypeID,
			AchievementParams:           validated.AchievementParams,
			Attributes:                  validated.Attributes,
			InvertValue:                 validated.InvertValue,
			InvertPercentage:            validated.InvertPercentage,
			GaugeStart:                  validated.GaugeStart,
			ApplyGaugeStartToPercentage: validated.ApplyGaugeStartToPercentage,
			// ユーザー単位の目標上限を検証済みのため、uint16の範囲を超えません。
			SortOrder: uint16(groupCount + 1), // #nosec G115
		}
		if err := u.goalRepo.Create(ctx, tx, goal); err != nil {
			return err
		}
		created, err = u.goalRepo.FindByIDAndUserID(ctx, tx, goal.ID, userID)
		return err
	})
	if err != nil {
		return nil, err
	}
	outs, err := u.toOutputs(ctx, []*entity.Goal{created})
	if err != nil {
		return nil, err
	}
	return outs[0], nil
}

func (u *goalUsecase) Update(ctx context.Context, userID int, id uint32, input *GoalInput) (*GoalOutput, error) {
	validated, err := u.validateInput(ctx, input)
	if err != nil {
		return nil, err
	}
	// Create と同様に、読み出しから保存までを単一トランザクションで扱い、
	// 並行する削除/更新による read-modify-write の競合を防ぐ。
	var goal *entity.Goal
	err = u.tm.Transactional(ctx, func(tx repository.Executor) error {
		if err := u.goalRepo.LockUserByID(ctx, tx, userID); err != nil {
			return err
		}
		g, err := u.goalRepo.FindByIDAndUserID(ctx, tx, id, userID)
		if err != nil {
			if errors.Is(err, repository.ErrGoalNotFound) {
				return ErrGoalNotFound
			}
			return err
		}
		if err := u.validateGroupOwnership(ctx, tx, userID, input.GroupID); err != nil {
			return err
		}
		if !equalUint32Pointers(g.GroupID, input.GroupID) {
			goals, err := u.goalRepo.ListByUserID(ctx, tx, userID)
			if err != nil {
				return err
			}
			arrangement, err := entity.NewGoalArrangement(userID, goals)
			if err != nil {
				return fmt.Errorf("%w: %w", ErrInternalError, err)
			}
			if err := arrangement.Move(g.ID, input.GroupID); err != nil {
				return fmt.Errorf("%w: %w", ErrInternalError, err)
			}
			if err := u.goalRepo.SaveGoalArrangement(ctx, tx, arrangement); err != nil {
				return err
			}
			g.GroupID = cloneUint32Pointer(input.GroupID)
			for _, arrangedGoal := range arrangement.Goals() {
				if arrangedGoal.ID == g.ID {
					g.SortOrder = arrangedGoal.SortOrder
					break
				}
			}
		}
		g.Title = validated.Title
		g.AchievementTypeID = validated.AchievementTypeID
		g.AchievementParams = validated.AchievementParams
		g.Attributes = validated.Attributes
		g.InvertValue = validated.InvertValue
		g.InvertPercentage = validated.InvertPercentage
		g.GaugeStart = validated.GaugeStart
		g.ApplyGaugeStartToPercentage = validated.ApplyGaugeStartToPercentage
		if err := u.goalRepo.Save(ctx, tx, g); err != nil {
			if errors.Is(err, repository.ErrGoalNotFound) {
				return ErrGoalNotFound
			}
			return err
		}
		goal = g
		return nil
	})
	if err != nil {
		return nil, err
	}
	outs, err := u.toOutputs(ctx, []*entity.Goal{goal})
	if err != nil {
		return nil, err
	}
	return outs[0], nil
}

func (u *goalUsecase) Delete(ctx context.Context, userID int, id uint32) error {
	return u.tm.Transactional(ctx, func(tx repository.Executor) error {
		if err := u.goalRepo.LockUserByID(ctx, tx, userID); err != nil {
			return err
		}
		goals, err := u.goalRepo.ListByUserID(ctx, tx, userID)
		if err != nil {
			return err
		}
		arrangement, err := entity.NewGoalArrangement(userID, goals)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrInternalError, err)
		}
		if err := arrangement.Remove(id); errors.Is(err, entity.ErrGoalArrangementMissing) {
			return ErrGoalNotFound
		} else if err != nil {
			return fmt.Errorf("%w: %w", ErrInternalError, err)
		}
		if err := u.goalRepo.DeleteByIDAndUserID(ctx, tx, id, userID); err != nil {
			if errors.Is(err, repository.ErrGoalNotFound) {
				return ErrGoalNotFound
			}
			return err
		}
		return u.goalRepo.SaveGoalArrangement(ctx, tx, arrangement)
	})
}

// Reorder は所有目標の完全なID集合だけを受け付け、欠落や他ユーザーIDの混入を防ぎます。
func (u *goalUsecase) Reorder(ctx context.Context, userID int, groupID *uint32, orderedGoalIDs []uint32) error {
	return u.tm.Transactional(ctx, func(tx repository.Executor) error {
		if err := u.goalRepo.LockUserByID(ctx, tx, userID); err != nil {
			return err
		}
		goals, err := u.goalRepo.ListByUserID(ctx, tx, userID)
		if err != nil {
			return err
		}
		if err := u.validateGroupOwnership(ctx, tx, userID, groupID); err != nil {
			return err
		}
		arrangement, err := entity.NewGoalArrangement(userID, goals)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrInternalError, err)
		}
		if err := arrangement.Reorder(groupID, orderedGoalIDs); err != nil {
			return ErrInvalidGoalOrder
		}
		return u.goalRepo.SaveGoalArrangement(ctx, tx, arrangement)
	})
}

func (u *goalUsecase) validateGroupOwnership(ctx context.Context, exec repository.Executor, userID int, groupID *uint32) error {
	if groupID == nil {
		return nil
	}
	if _, err := u.groupRepo.FindByIDAndUserID(ctx, exec, *groupID, userID); err != nil {
		if errors.Is(err, repository.ErrGoalGroupNotFound) {
			return ErrGoalGroupNotFound
		}
		return err
	}
	return nil
}

func equalUint32Pointers(a, b *uint32) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

func cloneUint32Pointer(value *uint32) *uint32 {
	if value == nil {
		return nil
	}
	return new(*value)
}

type validatedGoalInput struct {
	Title                       string
	AchievementTypeID           int
	AchievementParams           goalcondition.Params
	Attributes                  goalcondition.Attributes
	InvertValue                 bool
	InvertPercentage            bool
	GaugeStart                  float64
	ApplyGaugeStartToPercentage bool
}

func (u *goalUsecase) validateInput(ctx context.Context, input *GoalInput) (*validatedGoalInput, error) {
	if input == nil {
		return nil, ErrInvalidGoalInput
	}
	title := strings.TrimSpace(input.Title)
	if title == "" || len([]rune(title)) > 30 || hasControlCharacter(title) {
		return nil, ErrInvalidGoalTitle
	}
	masters := u.masterProvider.GoalMasters()
	if masters == nil {
		return nil, ErrInternalError
	}
	item, ok := masters.AchievementTypesByCode[input.AchievementType]
	if !ok {
		return nil, ErrInvalidAchievementType
	}
	achievementType := goalcondition.AchievementType(input.AchievementType)
	if input.Attributes == nil {
		return nil, ErrInvalidGoalAttributes
	}
	attributes, err := goalcondition.NewAttributes(achievementType, *input.Attributes, goalAttributeMasters(masters))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidGoalAttributes, err)
	}
	if input.AchievementParams == nil {
		return nil, ErrInvalidAchievementParam
	}
	params, err := goalcondition.NewParams(achievementType, *input.AchievementParams)
	if errors.Is(err, goalcondition.ErrUnknownAchievementType) {
		return nil, fmt.Errorf("%w: %w", ErrInvalidAchievementType, err)
	} else if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidAchievementParam, err)
	}
	if err := validateGaugeStart(achievementType, input.GaugeStart); err != nil {
		return nil, err
	}
	if err := u.validateDynamicUpperBound(ctx, achievementType, goalTargetFilter(masters, attributes, params), params); err != nil {
		return nil, err
	}
	return &validatedGoalInput{
		Title:             title,
		AchievementTypeID: item.ID,
		AchievementParams: params,
		Attributes:        attributes,
		InvertValue:       input.InvertValue,
		InvertPercentage:  input.InvertPercentage,
		GaugeStart:        input.GaugeStart,
		// スタート位置が0なら達成率は従来どおりで、平均スコア目標は割合の代わりに残り点数を表示するため、
		// どちらも意味のない適用指定は保存しない。
		ApplyGaugeStartToPercentage: input.ApplyGaugeStartToPercentage && input.GaugeStart > 0 && achievementType != goalcondition.AvgScore,
	}, nil
}

// validateGaugeStart はゲージのスタート位置を目標種別の現在値と同じ単位として検証します。
// 目標値は「すべて」「残数」「割合」で動的に決まり、マスタ更新で変わるため、
// スタート位置が目標値未満かどうかはここでは判定せず、表示側で扱います。
func validateGaugeStart(achievementType goalcondition.AchievementType, gaugeStart float64) error {
	if gaugeStart < 0 || gaugeStart > info.GoalGaugeStartMax {
		return ErrInvalidGoalGaugeStart
	}
	var valid bool
	switch achievementType {
	case goalcondition.OverpowerValue:
		valid = vo.IsScale(gaugeStart, info.GoalGaugeStartDecimalScale)
	case goalcondition.OverpowerPercent:
		valid = gaugeStart <= info.MaxOfficialOverpowerPercent && vo.IsScale(gaugeStart, info.GoalGaugeStartDecimalScale)
	case goalcondition.AvgScore:
		valid = gaugeStart <= info.TheoreticalScore && vo.IsScale(gaugeStart, 0)
	default:
		// 件数系と総スコアは整数の現在値を持つため、スタート位置も整数に限る。
		valid = vo.IsScale(gaugeStart, 0)
	}
	if !valid {
		return ErrInvalidGoalGaugeStart
	}
	return nil
}

// goalAttributeMasters は絞り込み条件の検証に必要なマスタの照会だけをドメインへ渡します。
func goalAttributeMasters(masters *domainmasterdata.GoalMasters) goalcondition.AttributeMasters {
	return goalcondition.AttributeMasters{
		HasDifficulty: func(id int) bool {
			_, ok := masters.DifficultyNamesByID[id]
			return ok
		},
		HasGenre: func(id int) bool {
			_, ok := masters.GenreNamesByID[id]
			return ok
		},
		HasVersion: func(id int) bool {
			_, ok := masters.VersionsByID[id]
			return ok
		},
		NameFolderSortOrder: func(code string) (int, bool) {
			folder, ok := masters.NameFoldersByCode[code]
			return folder.SortOrder, ok
		},
	}
}

func findNextVersionReleasedAt(masters *domainmasterdata.GoalMasters, releasedAt time.Time) *time.Time {
	var next *time.Time
	for _, candidate := range masters.VersionsByID {
		if !candidate.ReleasedAt.After(releasedAt) {
			continue
		}
		if next == nil || candidate.ReleasedAt.Before(*next) {
			t := candidate.ReleasedAt
			next = &t
		}
	}
	return next
}

// goalTargetFilter は検証済みの条件を対象譜面の検索条件へ変換します。
func goalTargetFilter(masters *domainmasterdata.GoalMasters, attributes goalcondition.Attributes, params goalcondition.Params) repository.GoalTargetFilter {
	fields := attributes.Fields()
	filter := repository.GoalTargetFilter{
		DifficultyIDs: fields.DifficultyIDs.Values(),
		GenreIDs:      fields.GenreIDs.Values(),
		OPTargetOnly:  fields.ChartTarget.IsPresent(),
	}
	for _, id := range fields.VersionIDs.Values() {
		releasedAt := masters.VersionsByID[id].ReleasedAt
		filter.VersionRanges = append(filter.VersionRanges, repository.VersionRange{
			From: releasedAt,
			To:   findNextVersionReleasedAt(masters, releasedAt),
		})
	}
	for _, code := range fields.NameFolderCodes.Values() {
		filter.NameFolderIDs = append(filter.NameFolderIDs, masters.NameFoldersByCode[code].ID)
	}
	if constRange, ok := fields.Const.Get(); ok {
		if constMin, ok := constRange.Min.Get(); ok {
			filter.ConstMin = &constMin
		}
		if constMax, ok := constRange.Max.Get(); ok {
			filter.ConstMax = &constMax
		}
	}
	// rating を指定できるのは rating_count だけであることを Params が保証する。
	if rating, ok := params.Fields().Rating.Get(); ok {
		ratingHundredths := int64(math.Round(rating * 100))
		filter.MinTheoreticalRatingHundredths = &ratingHundredths
	}
	return filter
}

func (u *goalUsecase) validateDynamicUpperBound(ctx context.Context, achievementType goalcondition.AchievementType, filter repository.GoalTargetFilter, params goalcondition.Params) error {
	stats, err := u.goalRepo.GetTargetStats(ctx, u.db, filter)
	if err != nil {
		return err
	}

	// 理由コードは docs/error_code_reason_codes.md で公開している値のため、種別ごとに使い分ける。
	var limit float64
	targetReason, remainingReason := "count_over_dynamic_max", "remaining_over_dynamic_max"
	switch achievementType {
	case goalcondition.RankCount, goalcondition.ScoreCount, goalcondition.HardLampCount, goalcondition.ComboLampCount, goalcondition.FullChainCount:
		limit = float64(stats.ChartCount)
	case goalcondition.RatingCount:
		if stats.ChartCount == 0 {
			slog.InfoContext(ctx, "goal validation failed", "reason", "rating_count_no_reachable_charts", "achievement_type", achievementType)
			return ErrInvalidAchievementParam
		}
		limit = float64(stats.ChartCount)
	case goalcondition.RainbowCount:
		limit = float64(stats.SongCount)
	case goalcondition.TotalScore:
		limit = float64(stats.ChartCount) * float64(info.TheoreticalScore)
		targetReason, remainingReason = "total_score_over_dynamic_max", "total_score_remaining_over_dynamic_max"
	case goalcondition.OverpowerValue:
		limit = info.CalcTheoreticalOverpowerTotal(stats.TotalChartConst, stats.ChartCount)
		targetReason, remainingReason = "overpower_value_over_dynamic_max", "overpower_value_remaining_over_dynamic_max"
	default:
		// 平均スコアと割合(0-100)は固定範囲で検証済みのため、動的上限は不要
		return nil
	}

	fields := params.Fields()
	// 件数と合計値は成果種別ごとにどちらか一方だけを指定できるため、同じ上限で判定する。
	target, hasTarget := fields.Total.Get()
	if count, ok := fields.Count.Get(); ok {
		target, hasTarget = float64(count), true
	}
	if hasTarget && target > limit {
		slog.InfoContext(ctx, "goal validation failed", "reason", targetReason, "achievement_type", achievementType, "input", target, "max", limit)
		return ErrInvalidAchievementParam
	}
	if remaining, ok := fields.Remaining.Get(); ok && remaining > limit {
		slog.InfoContext(ctx, "goal validation failed", "reason", remainingReason, "achievement_type", achievementType, "input", remaining, "max", limit)
		return ErrInvalidAchievementParam
	}
	return nil
}

func hasControlCharacter(value string) bool {
	for _, r := range value {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

func (u *goalUsecase) toOutputs(ctx context.Context, goals []*entity.Goal) ([]*GoalOutput, error) {
	masters := u.masterProvider.GoalMasters()
	if masters == nil {
		return nil, ErrInternalError
	}
	outs := make([]*GoalOutput, 0, len(goals))
	for _, g := range goals {
		typeCode := masters.AchievementTypesByID[g.AchievementTypeID]
		if typeCode == "" {
			slog.ErrorContext(ctx, "achievement type code not found in master cache", "goal_id", g.ID, "achievement_type_id", g.AchievementTypeID)
			return nil, ErrInternalError
		}
		outs = append(outs, &GoalOutput{
			ID:                          g.ID,
			GroupID:                     cloneUint32Pointer(g.GroupID),
			Title:                       g.Title,
			AchievementType:             typeCode,
			AchievementParams:           g.AchievementParams,
			Attributes:                  g.Attributes,
			InvertValue:                 g.InvertValue,
			InvertPercentage:            g.InvertPercentage,
			GaugeStart:                  g.GaugeStart,
			ApplyGaugeStartToPercentage: g.ApplyGaugeStartToPercentage,
			SortOrder:                   g.SortOrder,
			CreatedAt:                   g.CreatedAt,
		})
	}
	return outs, nil
}
