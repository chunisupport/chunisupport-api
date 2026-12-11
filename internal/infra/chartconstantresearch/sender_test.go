package chartconstantresearch

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewSender_Timeout(t *testing.T) {
	s, ok := NewSender("https://example.com", "token").(*sender)
	require.True(t, ok)
	assert.Equal(t, 15*time.Second, s.client.Timeout)
}

func TestSender_Send(t *testing.T) {
	submission := usecase.ChartConstantResearchSubmission{
		PlayerID: "id",
		Best: []usecase.ChartConstantResearchChart{
			{Idx: 10, Difficulty: "MASTER", Score: 1000000},
			{Idx: 11, Difficulty: "EXPERT", Score: 1005000},
		},
		New:            []usecase.ChartConstantResearchChart{{Idx: 20, Difficulty: "ADVANCED", Score: 990000}},
		BestCandidates: []usecase.ChartConstantResearchChart{{Idx: 29, Difficulty: "ULTIMA", Score: 1007000}},
		NewCandidates:  []usecase.ChartConstantResearchChart{{Idx: 30, Difficulty: "BASIC", Score: 980000}},
	}
	wantBody := `{
		"playerKey": "id",
		"best": [{"officialIdx":"10","difficulty":"MAS","score":1000000},{"officialIdx":"11","difficulty":"EXP","score":1005000}],
		"new": [{"officialIdx":"20","difficulty":"ADV","score":990000}],
		"bestCandidates": [{"officialIdx":"29","difficulty":"ULT","score":1007000}],
		"newCandidates": [{"officialIdx":"30","difficulty":"BAS","score":980000}]
	}`

	tests := []struct {
		name string
		// Given
		status       int
		responseBody string
		// Then
		wantErr string
	}{
		{name: "計算結果を適用したら成功", status: http.StatusOK, responseBody: `{"updated":3,"status":"applied"}`},
		{name: "旧ソルバーで適用しても成功", status: http.StatusOK, responseBody: `{"updated":0,"status":"fallback"}`},
		{name: "提出済みの内容なら成功", status: http.StatusOK, responseBody: `{"updated":0,"duplicate":true}`},
		{name: "保留で受け付けられたら成功", status: http.StatusOK, responseBody: `{"updated":0,"held":true,"message":"保留"}`},
		{name: "保存されても計算を適用できなければエラー", status: http.StatusOK, responseBody: `{"updated":0,"status":"failed"}`, wantErr: "failed"},
		{name: "応答本文を解釈できなければエラー", status: http.StatusOK, responseBody: `ok`, wantErr: "decode"},
		{name: "受付停止中ならステータスと案内をエラーに含める", status: http.StatusServiceUnavailable, responseBody: `{"paused":true,"message":"受付停止中"}`, wantErr: "status 503: 受付停止中"},
		{name: "トークンが無効ならステータスと案内をエラーに含める", status: http.StatusUnauthorized, responseBody: `{"statusCode":401,"message":"invalid token"}`, wantErr: "status 401: invalid token"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			var gotMethod, gotContentType, gotAuthorization, gotBody string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotMethod = r.Method
				gotContentType = r.Header.Get("Content-Type")
				gotAuthorization = r.Header.Get("Authorization")
				body, _ := io.ReadAll(r.Body)
				gotBody = string(body)
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.responseBody))
			}))
			t.Cleanup(server.Close)
			sender := newSender(server.URL, "secret-token", server.Client())

			// When
			err := sender.Send(context.Background(), submission)

			// Then
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, http.MethodPost, gotMethod)
			assert.Equal(t, "application/json", gotContentType)
			assert.Equal(t, "Bearer secret-token", gotAuthorization)
			assert.JSONEq(t, wantBody, gotBody)
		})
	}
}

func TestSender_Send_送れない難易度ならエラー(t *testing.T) {
	// Given: 送信先が受け付けない難易度を含む提出
	sender := newSender("http://127.0.0.1:0", "secret-token", http.DefaultClient)

	// When
	err := sender.Send(context.Background(), usecase.ChartConstantResearchSubmission{
		PlayerID: "id",
		Best:     []usecase.ChartConstantResearchChart{{Idx: 10, Difficulty: "WORLD'S END", Score: 1000000}},
	})

	// Then
	assert.ErrorContains(t, err, "WORLD'S END")
}
