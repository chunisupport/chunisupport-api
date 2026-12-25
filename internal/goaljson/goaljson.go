// Package goaljson は目標の達成条件と絞り込み条件を、JSON表現とドメインの型の間で変換します。
// APIとDBは同じJSON形式を使うため、DTO境界と永続化モデルの両方から利用します。
package goaljson

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/chunisupport/chunisupport-api/internal/domain/vo/goalcondition"
)

var errUnsupportedValue = errors.New("unsupported goal json value")

// DecodeParams はJSONオブジェクトを達成条件の項目へ変換します。
// 未知のキーと型の異なる値はエラーにします。成果種別ごとの検証は goalcondition.NewParams が行います。
func DecodeParams(object map[string]any) (goalcondition.ParamsFields, error) {
	var fields goalcondition.ParamsFields
	for key, value := range object {
		var err error
		switch key {
		case "score":
			fields.Score, err = decodeField(value, toInt)
		case "rating":
			fields.Rating, err = decodeField(value, to[float64])
		case "lamp":
			fields.Lamp, err = decodeField(value, to[string])
		case "count":
			fields.Count, err = decodeField(value, toInt)
		case "total":
			fields.Total, err = decodeField(value, to[float64])
		case "remaining":
			fields.Remaining, err = decodeField(value, to[float64])
		case "percent":
			fields.Percent, err = decodeField(value, to[float64])
		default:
			err = errUnsupportedValue
		}
		if err != nil {
			return goalcondition.ParamsFields{}, fmt.Errorf("achievement_params.%s: %w", key, err)
		}
	}
	return fields, nil
}

// DecodeAttributes はJSONオブジェクトを絞り込み条件の項目へ変換します。
// 未知のキーと型の異なる値はエラーにします。範囲とマスタの検証は goalcondition.NewAttributes が行います。
func DecodeAttributes(object map[string]any) (goalcondition.AttributesFields, error) {
	var fields goalcondition.AttributesFields
	for key, value := range object {
		var err error
		switch key {
		case "diff":
			fields.DifficultyIDs, err = decodeSelection(value, toInt)
		case "genre":
			fields.GenreIDs, err = decodeSelection(value, toInt)
		case "ver":
			fields.VersionIDs, err = decodeSelection(value, toInt)
		case "name_folder":
			fields.NameFolderCodes, err = decodeSelection(value, to[string])
		case "const":
			fields.Const, err = decodeConstRange(value)
		case "const_filter_mode":
			fields.ConstFilterMode, err = decodeField(value, to[string])
		case "chart_target":
			fields.ChartTarget, err = decodeField(value, to[string])
		default:
			err = errUnsupportedValue
		}
		if err != nil {
			return goalcondition.AttributesFields{}, fmt.Errorf("attributes.%s: %w", key, err)
		}
	}
	return fields, nil
}

// EncodeParams は達成条件をJSONへ変換します。
func EncodeParams(params goalcondition.Params) (json.RawMessage, error) {
	if source, ok := params.Unrecognized(); ok {
		return json.RawMessage(source), nil
	}
	fields := params.Fields()
	object := make(map[string]any)
	putField(object, "score", fields.Score)
	putField(object, "rating", fields.Rating)
	putField(object, "lamp", fields.Lamp)
	putField(object, "count", fields.Count)
	putField(object, "total", fields.Total)
	putField(object, "remaining", fields.Remaining)
	putField(object, "percent", fields.Percent)
	return json.Marshal(object)
}

// EncodeAttributes は絞り込み条件をJSONへ変換します。
func EncodeAttributes(attributes goalcondition.Attributes) (json.RawMessage, error) {
	if source, ok := attributes.Unrecognized(); ok {
		return json.RawMessage(source), nil
	}
	fields := attributes.Fields()
	object := make(map[string]any)
	putSelection(object, "diff", fields.DifficultyIDs)
	putSelection(object, "genre", fields.GenreIDs)
	putSelection(object, "ver", fields.VersionIDs)
	putSelection(object, "name_folder", fields.NameFolderCodes)
	if constRange, ok := fields.Const.Get(); ok {
		constObject := make(map[string]any)
		putField(constObject, "min", constRange.Min)
		putField(constObject, "max", constRange.Max)
		object["const"] = constObject
	}
	putField(object, "const_filter_mode", fields.ConstFilterMode)
	putField(object, "chart_target", fields.ChartTarget)
	return json.Marshal(object)
}

