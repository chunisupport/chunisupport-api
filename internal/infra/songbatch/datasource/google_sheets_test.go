package datasource

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testGoogleSheetsAPIKey = "secret-api-key"

func TestGoogleSheetsClient_APIキーをヘッダーで送りURLに含めない(t *testing.T) {
	// Given: シート一覧と値の一括取得に応答するサーバー
	var requests []*http.Request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/sheet-id":
			_, _ = w.Write([]byte(`{"sheets":[{"properties":{"title":"Sheet1"}},{"properties":{"title":"Sheet 2"}}]}`))
		case "/sheet-id/values:batchGet":
			_, _ = w.Write([]byte(`{"valueRanges":[{"range":"Sheet1","values":[["曲名","MAS"]]}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	client := googleSheetsClient{httpClient: server.Client(), baseURL: server.URL, sheetID: "sheet-id", apiKey: testGoogleSheetsAPIKey}

	// When
	names, namesErr := client.sheetNames(context.Background())
	values, valuesErr := client.batchGet(context.Background(), names)

	// Then
	require.NoError(t, namesErr)
	require.NoError(t, valuesErr)
	assert.Equal(t, []string{"Sheet1", "Sheet 2"}, names)
	require.Len(t, values.ValueRanges, 1)
	assert.Equal(t, [][]string{{"曲名", "MAS"}}, values.ValueRanges[0].Values)
	require.Len(t, requests, 2)
	assert.Equal(t, url.Values{"ranges": {"Sheet1", "Sheet 2"}}, requests[1].URL.Query())
	for _, req := range requests {
		assert.Equal(t, testGoogleSheetsAPIKey, req.Header.Get(info.GoogleAPIKeyHeader))
		assert.NotContains(t, req.URL.String(), testGoogleSheetsAPIKey)
	}
}

func TestGoogleSheetsClient_失敗時のエラーにAPIキーを含めない(t *testing.T) {
	// Given: エラー文はジョブ履歴と管理画面APIへそのまま残る
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()
	tests := []struct {
		name    string
		baseURL string
	}{
		{name: "ベースURLに改行コードが混ざりURLを解析できない", baseURL: server.URL + "\r"},
		{name: "接続先に到達できない", baseURL: "http://127.0.0.1:0"},
		{name: "API が成功以外のステータスを返す", baseURL: server.URL},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := googleSheetsClient{httpClient: server.Client(), baseURL: tt.baseURL, sheetID: "sheet-id", apiKey: testGoogleSheetsAPIKey}

			// When
			_, err := client.sheetNames(context.Background())

			// Then
			require.Error(t, err)
			assert.NotContains(t, err.Error(), testGoogleSheetsAPIKey)
		})
	}
}

func TestGoogleSheetsClient_別オリジンへのリダイレクトでAPIキーを送らない(t *testing.T) {
	tests := []struct {
		name string
		// Given: 最初のサーバーがリダイレクトする先
		redirectToOther bool
		// Then: 期待する結果
		wantErr        bool
		wantOtherCalls int
	}{
		{
			name:            "別オリジンへのリダイレクトは追わずエラーにする",
			redirectToOther: true,
			wantErr:         true,
			wantOtherCalls:  0,
		},
		{
			name:            "同じオリジン内のリダイレクトは追う",
			redirectToOther: false,
			wantErr:         false,
			wantOtherCalls:  0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			otherCalls := 0
			other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				otherCalls++
				_, _ = w.Write([]byte(`{"sheets":[]}`))
			}))
			defer other.Close()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.URL.Path == "/moved":
					_, _ = w.Write([]byte(`{"sheets":[{"properties":{"title":"Sheet1"}}]}`))
				case tt.redirectToOther:
					http.Redirect(w, r, other.URL+"/moved", http.StatusFound)
				default:
					http.Redirect(w, r, "/moved", http.StatusFound)
				}
			}))
			defer server.Close()
			client := googleSheetsClient{httpClient: newSheetsHTTPClient(), baseURL: server.URL, sheetID: "sheet-id", apiKey: testGoogleSheetsAPIKey}

			// When
			_, err := client.sheetNames(context.Background())

			// Then
			if tt.wantErr {
				require.Error(t, err)
				assert.NotContains(t, err.Error(), testGoogleSheetsAPIKey)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tt.wantOtherCalls, otherCalls)
		})
	}
}

func TestGoogleSheetsClient_エラー本文の読み捨てを制限する(t *testing.T) {
	body := &googleSheetsCountingBody{reader: strings.NewReader(strings.Repeat("x", info.SongBatchDatasourceResponseMaxBytes*2))}
	client := googleSheetsClient{
		httpClient: &http.Client{Transport: googleSheetsRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusInternalServerError,
				Status:     "500 Internal Server Error",
				Header:     make(http.Header),
				Body:       body,
				Request:    r,
			}, nil
		})},
		baseURL: "https://sheets.googleapis.com",
		sheetID: "sheet-id",
		apiKey:  testGoogleSheetsAPIKey,
	}

	_, err := client.sheetNames(context.Background())

	require.Error(t, err)
	assert.LessOrEqual(t, body.read, int64(info.SongBatchDatasourceResponseMaxBytes))
}

type googleSheetsRoundTripFunc func(*http.Request) (*http.Response, error)

func (f googleSheetsRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type googleSheetsCountingBody struct {
	reader *strings.Reader
	read   int64
}

func (b *googleSheetsCountingBody) Read(p []byte) (int, error) {
	n, err := b.reader.Read(p)
	b.read += int64(n)
	return n, err
}

func (b *googleSheetsCountingBody) Close() error { return nil }
