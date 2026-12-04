package api_internal

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUnknownPlayerDataFields(t *testing.T) {
	// Given: playerDataRequest の全フィールドを含むJSON
	knownJSON, err := json.Marshal(playerDataRequest{})
	require.NoError(t, err)

	tests := []struct {
		name string
		// Given
		body []byte
		// Then
		expected []string
	}{
		{
			name:     "入力構造体の全フィールドは未知フィールドとして扱わない",
			body:     knownJSON,
			expected: nil,
		},
		{
			name:     "トップレベルの未知フィールドを名前順で返す",
			body:     []byte(`{"name":"テスト","zeta":1,"alpha":true}`),
			expected: []string{"alpha", "zeta"},
		},
		{
			name:     "ネストしたオブジェクト内の未知フィールドは対象外",
			body:     []byte(`{"team":{"name":"チーム","unknown":1}}`),
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			_, result, err := decodePlayerDataRequest(tt.body)

			// Then
			require.NoError(t, err)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestUnknownPlayerDataFields_JSONオブジェクトでなければエラー(t *testing.T) {
	// When
	_, _, err := decodePlayerDataRequest([]byte(`[1,2,3]`))

	// Then
	assert.Error(t, err)
}

func TestPlayerDataRequest_ToUsecase_チーム情報をチームコードとともに渡す(t *testing.T) {
	// Given
	var request playerDataRequest
	require.NoError(t, json.Unmarshal([]byte(`{"team":{"name":"チーム名","color":"green","code":"AB12CD"}}`), &request))

	// When
	payload := request.toUsecase()

	// Then
	assert.Equal(t, "チーム名", payload.Team.Name)
	assert.Equal(t, "green", payload.Team.Color)
	assert.Equal(t, "AB12CD", payload.Team.Code)
}

func TestPlayerDataRequest_ToUsecase_調査用IDを渡す(t *testing.T) {
	// Given
	request, unknown, err := decodePlayerDataRequest([]byte(`{"research_player_id":"abc"}`))
	require.NoError(t, err)

	// When
	payload := request.toUsecase()

	// Then
	assert.Nil(t, unknown)
	assert.Equal(t, "abc", payload.ResearchPlayerID)
}

func TestDecodePlayerDataRequest_重複キーと大文字小文字の互換性を保つ(t *testing.T) {
	request, unknown, err := decodePlayerDataRequest([]byte(`{"team":{"name":"Name"},"TEAM":{"code":"CODE"},"future":1,"future":2}`))
	require.NoError(t, err)
	assert.Equal(t, playerDataTeamRequest{Name: "Name", Code: "CODE"}, request.Team)
	assert.Equal(t, []string{"TEAM", "future"}, unknown)

	_, _, err = decodePlayerDataRequest([]byte(`{} {}`))
	assert.Error(t, err)
}