// RestoreParams は保存済みJSONから達成条件を復元します。
func RestoreParams(raw []byte) (goalcondition.Params, error) {
	return restore(raw, DecodeParams, goalcondition.RestoreParams, goalcondition.RestoreUnrecognizedParams, EncodeParams)
}

// RestoreAttributes は保存済みJSONから絞り込み条件を復元します。
func RestoreAttributes(raw []byte) (goalcondition.Attributes, error) {
	return restore(raw, DecodeAttributes, goalcondition.RestoreAttributes, goalcondition.RestoreUnrecognizedAttributes, EncodeAttributes)
}

// restore は保存済みJSONを型へ変換します。
// 型を経由してもAPIが返す内容を変えないため、書き戻した結果が保存値と一致しない場合は
// 現行の項目では表せない値として、保存値のまま保持します。
func restore[F, V any](
	raw []byte,
	decode func(map[string]any) (F, error),
	restoreFields func(F) V,
	restoreUnrecognized func(string) V,
	encode func(V) (json.RawMessage, error),
) (V, error) {
	var zero V
	var source any
	if err := json.Unmarshal(raw, &source); err != nil {
		return zero, err
	}
	// MySQLはJSON列のキー順と空白を独自に整えるため、比較前に同じ形へ揃える。
	canonical, err := json.Marshal(source)
	if err != nil {
		return zero, err
	}
	if object, ok := source.(map[string]any); ok {
		if fields, err := decode(object); err == nil {
			restored := restoreFields(fields)
			encoded, err := encode(restored)
			if err != nil {
				return zero, err
			}
			if string(encoded) == string(canonical) {
				return restored, nil
			}
		}
	}
	return restoreUnrecognized(string(canonical)), nil
}

func putField[T any](object map[string]any, key string, field goalcondition.Field[T]) {
	if !field.IsPresent() {
		return
	}
	object[key] = nil
	if value, ok := field.Get(); ok {
		object[key] = value
	}
}

func putSelection[T comparable](object map[string]any, key string, selection goalcondition.Selection[T]) {
	if !selection.IsPresent() {
		return
	}
	values := selection.Values()
	if selection.IsList() {
		object[key] = values
		return
	}
	object[key] = values[0]
}

func decodeField[T any](value any, convert func(any) (T, error)) (goalcondition.Field[T], error) {
	if value == nil {
		return goalcondition.Null[T](), nil
	}
	converted, err := convert(value)
	if err != nil {
		return goalcondition.Field[T]{}, err
	}
	return goalcondition.Value(converted), nil
}

func decodeSelection[T comparable](value any, convert func(any) (T, error)) (goalcondition.Selection[T], error) {
	items, ok := value.([]any)
	if !ok {
		converted, err := convert(value)
		if err != nil {
			return goalcondition.Selection[T]{}, err
		}
		return goalcondition.Single(converted), nil
	}
	values := make([]T, len(items))
	for i, item := range items {
		converted, err := convert(item)
		if err != nil {
			return goalcondition.Selection[T]{}, err
		}
		values[i] = converted
	}
	return goalcondition.List(values), nil
}

// decodeConstRange は譜面定数の範囲を変換します。
// APIは const 自体の null、キーの大文字小文字の違い、未知のキーを従来から許容しているため、
// 構造体へのデコードで同じ入力を受け付けます。
func decodeConstRange(value any) (goalcondition.Field[goalcondition.ConstRange], error) {
	var zero goalcondition.Field[goalcondition.ConstRange]
	encoded, err := json.Marshal(value)
	if err != nil {
		return zero, err
	}
	var decoded struct {
		Min *float64 `json:"min"`
		Max *float64 `json:"max"`
	}
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		return zero, err
	}
	var constRange goalcondition.ConstRange
	if decoded.Min != nil {
		constRange.Min = goalcondition.Value(*decoded.Min)
	}
	if decoded.Max != nil {
		constRange.Max = goalcondition.Value(*decoded.Max)
	}
	return goalcondition.Value(constRange), nil
}

func to[T any](value any) (T, error) {
	converted, ok := value.(T)
	if !ok {
		return converted, errUnsupportedValue
	}
	return converted, nil
}

// toInt はJSONの数値を整数へ変換します。JSONは 1.0 と 1 を区別しないため、小数部が0なら整数として扱います。
func toInt(value any) (int, error) {
	number, err := to[float64](value)
	if err != nil {
		return 0, err
	}
	converted := int(number)
	if float64(converted) != number {
		return 0, errUnsupportedValue
	}
	return converted, nil
}
