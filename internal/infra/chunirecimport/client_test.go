package chunirecimport

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClientFetch_プレイ済み記録を変換し日時不明の1970年を保持する(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		assert.Equal(t, "jp2", request.URL.Query().Get("region"))
		assert.Equal(t, "secret", request.URL.Query().Get("token"))
		switch request.URL.Path {
		case "/2.0/music/showall.json":
			writeJSON(t, response, []map[string]any{{
				"meta": map[string]any{"id": "song-standard", "title": "標準曲"},
				"data": map[string]any{"MAS": map[string]any{"maxcombo": 1234}},
			}})
		case "/2.0/records/showall.json":
			writeJSON(t, response, map[string]any{"records": []map[string]any{
				{"id": "song-standard", "diff": "MAS", "title": "標準曲", "score": 1009000, "is_clear": true, "is_fullcombo": true, "is_alljustice": false, "is_fullchain": true, "is_played": true, "updated_at": "1970-01-01T09:00:00+0900"},
				{"id": "unplayed", "diff": "MAS", "title": "未プレイ", "is_played": false, "updated_at": "2026-12-01T00:00:00+0900"},
			}})
		case "/2.0/records/worldsend.json":
			writeJSON(t, response, map[string]any{"records": []map[string]any{
				{"id": "song-we", "diff": "WE", "title": "Random【分A】", "score": 1005000, "is_clear": true, "is_played": true, "updated_at": "2026-12-01T12:34:56+0900"},
			}})
		default:
			http.NotFound(response, request)
		}
	}))
	defer server.Close()

	client := newClientWithBaseURL(server.Client(), server.URL+"/2.0")
	records, err := client.Fetch(context.Background(), "secret")

	require.NoError(t, err)
	require.Len(t, records, 2)
	assert.Equal(t, "標準曲", records[0].Title)
	assert.Equal(t, "MASTER", records[0].Difficulty)
	assert.Equal(t, 1234, records[0].Notes)
	assert.Equal(t, 1009000, records[0].Score)
	assert.True(t, records[0].Clear)
	assert.True(t, records[0].FullCombo)
	assert.True(t, records[0].FullChain)
	assert.True(t, records[0].UpdatedAt.Equal(time.Date(1970, time.January, 1, 0, 0, 0, 0, time.UTC)))
	assert.Equal(t, "Random", records[1].Title)
	assert.Equal(t, "分", records[1].Attribute)
	assert.Equal(t, "WORLD'S END", records[1].Difficulty)
	assert.True(t, records[1].UpdatedAt.Equal(time.Date(2026, time.December, 1, 3, 34, 56, 0, time.UTC)))
}

func TestClientFetch_空トークンはAPIを呼ばずトークンエラー(t *testing.T) {
	t.Parallel()

	called := false
	client := newClientWithBaseURL(&http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		called = true
		return nil, errors.New("unexpected request")
	})}, "http://example.test")

	records, err := client.Fetch(context.Background(), " ")

	assert.Nil(t, records)
	assert.ErrorIs(t, err, entity.ErrChunirecDateToken)
	assert.False(t, called)
}

func TestClientFetch_トークンをエラーへ含めない(t *testing.T) {
	t.Parallel()

	client := newClientWithBaseURL(&http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		return nil, errors.New("upstream unavailable")
	})}, "http://example.test")

	_, err := client.Fetch(context.Background(), "super-secret-token")

	require.Error(t, err)
	assert.ErrorIs(t, err, entity.ErrChunirecDateSource)
	assert.NotContains(t, err.Error(), "super-secret-token")
}

func TestClientFetch_キャンセル時にトークンを漏らさずコンテキストエラーを返す(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client := newClientWithBaseURL(http.DefaultClient, "http://example.test")

	_, err := client.Fetch(ctx, "super-secret-token")

	assert.ErrorIs(t, err, context.Canceled)
	assert.NotContains(t, err.Error(), "super-secret-token")
}

func TestClientGetJSON_レスポンス読み込み中のキャンセルを保持する(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	client := newClientWithBaseURL(&http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       cancelingBody{cancel: cancel},
		}, nil
	})}, "http://example.test")

	var output any
	err := client.getJSON(ctx, "super-secret-token", "records/showall.json", &output)

	assert.ErrorIs(t, err, context.Canceled)
	assert.NotContains(t, err.Error(), "super-secret-token")
}

type cancelingBody struct {
	cancel context.CancelFunc
}

func (b cancelingBody) Read([]byte) (int, error) {
	b.cancel()
	return 0, errors.New("body read failed")
}

func (cancelingBody) Close() error { return nil }

func writeJSON(t *testing.T, response http.ResponseWriter, value any) {
	t.Helper()
	response.Header().Set("Content-Type", "application/json")
	require.NoError(t, json.NewEncoder(response).Encode(value))
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}
