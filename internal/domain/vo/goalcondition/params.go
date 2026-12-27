package goalcondition

import (
	"errors"
	"math"

	"github.com/chunisupport/chunisupport-api/internal/domain/constants"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo"
)

var (
	ErrUnknownAchievementType = errors.New("unknown goal achievement type")
	ErrInvalidParams          = errors.New("invalid goal achievement params")
)

// AchievementType は目標の成果種別コードです。
type AchievementType string

const (
	RankCount        AchievementType = "rank_count"
	ScoreCount       AchievementType = "score_count"
	RatingCount      AchievementType = "rating_count"
	AvgScore         AchievementType = "avg_score"
	HardLampCount    AchievementType = "hardlamp_count"
	ComboLampCount   AchievementType = "combolamp_count"
	FullChainCount   AchievementType = "fullchain_count"
	RainbowCount     AchievementType = "rainbow_count"
	TotalScore       AchievementType = "total_score"
	OverpowerValue   AchievementType = "overpower_value"
	OverpowerPercent AchievementType = "overpower_percent"
)

const (
	minRating             = 0.01
	ratingDecimalScale    = 2
	overpowerDecimalScale = constants.OverpowerDecimalPlaces
	maxPercent            = 100
)

// ParamsFields は成果種別ごとの達成条件が取り得る項目の全体です。
// どの項目を使えるかは成果種別で決まるため、検証済みの値が必要な場合は NewParams で Params を生成します。
type ParamsFields struct {
	Score     Field[int]
	Rating    Field[float64]
	Lamp      Field[string]
	Count     Field[int]
	Total     Field[float64]
	Remaining Field[float64]
	Percent   Field[float64]
}

// Params は目標の達成条件です。
type Params struct {
	fields       ParamsFields
	unrecognized string
}

// NewParams は成果種別に対応する項目と範囲を検証し、達成条件を生成します。
// 対象譜面数に応じた動的上限はDBの集計が必要なため、ここでは検証しません。
func NewParams(achievementType AchievementType, fields ParamsFields) (Params, error) {
	var allowed paramKeys
	var valid bool
	switch achievementType {
	case RankCount, ScoreCount:
		allowed = keyScore | countTargetKeys
		valid = hasValid(fields.Score, isScore) && hasValidCountTarget(fields)
	case RatingCount:
		allowed = keyRating | countTargetKeys
		valid = hasValid(fields.Rating, isRating) && hasValidCountTarget(fields)
	case AvgScore:
		allowed = keyScore
		// null は従来から0点の指定として受理・保存しているため、互換性のため許可する。
		valid = fields.Score.IsPresent() && isAbsentOrValid(fields.Score, isScore)
	case HardLampCount:
		allowed = keyLamp | countTargetKeys
		valid = hasValid(fields.Lamp, isKeyOf(constants.HardLampAbbrevToName)) && hasValidCountTarget(fields)
	case ComboLampCount:
		allowed = keyLamp | countTargetKeys
		valid = hasValid(fields.Lamp, isKeyOf(constants.ComboLampAbbrevToName)) && hasValidCountTarget(fields)
	case FullChainCount:
		allowed = keyLamp | countTargetKeys
		valid = hasValid(fields.Lamp, isKeyOf(constants.FullChainAbbrevToName)) && hasValidCountTarget(fields)
	case RainbowCount:
		allowed = countTargetKeys
		valid = hasValidCountTarget(fields)
	case TotalScore:
		allowed = totalTargetKeys
		valid = hasValidTarget(fields.Total, isNonNegativeInteger, fields, isNonNegativeInteger, isPercent)
	case OverpowerValue:
		allowed = totalTargetKeys
		valid = hasValidTarget(fields.Total, isOverpower, fields, isOverpower, isOverpowerPercent)
	case OverpowerPercent:
		allowed = keyTotal
		// null は AvgScore と同じ理由で許可する。
		valid = fields.Total.IsPresent() && isAbsentOrValid(fields.Total, isOverpowerPercent)
	default:
		return Params{}, ErrUnknownAchievementType
	}
	if !valid || fields.keys()&^allowed != 0 {
		return Params{}, ErrInvalidParams
	}
	return Params{fields: fields}, nil
}

