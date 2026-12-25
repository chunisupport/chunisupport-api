package usecase

import (
	"encoding/json"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/vo/goalcondition"
	"github.com/chunisupport/chunisupport-api/internal/goaljson"
	"github.com/stretchr/testify/require"
)

// goalParamsInput はリクエストの achievement_params を、ハンドラと同じ規則でユースケースの入力へ変換します。
func goalParamsInput(t *testing.T, raw []byte) *goalcondition.ParamsFields {
	t.Helper()
	var object map[string]any
	require.NoError(t, json.Unmarshal(raw, &object))
	fields, err := goaljson.DecodeParams(object)
	if err != nil {
		return nil
	}
	return &fields
}

// goalAttributesInput はリクエストの attributes を、ハンドラと同じ規則でユースケースの入力へ変換します。
func goalAttributesInput(t *testing.T, raw []byte) *goalcondition.AttributesFields {
	t.Helper()
	var object map[string]any
	require.NoError(t, json.Unmarshal(raw, &object))
	fields, err := goaljson.DecodeAttributes(object)
	if err != nil {
		return nil
	}
	return &fields
}

func storedGoalParams(t *testing.T, raw []byte) goalcondition.Params {
	t.Helper()
	params, err := goaljson.RestoreParams(raw)
	require.NoError(t, err)
	return params
}

func storedGoalAttributes(t *testing.T, raw []byte) goalcondition.Attributes {
	t.Helper()
	attributes, err := goaljson.RestoreAttributes(raw)
	require.NoError(t, err)
	return attributes
}

func goalParamsJSON(t *testing.T, params goalcondition.Params) string {
	t.Helper()
	encoded, err := goaljson.EncodeParams(params)
	require.NoError(t, err)
	return string(encoded)
}

func goalAttributesJSON(t *testing.T, attributes goalcondition.Attributes) string {
	t.Helper()
	encoded, err := goaljson.EncodeAttributes(attributes)
	require.NoError(t, err)
	return string(encoded)
}

// goalParamsObject はAPIが返すJSONをデコードした値を返します。
func goalParamsObject(t *testing.T, params goalcondition.Params) map[string]any {
	t.Helper()
	var object map[string]any
	require.NoError(t, json.Unmarshal([]byte(goalParamsJSON(t, params)), &object))
	return object
}

// goalAttributesObject はAPIが返すJSONをデコードした値を返します。
func goalAttributesObject(t *testing.T, attributes goalcondition.Attributes) map[string]any {
	t.Helper()
	var object map[string]any
	require.NoError(t, json.Unmarshal([]byte(goalAttributesJSON(t, attributes)), &object))
	return object
}
