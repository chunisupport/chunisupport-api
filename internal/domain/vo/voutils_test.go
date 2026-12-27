package vo

import (
	"fmt"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestToString(t *testing.T) {
	type args struct {
		v any
	}
	tests := []struct {
		name    string
		args    args
		want    string
		wantErr assert.ErrorAssertionFunc
	}{
		{
			name: "文字列",
			args: args{
				v: "test",
			},
			want:    "test",
			wantErr: assert.NoError,
		},
		{
			name: "[]byte",
			args: args{
				v: []byte("test"),
			},
			want:    "test",
			wantErr: assert.NoError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ToString(tt.args.v)
			if !tt.wantErr(t, err, fmt.Sprintf("ToString(%v)", tt.args.v)) {
				return
			}
			assert.Equalf(t, tt.want, got, "ToString(%v)", tt.args.v)
		})
	}
}

// NaN は TestGoalUsecase_CreateGaugeStartValidation で検証済みのため、範囲チェックで先に弾かれる ±Inf を直接検証します。
func TestIsScale_無限大は桁数を判定できないため拒否する(t *testing.T) {
	tests := []struct {
		name  string
		value float64
	}{
		{name: "正の無限大", value: math.Inf(1)},
		{name: "負の無限大", value: math.Inf(-1)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			got := IsScale(tt.value, 3)

			// Then
			assert.False(t, got)
		})
	}
}
