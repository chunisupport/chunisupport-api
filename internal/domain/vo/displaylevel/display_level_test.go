package displaylevel

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantString string
		wantLower  int
		wantUpper  int
		wantErr    bool
	}{
		{name: "整数レベル", input: "13", wantString: "13", wantLower: 130, wantUpper: 134},
		{name: "プラスレベル", input: "13+", wantString: "13+", wantLower: 135, wantUpper: 139},
		{name: "10未満のプラスレベル", input: "9+", wantString: "9+", wantLower: 95, wantUpper: 95},
		{name: "空文字は無効", input: "", wantErr: true},
		{name: "小数表記は無効", input: "13.5", wantErr: true},
		{name: "先頭ゼロは無効", input: "013", wantErr: true},
		{name: "16プラスは範囲外", input: "16+", wantErr: true},
		{name: "17は範囲外", input: "17", wantErr: true},
		{name: "前後の空白は無効", input: " 14+ ", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.input)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, tt.wantString, got.String())
			assert.Equal(t, tt.wantLower, got.LowerTenths())
			assert.Equal(t, tt.wantUpper, got.UpperTenths())
		})
	}
}

func TestLevelContains(t *testing.T) {
	tests := []struct {
		name  string
		level string
		value float64
		want  bool
	}{
		{name: "整数レベルの下限", level: "15", value: 15.0, want: true},
		{name: "整数レベルの上限", level: "15", value: 15.4, want: true},
		{name: "整数レベルの上限超過", level: "15", value: 15.5, want: false},
		{name: "整数レベルの下限未満", level: "15", value: 14.9, want: false},
		{name: "プラスレベルの下限", level: "14+", value: 14.5, want: true},
		{name: "プラスレベルの上限", level: "14+", value: 14.9, want: true},
		{name: "プラスレベルの下限未満", level: "14+", value: 14.4, want: false},
		{name: "10未満は表示レベルの値だけ", level: "9+", value: 9.5, want: true},
		{name: "10未満で帯の途中は範囲外", level: "9+", value: 9.6, want: false},
		{name: "浮動小数の誤差を丸める", level: "13", value: 13.399999999, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			level, err := Parse(tt.level)
			assert.NoError(t, err)

			// When
			got := level.Contains(tt.value)

			// Then
			assert.Equal(t, tt.want, got)
		})
	}
}
