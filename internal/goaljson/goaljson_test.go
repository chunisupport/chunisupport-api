package goaljson

import (
	"encoding/json"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/vo/goalcondition"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRestoreParams_保存値の表現を変えない は、過去と現行の保存形式をAPIが同じJSONで返せることを検証します。
func TestRestoreParams_保存値の表現を変えない(t *testing.T) {
	tests := []struct {
		name             string
		stored           string
		expected         string
		wantUnrecognized bool
	}{
		{name: "初期形式の件数", stored: `{"score": 1000000, "count": 1}`, expected: `{"count":1,"score":1000000}`},
		{name: "ランプと残数", stored: `{"lamp":"AJ","remaining":0}`, expected: `{"lamp":"AJ","remaining":0}`},
		{name: "単曲レートと割合", stored: `{"rating":17.99,"percent":50.5}`, expected: `{"percent":50.5,"rating":17.99}`},
		{name: "OP値の小数", stored: `{"total":16384.007}`, expected: `{"total":16384.007}`},
		{name: "省略とnullを区別する", stored: `{"score":1000000,"count":null,"percent":50}`, expected: `{"count":null,"percent":50,"score":1000000}`},
		{name: "nullで保存された平均スコア", stored: `{"score":null}`, expected: `{"score":null}`},
		{name: "空オブジェクト", stored: `{}`, expected: `{}`},
		{name: "現行の範囲を満たさない値", stored: `{"total":123.4567}`, expected: `{"total":123.4567}`},
		{name: "未知のキー", stored: `{"totla":100}`, expected: `{"totla":100}`, wantUnrecognized: true},
		{name: "型の異なる値", stored: `{"score":"1000000"}`, expected: `{"score":"1000000"}`, wantUnrecognized: true},
		{name: "JSONのnull", stored: `null`, expected: `null`, wantUnrecognized: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			params, err := RestoreParams([]byte(tt.stored))
			require.NoError(t, err)
			encoded, err := EncodeParams(params)

			// Then
			require.NoError(t, err)
			assert.Equal(t, tt.expected, string(encoded))
			_, unrecognized := params.Unrecognized()
			assert.Equal(t, tt.wantUnrecognized, unrecognized)
		})
	}
}

func TestRestoreAttributes_保存値の表現を変えない(t *testing.T) {
	tests := []struct {
		name             string
		stored           string
		expected         string
		wantUnrecognized bool
	}{
		{name: "配列対応前のスカラー", stored: `{"diff":4,"genre":1,"ver":20}`, expected: `{"diff":4,"genre":1,"ver":20}`},
		{name: "複数選択", stored: `{"diff":[3,4],"name_folder":["ABCD","A"]}`, expected: `{"diff":[3,4],"name_folder":["ABCD","A"]}`},
		{name: "正規化前の配列を並べ替えない", stored: `{"diff":[4],"genre":[2,1]}`, expected: `{"diff":[4],"genre":[2,1]}`},
		{name: "入力モード追加前の定数範囲", stored: `{"const":{"min":13.7,"max":14.2}}`, expected: `{"const":{"max":14.2,"min":13.7}}`},
		{name: "補完前の定数範囲", stored: `{"const":{"max":14.2}}`, expected: `{"const":{"max":14.2}}`},
		{name: "全項目", stored: `{"const":{"min":14,"max":14.9},"const_filter_mode":"level","chart_target":"OP_TARGET"}`, expected: `{"chart_target":"OP_TARGET","const":{"max":14.9,"min":14},"const_filter_mode":"level"}`},
		{name: "空オブジェクト", stored: `{}`, expected: `{}`},
		{name: "マスタ名で保存された難易度", stored: `{"diff":"MASTER"}`, expected: `{"diff":"MASTER"}`, wantUnrecognized: true},
		{name: "定数範囲内の未知のキー", stored: `{"const":{"min":14,"max":15,"x":1}}`, expected: `{"const":{"max":15,"min":14,"x":1}}`, wantUnrecognized: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			attributes, err := RestoreAttributes([]byte(tt.stored))
			require.NoError(t, err)
			encoded, err := EncodeAttributes(attributes)

			// Then
			require.NoError(t, err)
			assert.Equal(t, tt.expected, string(encoded))
			_, unrecognized := attributes.Unrecognized()
			assert.Equal(t, tt.wantUnrecognized, unrecognized)
		})
	}
}

func TestRestoreParams_JSONとして壊れた値はエラーにする(t *testing.T) {
	_, err := RestoreParams([]byte(`{`))

	assert.Error(t, err)
}

func TestDecodeParams(t *testing.T) {
	tests := []struct {
		name     string
		raw      string
		expected goalcondition.ParamsFields
		wantErr  bool
	}{
		{
			name:     "小数表記の整数を整数として受理する",
			raw:      `{"score":1000000.0,"count":1e1}`,
			expected: goalcondition.ParamsFields{Score: goalcondition.Value(1000000), Count: goalcondition.Value(10)},
		},
		{name: "整数項目の小数を拒否する", raw: `{"count":1.5}`, wantErr: true},
		{name: "文字列の数値を拒否する", raw: `{"count":"1"}`, wantErr: true},
		{name: "大文字小文字の異なるキーを拒否する", raw: `{"Score":1}`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			var object map[string]any
			require.NoError(t, json.Unmarshal([]byte(tt.raw), &object))

			// When
			fields, err := DecodeParams(object)

			// Then
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expected, fields)
		})
	}
}

func TestDecodeAttributes_定数範囲は従来の入力を受理する(t *testing.T) {
	tests := []struct {
		name     string
		raw      string
		expected goalcondition.ConstRange
	}{
		{name: "null", raw: `{"const":null}`},
		{name: "上下限のnull", raw: `{"const":{"min":null,"max":15}}`, expected: goalcondition.ConstRange{Max: goalcondition.Value(15.0)}},
		{name: "大文字小文字の違いと未知のキー", raw: `{"const":{"Min":14,"x":1}}`, expected: goalcondition.ConstRange{Min: goalcondition.Value(14.0)}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			var object map[string]any
			require.NoError(t, json.Unmarshal([]byte(tt.raw), &object))

			// When
			fields, err := DecodeAttributes(object)

			// Then
			require.NoError(t, err)
			assert.Equal(t, goalcondition.Value(tt.expected), fields.Const)
		})
	}
}
