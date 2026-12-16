package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainmasterdata "github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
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
func NewGoalUsecase(db repository.Executor, tm TransactionManager, goalRepo repository.GoalRepository, masterProvider repository.GoalMasterProvider, groupRepo repository.GoalGroupRepository) GoalUsecaseWithTransferValidation {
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
	AchievementParams           []byte
	Attributes                  []byte
	InvertValue                 bool
	InvertPercentage            bool
	GaugeStart                  float64
	ApplyGaugeStartToPercentage bool
}

type goalAttributeFilter struct {
	DifficultyIDs []int
	ConstMin      *float64
	ConstMax      *float64
	GenreIDs      []int
	VersionRanges []repository.VersionRange
	NameFolderIDs []int
	OPTargetOnly  bool
}

type goalAchievementParam struct {
	Score          *int
	Rating         *float64
	Count          *int
	Total          *float64
	RemainingInt   *int64
	RemainingFloat *float64
	Percent        *float64
}

func (u *goalUsecase) validateInput(ctx context.Context, input *GoalInput) (*validatedGoalInput, error) {
	validated, attrs, params, err := u.validateInputStatic(input)
	if err != nil {
		return nil, err
	}
	if err := u.validateDynamicUpperBound(ctx, input.AchievementType, attrs, params); err != nil {
		return nil, err
	}
	return validated, nil
}

func (u *goalUsecase) validateInputStatic(input *GoalInput) (*validatedGoalInput, *goalAttributeFilter, *goalAchievementParam, error) {
	if input == nil {
		return nil, nil, nil, ErrInvalidGoalInput
	}
	title := strings.TrimSpace(input.Title)
	if title == "" || len([]rune(title)) > 30 || hasControlCharacter(title) {
		return nil, nil, nil, ErrInvalidGoalTitle
	}
	masters := u.masterProvider.GoalMasters()
	if masters == nil {
		return nil, nil, nil, ErrInternalError
	}
	item, ok := masters.AchievementTypesByCode[input.AchievementType]
	if !ok {
		return nil, nil, nil, ErrInvalidAchievementType
	}
	attrsRaw, attrsFilter, err := validateAttributes(input.Attributes, masters, input.AchievementType)
	if err != nil {
		return nil, nil, nil, err
	}
	paramsRaw, params, err := validateAchievementParams(input.AchievementType, input.AchievementParams)
	if err != nil {
		return nil, nil, nil, err
	}
	if err := validateGaugeStart(input.AchievementType, input.GaugeStart); err != nil {
		return nil, nil, nil, err
	}
	return &validatedGoalInput{
		Title:             title,
		AchievementTypeID: item.ID,
		AchievementParams: paramsRaw,
		Attributes:        attrsRaw,
		InvertValue:       input.InvertValue,
		InvertPercentage:  input.InvertPercentage,
		GaugeStart:        input.GaugeStart,
		// スタート位置が0なら達成率は従来どおりで、平均スコア目標は割合の代わりに残り点数を表示するため、
		// どちらも意味のない適用指定は保存しない。
		ApplyGaugeStartToPercentage: input.ApplyGaugeStartToPercentage && input.GaugeStart > 0 && input.AchievementType != "avg_score",
	}, attrsFilter, params, nil
}

// validateGaugeStart はゲージのスタート位置を目標種別の現在値と同じ単位として検証します。
// 目標値は「すべて」「残数」「割合」で動的に決まり、マスタ更新で変わるため、
// スタート位置が目標値未満かどうかはここでは判定せず、表示側で扱います。
func validateGaugeStart(achievementType string, gaugeStart float64) error {
	if gaugeStart < 0 || gaugeStart > info.GoalGaugeStartMax {
		return ErrInvalidGoalGaugeStart
	}
	var valid bool
	switch achievementType {
	case "overpower_value":
		valid = isScale(gaugeStart, info.GoalGaugeStartDecimalScale)
	case "overpower_percent":
		valid = gaugeStart <= info.MaxOfficialOverpowerPercent && isScale(gaugeStart, info.GoalGaugeStartDecimalScale)
	case "avg_score":
		valid = gaugeStart <= info.TheoreticalScore && isScale(gaugeStart, 0)
	default:
		// 件数系と総スコアは整数の現在値を持つため、スタート位置も整数に限る。
		valid = isScale(gaugeStart, 0)
	}
	if !valid {
		return ErrInvalidGoalGaugeStart
	}
	return nil
}

