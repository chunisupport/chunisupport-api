package vo

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

func ToString(v any) (string, error) {
	switch v := v.(type) {
	case string:
		return v, nil
	case []byte:
		return string(v), nil
	default:
		return fmt.Sprintf("%v", v), nil
	}
}

// IsScale は値が小数第scale位までで表せるかを判定します。
// 10^scale 倍した値の誤差で判定すると、16384.007 のように大きな値では
// 浮動小数点の丸め誤差が固定の許容誤差を超えて正しい入力を拒否するため、
// JSON から復元した値の最短表現で小数桁数を数えます。
// NaN や ±Inf は小数点を含まない文字列になり桁数の条件を満たしてしまうため、有限でない値は拒否します。
func IsScale(v float64, scale int) bool {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return false
	}
	s := strconv.FormatFloat(v, 'f', -1, 64)
	dot := strings.IndexByte(s, '.')
	return dot < 0 || len(s)-dot-1 <= scale
}