// RestoreParams は保存済みの達成条件を復元します。
// 検証規則は追加・変更されるため、過去の規則で保存した目標も読み出せるよう現行の規則では検証しません。
func RestoreParams(fields ParamsFields) Params {
	return Params{fields: fields}
}

// RestoreUnrecognizedParams は現行の項目では表せない保存値を復元します。
// 1件の想定外の値で目標一覧全体を失敗させず、保存値のまま返すためだけに使います。
func RestoreUnrecognizedParams(source string) Params {
	return Params{unrecognized: source}
}

// Fields は達成条件の項目を返します。
func (p Params) Fields() ParamsFields {
	return p.fields
}

// Unrecognized は現行の項目では表せない保存値と、該当するかどうかを返します。
func (p Params) Unrecognized() (string, bool) {
	return p.unrecognized, p.unrecognized != ""
}

type paramKeys uint8

const (
	keyScore paramKeys = 1 << iota
	keyRating
	keyLamp
	keyCount
	keyTotal
	keyRemaining
	keyPercent

	countTargetKeys = keyCount | keyRemaining | keyPercent
	totalTargetKeys = keyTotal | keyRemaining | keyPercent
)

// keys は指定された項目の集合を返します。nullの指定も含みます。
func (f ParamsFields) keys() paramKeys {
	var keys paramKeys
	for _, item := range []struct {
		key     paramKeys
		present bool
	}{
		{keyScore, f.Score.IsPresent()},
		{keyRating, f.Rating.IsPresent()},
		{keyLamp, f.Lamp.IsPresent()},
		{keyCount, f.Count.IsPresent()},
		{keyTotal, f.Total.IsPresent()},
		{keyRemaining, f.Remaining.IsPresent()},
		{keyPercent, f.Percent.IsPresent()},
	} {
		if item.present {
			keys |= item.key
		}
	}
	return keys
}

// hasValidCountTarget は件数系の目標値（件数・残数・割合）を検証します。
func hasValidCountTarget(fields ParamsFields) bool {
	return hasValidTarget(fields.Count, isPositive, fields, isNonNegativeInteger, isPercent)
}

// hasValidTarget は絶対値・残数・割合が高々1つだけ指定され、それぞれ範囲内であるかを検証します。
// null は未指定として数えます。
func hasValidTarget[T any](absolute Field[T], isAbsolute func(T) bool, fields ParamsFields, isRemaining, isPercent func(float64) bool) bool {
	_, hasAbsolute := absolute.Get()
	_, hasRemaining := fields.Remaining.Get()
	_, hasPercent := fields.Percent.Get()
	if hasAbsolute && hasRemaining || hasAbsolute && hasPercent || hasRemaining && hasPercent {
		return false
	}
	return isAbsentOrValid(absolute, isAbsolute) &&
		isAbsentOrValid(fields.Remaining, isRemaining) &&
		isAbsentOrValid(fields.Percent, isPercent)
}

func hasValid[T any](field Field[T], isValid func(T) bool) bool {
	value, ok := field.Get()
	return ok && isValid(value)
}

func isAbsentOrValid[T any](field Field[T], isValid func(T) bool) bool {
	value, ok := field.Get()
	return !ok || isValid(value)
}

func isKeyOf(items map[string]string) func(string) bool {
	return func(value string) bool {
		_, ok := items[value]
		return ok
	}
}

func isScore(value int) bool {
	return value >= 0 && value <= constants.TheoreticalScore
}

func isRating(value float64) bool {
	return value >= minRating && vo.IsScale(value, ratingDecimalScale)
}

func isPositive(value int) bool {
	return value >= 1
}

func isNonNegativeInteger(value float64) bool {
	return value >= 0 && value == math.Trunc(value)
}

func isPercent(value float64) bool {
	return value >= 0 && value <= maxPercent
}

func isOverpower(value float64) bool {
	return value >= 0 && vo.IsScale(value, overpowerDecimalScale)
}

func isOverpowerPercent(value float64) bool {
	return isPercent(value) && vo.IsScale(value, overpowerDecimalScale)
}