func validateAttributes(
	raw []byte,
	masters *domainmasterdata.GoalMasters,
	achievementType string,
) ([]byte, *goalAttributeFilter, error) {
	var attrs map[string]json.RawMessage
	if len(raw) == 0 {
		return []byte("{}"), &goalAttributeFilter{}, nil
	}
	if err := json.Unmarshal(raw, &attrs); err != nil {
		return nil, nil, ErrInvalidGoalAttributes
	}
	allowed := map[string]bool{"diff": true, "const": true, "const_filter_mode": true, "genre": true, "ver": true, "name_folder": true, "chart_target": true}
	for k := range attrs {
		if !allowed[k] {
			return nil, nil, ErrInvalidGoalAttributes
		}
	}
	if achievementType == "rainbow_count" {
		for _, key := range []string{"diff", "const", "const_filter_mode", "chart_target"} {
			if _, ok := attrs[key]; ok {
				return nil, nil, ErrInvalidGoalAttributes
			}
		}
	}

	result := &goalAttributeFilter{}
	if v, ok := attrs["chart_target"]; ok {
		var chartTarget string
		if err := json.Unmarshal(v, &chartTarget); err != nil || chartTarget != info.GoalChartTargetOP {
			return nil, nil, ErrInvalidGoalAttributes
		}
		result.OPTargetOnly = true
	}
	if result.OPTargetOnly {
		if _, ok := attrs["diff"]; ok {
			return nil, nil, ErrInvalidGoalAttributes
		}
	}
	if ids, ok, err := validateAndNormalizeAttributeIDs(attrs, "diff", func(id int) bool {
		_, exists := masters.DifficultyNamesByID[id]
		return exists
	}); err != nil {
		return nil, nil, err
	} else if ok {
		result.DifficultyIDs = ids
	}
	if v, ok := attrs["const"]; ok {
		var c struct {
			Min *float64 `json:"min"`
			Max *float64 `json:"max"`
		}
		if err := json.Unmarshal(v, &c); err != nil {
			return nil, nil, ErrInvalidGoalAttributes
		}

		minConst := info.ChartConstMin
		maxConst := info.ChartConstMax
		if c.Min != nil {
			if !isScale(*c.Min, 1) {
				return nil, nil, ErrInvalidGoalAttributes
			}
			minConst = *c.Min
		}
		if c.Max != nil {
			if !isScale(*c.Max, 1) {
				return nil, nil, ErrInvalidGoalAttributes
			}
			maxConst = *c.Max
		}
		if minConst < info.ChartConstMin || maxConst > info.ChartConstMax || minConst > maxConst {
			return nil, nil, ErrInvalidGoalAttributes
		}

		normalizedConst, err := json.Marshal(struct {
			Min float64 `json:"min"`
			Max float64 `json:"max"`
		}{Min: minConst, Max: maxConst})
		if err != nil {
			return nil, nil, ErrInvalidGoalAttributes
		}
		attrs["const"] = normalizedConst
		result.ConstMin = &minConst
		result.ConstMax = &maxConst
	}
	// 入力モードはクライアントが再編集時に入力方法を復元するための値で、絞り込みには常に const を使う。
	if v, ok := attrs["const_filter_mode"]; ok {
		var mode string
		if err := json.Unmarshal(v, &mode); err != nil || (mode != info.GoalConstFilterModeLevel && mode != info.GoalConstFilterModeNumber) {
			return nil, nil, ErrInvalidGoalAttributes
		}
	}
	if ids, ok, err := validateAndNormalizeAttributeIDs(attrs, "genre", func(id int) bool {
		_, exists := masters.GenreNamesByID[id]
		return exists
	}); err != nil {
		return nil, nil, err
	} else if ok {
		result.GenreIDs = ids
	}
	if ids, ok, err := validateAndNormalizeAttributeIDs(attrs, "ver", func(id int) bool {
		_, exists := masters.VersionsByID[id]
		return exists
	}); err != nil {
		return nil, nil, err
	} else if ok {
		ranges := make([]repository.VersionRange, 0, len(ids))
		for _, id := range ids {
			version := masters.VersionsByID[id]
			ranges = append(ranges, repository.VersionRange{
				From: version.ReleasedAt,
				To:   findNextVersionReleasedAt(masters, version.ReleasedAt),
			})
		}
		result.VersionRanges = ranges
	}
	if ids, ok, err := validateAndNormalizeNameFolderCodes(attrs, masters.NameFoldersByCode); err != nil {
		return nil, nil, err
	} else if ok {
		result.NameFolderIDs = ids
	}
	canon, err := json.Marshal(attrs)
	if err != nil {
		return nil, nil, ErrInvalidGoalAttributes
	}
	return canon, result, nil
}

