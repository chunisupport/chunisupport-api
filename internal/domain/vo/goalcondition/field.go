// Package goalcondition は目標の達成条件と対象譜面の絞り込み条件を表す値オブジェクトを提供します。
package goalcondition

import "slices"

// Field は「未指定」「null」「値あり」を区別する任意項目です。
// APIは省略とnullを区別したまま保存・返却するため、値の有無だけでは元の表現を復元できません。
// ゼロ値は未指定です。
type Field[T any] struct {
	value    T
	present  bool
	hasValue bool
}

// Value は値を持つ項目を生成します。
func Value[T any](value T) Field[T] {
	return Field[T]{value: value, present: true, hasValue: true}
}

// Null は明示的にnullが指定された項目を生成します。
func Null[T any]() Field[T] {
	return Field[T]{present: true}
}

// IsPresent は項目が指定されているかを返します。nullの指定も含みます。
func (f Field[T]) IsPresent() bool {
	return f.present
}

// Get は値と、値を持つかどうかを返します。
func (f Field[T]) Get() (T, bool) {
	return f.value, f.hasValue
}

// Selection は単一値または配列で指定できる選択項目です。
// 過去の保存値を同じ形で返せるよう、どちらの形で指定されたかを保持します。ゼロ値は未指定です。
type Selection[T comparable] struct {
	values  []T
	present bool
	isList  bool
}

// Single は単一値の選択を生成します。
func Single[T comparable](value T) Selection[T] {
	return Selection[T]{values: []T{value}, present: true}
}

// List は配列の選択を生成します。
func List[T comparable](values []T) Selection[T] {
	return Selection[T]{values: slices.Clone(values), present: true, isList: true}
}

// IsPresent は選択が指定されているかを返します。
func (s Selection[T]) IsPresent() bool {
	return s.present
}

// IsList は配列で指定されているかを返します。
func (s Selection[T]) IsList() bool {
	return s.isList
}

// Values は選択値の複製を返します。
func (s Selection[T]) Values() []T {
	return slices.Clone(s.values)
}

// normalize は値を並べ替えて重複を除き、1件だけなら単一値に揃えます。
func (s Selection[T]) normalize(compare func(a, b T) int) Selection[T] {
	values := slices.Clone(s.values)
	slices.SortFunc(values, compare)
	values = slices.Compact(values)
	return Selection[T]{values: values, present: true, isList: len(values) != 1}
}