func parseIntOrIntSlice(raw json.RawMessage) ([]int, error) {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}

	parseInt := func(value float64) (int, error) {
		if math.Trunc(value) != value {
			return 0, errors.New("value is not an integer")
		}
		parsed := int(value)
		if float64(parsed) != value {
			return 0, errors.New("integer value out of range")
		}
		return parsed, nil
	}

	var ids []int
	switch value := v.(type) {
	case float64:
		parsed, err := parseInt(value)
		if err != nil {
			return nil, err
		}
		ids = []int{parsed}
	case []any:
		if len(value) == 0 {
			return nil, errors.New("empty int slice")
		}
		ids = make([]int, 0, len(value))
		for _, item := range value {
			floatValue, ok := item.(float64)
			if !ok {
				return nil, errors.New("slice contains non-integer value")
			}
			parsed, err := parseInt(floatValue)
			if err != nil {
				return nil, err
			}
			ids = append(ids, parsed)
		}
	default:
		return nil, errors.New("unsupported type for int or int slice")
	}

	slices.Sort(ids)
	normalized := slices.Compact(ids)
	return normalized, nil
}

func validateAndNormalizeAttributeIDs(attrs map[string]json.RawMessage, key string, isValidID func(int) bool) ([]int, bool, error) {
	v, ok := attrs[key]
	if !ok {
		return nil, false, nil
	}

	ids, err := parseIntOrIntSlice(v)
	if err != nil {
		return nil, false, ErrInvalidGoalAttributes
	}
	for _, id := range ids {
		if !isValidID(id) {
			return nil, false, ErrInvalidGoalAttributes
		}
	}

	normalized, err := json.Marshal(normalizeIntOrSlice(ids))
	if err != nil {
		return nil, false, ErrInvalidGoalAttributes
	}
	attrs[key] = normalized
	return ids, true, nil
}

// validateAndNormalizeNameFolderCodes は楽曲名順フォルダのコード指定を検証し、表示順に正規化します。
// 戻り値は絞り込みに使う内部ID、キーの有無、検証エラーです。
func validateAndNormalizeNameFolderCodes(attrs map[string]json.RawMessage, nameFolders map[string]domainmasterdata.NameFolder) ([]int, bool, error) {
	v, ok := attrs["name_folder"]
	if !ok {
		return nil, false, nil
	}

	var codes []string
	var single string
	if err := json.Unmarshal(v, &single); err == nil {
		codes = []string{single}
	} else if err := json.Unmarshal(v, &codes); err != nil || len(codes) == 0 {
		return nil, false, ErrInvalidGoalAttributes
	}

	folders := make([]domainmasterdata.NameFolder, 0, len(codes))
	for _, code := range codes {
		folder, exists := nameFolders[code]
		if !exists {
			return nil, false, ErrInvalidGoalAttributes
		}
		folders = append(folders, folder)
	}
	slices.SortFunc(folders, func(a, b domainmasterdata.NameFolder) int { return a.SortOrder - b.SortOrder })
	folders = slices.CompactFunc(folders, func(a, b domainmasterdata.NameFolder) bool { return a.Code == b.Code })

	ids := make([]int, 0, len(folders))
	normalizedCodes := make([]string, 0, len(folders))
	for _, folder := range folders {
		ids = append(ids, folder.ID)
		normalizedCodes = append(normalizedCodes, folder.Code)
	}
	var normalized any = normalizedCodes
	if len(normalizedCodes) == 1 {
		normalized = normalizedCodes[0]
	}
	encoded, err := json.Marshal(normalized)
	if err != nil {
		return nil, false, ErrInvalidGoalAttributes
	}
	attrs["name_folder"] = encoded
	return ids, true, nil
}

func normalizeIntOrSlice(ids []int) any {
	if len(ids) == 1 {
		return ids[0]
	}
	return ids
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

func hasOnlyKeys(m map[string]json.RawMessage, allowed ...string) bool {
	for k := range m {
		if !slices.Contains(allowed, k) {
			return false
		}
	}
	return true
}

func validateAchievementParams(achievementType string, raw []byte) ([]byte, *goalAchievementParam, error) {
	if len(raw) == 0 {
		return nil, nil, ErrInvalidAchievementParam
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, nil, ErrInvalidAchievementParam
	}
	result := &goalAchievementParam{}
	scoreCountTypes := map[string]bool{"rank_count": true, "score_count": true}
	switch {
	case scoreCountTypes[achievementType]:
		if len(m) < 1 || !hasOnlyKeys(m, "score", "count", "remaining", "percent") {
			return nil, nil, ErrInvalidAchievementParam
		}
		score, ok, err := parseOptional[int](m["score"])
		if err != nil || !ok || score < 0 || score > info.TheoreticalScore {
			return nil, nil, ErrInvalidAchievementParam
		}
		result.Score = &score

		count, countOK, err := parseOptional[int](m["count"])
		if err != nil {
			return nil, nil, ErrInvalidAchievementParam
		}
		remaining, remOK, err := parseOptional[int64](m["remaining"])
		if err != nil {
			return nil, nil, ErrInvalidAchievementParam
		}
		percent, pctOK, err := parseOptional[float64](m["percent"])
		if err != nil {
			return nil, nil, ErrInvalidAchievementParam
		}

		cnt := countBoolToInt(countOK) + countBoolToInt(remOK) + countBoolToInt(pctOK)
		if cnt > 1 {
			return nil, nil, ErrInvalidAchievementParam
		}

		if countOK {
			if count < 1 {
				return nil, nil, ErrInvalidAchievementParam
			}
			result.Count = &count
		}
		if remOK {
			if remaining < 0 {
				return nil, nil, ErrInvalidAchievementParam
			}
			result.RemainingInt = &remaining
		}
		if pctOK {
			if percent < 0 || percent > 100 {
				return nil, nil, ErrInvalidAchievementParam
			}
			result.Percent = &percent
		}
	case achievementType == "rating_count":
		if !hasOnlyKeys(m, "rating", "count", "remaining", "percent") {
			return nil, nil, ErrInvalidAchievementParam
		}
		rating, ratingOK, err := parseOptional[float64](m["rating"])
		if err != nil || !ratingOK || rating < 0.01 || !isScale(rating, 2) {
			return nil, nil, ErrInvalidAchievementParam
		}
		result.Rating = &rating

		count, countOK, err := parseOptional[int](m["count"])
		if err != nil {
			return nil, nil, ErrInvalidAchievementParam
		}
		remaining, remOK, err := parseOptional[int64](m["remaining"])
		if err != nil {
			return nil, nil, ErrInvalidAchievementParam
		}
		percent, pctOK, err := parseOptional[float64](m["percent"])
		if err != nil {
			return nil, nil, ErrInvalidAchievementParam
		}
		if countBoolToInt(countOK)+countBoolToInt(remOK)+countBoolToInt(pctOK) > 1 {
			return nil, nil, ErrInvalidAchievementParam
		}
		if countOK {
			if count < 1 {
				return nil, nil, ErrInvalidAchievementParam
			}
			result.Count = &count
		}
		if remOK {
			if remaining < 0 {
				return nil, nil, ErrInvalidAchievementParam
			}
			result.RemainingInt = &remaining
		}
		if pctOK {
			if percent < 0 || percent > 100 {
				return nil, nil, ErrInvalidAchievementParam
			}
			result.Percent = &percent
		}
	case achievementType == "avg_score":
		var score int
		if len(m) != 1 || !hasOnlyKeys(m, "score") || json.Unmarshal(m["score"], &score) != nil || score < 0 || score > info.TheoreticalScore {
			return nil, nil, ErrInvalidAchievementParam
		}
		result.Score = &score
	case achievementType == "hardlamp_count" || achievementType == "combolamp_count" || achievementType == "fullchain_count" || achievementType == "rainbow_count":
		if !hasOnlyKeys(m, "lamp", "count", "remaining", "percent") {
			return nil, nil, ErrInvalidAchievementParam
		}
		var lamp string
		if achievementType != "rainbow_count" {
			if len(m) < 1 || json.Unmarshal(m["lamp"], &lamp) != nil {
				return nil, nil, ErrInvalidAchievementParam
			}
		} else if _, ok := m["lamp"]; ok {
			return nil, nil, ErrInvalidAchievementParam
		}

		count, countOK, err := parseOptional[int](m["count"])
		if err != nil {
			return nil, nil, ErrInvalidAchievementParam
		}
		remaining, remOK, err := parseOptional[int64](m["remaining"])
		if err != nil {
			return nil, nil, ErrInvalidAchievementParam
		}
		percent, pctOK, err := parseOptional[float64](m["percent"])
		if err != nil {
			return nil, nil, ErrInvalidAchievementParam
		}

		cnt := countBoolToInt(countOK) + countBoolToInt(remOK) + countBoolToInt(pctOK)
		if cnt > 1 {
			return nil, nil, ErrInvalidAchievementParam
		}

		if countOK && count < 1 {
			return nil, nil, ErrInvalidAchievementParam
		}

		switch achievementType {
		case "hardlamp_count":
			if _, ok := info.HardLampAbbrevToName[lamp]; !ok {
				return nil, nil, ErrInvalidAchievementParam
			}
		case "combolamp_count":
			if _, ok := info.ComboLampAbbrevToName[lamp]; !ok {
				return nil, nil, ErrInvalidAchievementParam
			}
		case "fullchain_count":
			if _, ok := info.FullChainAbbrevToName[lamp]; !ok {
				return nil, nil, ErrInvalidAchievementParam
			}
		}

		if countOK {
			result.Count = &count
		}
		if remOK {
			if remaining < 0 {
				return nil, nil, ErrInvalidAchievementParam
			}
			result.RemainingInt = &remaining
		}
		if pctOK {
			if percent < 0 || percent > 100 {
				return nil, nil, ErrInvalidAchievementParam
			}
			result.Percent = &percent
		}
	case achievementType == "total_score":
		if !hasOnlyKeys(m, "total", "remaining", "percent") {
			return nil, nil, ErrInvalidAchievementParam
		}

		total, totalOK, err := parseOptional[int64](m["total"])
		if err != nil {
			return nil, nil, ErrInvalidAchievementParam
		}
		remaining, remOK, err := parseOptional[int64](m["remaining"])
		if err != nil {
			return nil, nil, ErrInvalidAchievementParam
		}
		percent, pctOK, err := parseOptional[float64](m["percent"])
		if err != nil {
			return nil, nil, ErrInvalidAchievementParam
		}

		cnt := countBoolToInt(totalOK) + countBoolToInt(remOK) + countBoolToInt(pctOK)
		if cnt > 1 {
			return nil, nil, ErrInvalidAchievementParam
		}

		if totalOK {
			if total < 0 {
				return nil, nil, ErrInvalidAchievementParam
			}
			totalFloat := float64(total)
			result.Total = &totalFloat
		}
		if remOK {
			if remaining < 0 {
				return nil, nil, ErrInvalidAchievementParam
			}
			result.RemainingInt = &remaining
		}
		if pctOK {
			if percent < 0 || percent > 100 {
				return nil, nil, ErrInvalidAchievementParam
			}
			result.Percent = &percent
		}
	case achievementType == "overpower_value":
		if !hasOnlyKeys(m, "total", "remaining", "percent") {
			return nil, nil, ErrInvalidAchievementParam
		}

		total, totalOK, err := parseOptional[float64](m["total"])
		if err != nil {
			return nil, nil, ErrInvalidAchievementParam
		}
		remaining, remOK, err := parseOptional[float64](m["remaining"])
		if err != nil {
			return nil, nil, ErrInvalidAchievementParam
		}
		percent, pctOK, err := parseOptional[float64](m["percent"])
		if err != nil {
			return nil, nil, ErrInvalidAchievementParam
		}

		cnt := countBoolToInt(totalOK) + countBoolToInt(remOK) + countBoolToInt(pctOK)
		if cnt > 1 {
			return nil, nil, ErrInvalidAchievementParam
		}

		if totalOK {
			if total < 0 || !isScale(total, 3) {
				return nil, nil, ErrInvalidAchievementParam
			}
			result.Total = &total
		}
		if remOK {
			if remaining < 0 || !isScale(remaining, 3) {
				return nil, nil, ErrInvalidAchievementParam
			}
			result.RemainingFloat = &remaining
		}
		if pctOK {
			if percent < 0 || percent > 100 || !isScale(percent, 3) {
				return nil, nil, ErrInvalidAchievementParam
			}
			result.Percent = &percent
		}
	case achievementType == "overpower_percent":
		var total float64
		if len(m) != 1 || json.Unmarshal(m["total"], &total) != nil || total < 0 || total > 100 || !isScale(total, 3) {
			return nil, nil, ErrInvalidAchievementParam
		}
		result.Total = &total
	default:
		return nil, nil, ErrInvalidAchievementType
	}
	b, err := json.Marshal(m)
	if err != nil {
		return nil, nil, ErrInvalidAchievementParam
	}
	return b, result, nil
}

func (u *goalUsecase) validateDynamicUpperBound(ctx context.Context, achievementType string, attrs *goalAttributeFilter, params *goalAchievementParam) error {
	stats, err := u.goalRepo.GetTargetStats(ctx, u.db, goalTargetFilter(attrs, achievementType, params))
	if err != nil {
		return err
	}
	return validateDynamicUpperBoundWithStats(ctx, achievementType, params, stats)
}

func goalTargetFilter(attrs *goalAttributeFilter, achievementType string, params *goalAchievementParam) repository.GoalTargetFilter {
	filter := repository.GoalTargetFilter{
		DifficultyIDs: attrs.DifficultyIDs,
		GenreIDs:      attrs.GenreIDs,
		VersionRanges: attrs.VersionRanges,
		NameFolderIDs: attrs.NameFolderIDs,
		ConstMin:      attrs.ConstMin,
		ConstMax:      attrs.ConstMax,
		OPTargetOnly:  attrs.OPTargetOnly,
	}
	if achievementType == "rating_count" && params.Rating != nil {
		ratingHundredths := int64(math.Round(*params.Rating * 100))
		filter.MinTheoreticalRatingHundredths = &ratingHundredths
	}
	return filter
}

func validateDynamicUpperBoundWithStats(ctx context.Context, achievementType string, params *goalAchievementParam, stats *repository.GoalTargetStats) error {
	switch achievementType {
	case "rank_count", "score_count", "hardlamp_count", "combolamp_count", "fullchain_count":
		if params.Count != nil && *params.Count > stats.ChartCount {
			slog.InfoContext(ctx, "goal validation failed", "reason", "count_over_dynamic_max", "achievement_type", achievementType, "input", *params.Count, "max", stats.ChartCount)
			return ErrInvalidAchievementParam
		}
		if params.RemainingInt != nil && *params.RemainingInt > int64(stats.ChartCount) {
			slog.InfoContext(ctx, "goal validation failed", "reason", "remaining_over_dynamic_max", "achievement_type", achievementType, "input", *params.RemainingInt, "max", stats.ChartCount)
			return ErrInvalidAchievementParam
		}
	case "rating_count":
		if stats.ChartCount == 0 {
			slog.InfoContext(ctx, "goal validation failed", "reason", "rating_count_no_reachable_charts", "achievement_type", achievementType)
			return ErrInvalidAchievementParam
		}
		if params.Count != nil && *params.Count > stats.ChartCount {
			slog.InfoContext(ctx, "goal validation failed", "reason", "count_over_dynamic_max", "achievement_type", achievementType, "input", *params.Count, "max", stats.ChartCount)
			return ErrInvalidAchievementParam
		}
		if params.RemainingInt != nil && *params.RemainingInt > int64(stats.ChartCount) {
			slog.InfoContext(ctx, "goal validation failed", "reason", "remaining_over_dynamic_max", "achievement_type", achievementType, "input", *params.RemainingInt, "max", stats.ChartCount)
			return ErrInvalidAchievementParam
		}
	case "rainbow_count":
		if params.Count != nil && *params.Count > stats.SongCount {
			slog.InfoContext(ctx, "goal validation failed", "reason", "count_over_dynamic_max", "achievement_type", achievementType, "input", *params.Count, "max", stats.SongCount)
			return ErrInvalidAchievementParam
		}
		if params.RemainingInt != nil && *params.RemainingInt > int64(stats.SongCount) {
			slog.InfoContext(ctx, "goal validation failed", "reason", "remaining_over_dynamic_max", "achievement_type", achievementType, "input", *params.RemainingInt, "max", stats.SongCount)
			return ErrInvalidAchievementParam
		}
	case "total_score":
		maxTotal := float64(stats.ChartCount) * float64(info.TheoreticalScore)
		if params.Total != nil {
			if *params.Total > maxTotal {
				slog.InfoContext(ctx, "goal validation failed", "reason", "total_score_over_dynamic_max", "input", *params.Total, "max", maxTotal)
				return ErrInvalidAchievementParam
			}
		}
		if params.RemainingInt != nil && *params.RemainingInt > int64(stats.ChartCount)*int64(info.TheoreticalScore) {
			slog.InfoContext(ctx, "goal validation failed", "reason", "total_score_remaining_over_dynamic_max", "input", *params.RemainingInt, "max", maxTotal)
			return ErrInvalidAchievementParam
		}
	case "overpower_value":
		maxTotal := info.CalcTheoreticalOverpowerTotal(stats.TotalChartConst, stats.ChartCount)
		if params.Total != nil {
			if *params.Total > maxTotal {
				slog.InfoContext(ctx, "goal validation failed", "reason", "overpower_value_over_dynamic_max", "input", *params.Total, "max", maxTotal)
				return ErrInvalidAchievementParam
			}
		}
		if params.RemainingFloat != nil && *params.RemainingFloat > maxTotal {
			slog.InfoContext(ctx, "goal validation failed", "reason", "overpower_value_remaining_over_dynamic_max", "input", *params.RemainingFloat, "max", maxTotal)
			return ErrInvalidAchievementParam
		}
	case "overpower_percent":
		// 割合(0-100)で扱うため動的上限は不要
	}

	return nil
}

// isScale は値が小数第scale位までで表せるかを判定します。
// 10^scale 倍した値の誤差で判定すると、16384.007 のように大きな値では
// 浮動小数点の丸め誤差が固定の許容誤差を超えて正しい入力を拒否するため、
// JSON から復元した値の最短表現で小数桁数を数えます。
// NaN や ±Inf は小数点を含まない文字列になり桁数の条件を満たしてしまうため、有限でない値は拒否します。
func isScale(v float64, scale int) bool {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return false
	}
	s := strconv.FormatFloat(v, 'f', -1, 64)
	dot := strings.IndexByte(s, '.')
	return dot < 0 || len(s)-dot-1 <= scale
}

func countBoolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func parseOptional[T any](raw json.RawMessage) (T, bool, error) {
	var zero T
	if len(raw) == 0 || slices.Equal(raw, json.RawMessage("null")) {
		return zero, false, nil
	}
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		return zero, false, err
	}
	return value, true, nil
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
		var p map[string]any
		if err := json.Unmarshal(g.AchievementParams, &p); err != nil {
			return nil, fmt.Errorf("failed to decode achievement params: %w", err)
		}
		var a map[string]any
		if err := json.Unmarshal(g.Attributes, &a); err != nil {
			return nil, fmt.Errorf("failed to decode attributes: %w", err)
		}
		outs = append(outs, &GoalOutput{
			ID:                          g.ID,
			GroupID:                     cloneUint32Pointer(g.GroupID),
			Title:                       g.Title,
			AchievementType:             typeCode,
			AchievementParams:           p,
			Attributes:                  a,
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
