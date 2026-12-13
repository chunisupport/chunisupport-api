package chunirecimport

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClientFetch_プレイ済み記録を変換し日時不明の1970年を保持する(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		assert.Equal(t, "jp2", request.URL.Query().Get("region"))
		assert.Equal(t, "operator-token", request.URL.Query().Get("token"))
		switch request.URL.Path {
		case "/2.0/music/showall.json":
			assert.False(t, request.URL.Query().Has("user_name"))
			writeJSON(t, response, []map[string]any{{
				"meta": map[string]any{"id": "song-standard", "title": "標準曲"},
				"data": map[string]any{"MAS": map[string]any{"maxcombo": 1234}},
			}})
		case "/2.0/records/showall.json":
			assert.Equal(t, "chunirec-user", request.URL.Query().Get("user_name"))
			writeJSON(t, response, map[string]any{"records": []map[string]any{
				{"id": "song-standard", "diff": "MAS", "title": "標準曲", "score": 1009000, "is_clear": true, "is_fullcombo": true, "is_alljustice": false, "is_fullchain": true, "is_played": true, "updated_at": "1970-01-01T09:00:00+0900"},
				{"id": "unplayed", "diff": "MAS", "title": "未プレイ", "is_played": false, "updated_at": "2026-12-01T00:00:00+0900"},
			}})
		case "/2.0/records/worldsend.json":
			assert.Equal(t, "chunirec-user", request.URL.Query().Get("user_name"))
			writeJSON(t, response, map[string]any{"records": []map[string]any{
				{"id": "song-we", "diff": "WE", "title": "Random【分A】", "score": 1005000, "is_clear": true, "is_played": true, "updated_at": "2026-12-01T12:34:56+0900"},
			}})
		default:
			http.NotFound(response, request)
		}
	}))
	defer server.Close()

	client := newClientWithBaseURL(server.Client(), server.URL+"/2.0", "operator-token")
	records, err := client.Fetch(context.Background(), "chunirec-user")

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

func TestClientFetch_運営者トークン未設定ならAPIを呼ばず利用不可エラー(t *testing.T) {
	t.Parallel()

	called := false
	client := newClientWithBaseURL(&http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		called = true
		return nil, errors.New("unexpected request")
	})}, "http://example.test", "")

	records, err := client.Fetch(context.Background(), "chunirec-user")

	assert.Nil(t, records)
	assert.ErrorIs(t, err, entity.ErrChunirecDateUnavailable)
	assert.False(t, called)
}

func TestClientFetch_楽曲は全ユーザーで共有し記録はユーザーごとに一定時間再利用する(t *testing.T) {
	t.Parallel()

	server, calls := newRecordingServer(t)
	defer server.Close()
	now := time.Date(2026, time.December, 14, 12, 0, 0, 0, time.UTC)
	client := newClientWithBaseURL(server.Client(), server.URL+"/2.0", "operator-token")
	client.now = func() time.Time { return now }

	_, err := client.Fetch(context.Background(), "user-a")
	require.NoError(t, err)
	_, err = client.Fetch(context.Background(), "user-a")
	require.NoError(t, err)
	assert.Equal(t, map[string]int{"/2.0/music/showall.json": 1, "/2.0/records/showall.json": 1, "/2.0/records/worldsend.json": 1}, calls.snapshot())

	_, err = client.Fetch(context.Background(), "user-b")
	require.NoError(t, err)
	assert.Equal(t, map[string]int{"/2.0/music/showall.json": 1, "/2.0/records/showall.json": 2, "/2.0/records/worldsend.json": 2}, calls.snapshot())

	now = now.Add(info.ChunirecDateRecordsCacheTTL)
	_, err = client.Fetch(context.Background(), "user-a")
	require.NoError(t, err)
	assert.Equal(t, map[string]int{"/2.0/music/showall.json": 1, "/2.0/records/showall.json": 3, "/2.0/records/worldsend.json": 3}, calls.snapshot())
}

func TestClientFetch_応答ステータスを利用者向けのエラーに変換する(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		failedPath string
		status     int
		wantErr    error
	}{
		{name: "記録の403は非公開ユーザー", failedPath: "/2.0/records/showall.json", status: http.StatusForbidden, wantErr: entity.ErrChunirecDateUserProtected},
		{name: "記録の404はユーザー不在", failedPath: "/2.0/records/showall.json", status: http.StatusNotFound, wantErr: entity.ErrChunirecDateUserNotFound},
		{name: "WORLD'S ENDの403も非公開ユーザー", failedPath: "/2.0/records/worldsend.json", status: http.StatusForbidden, wantErr: entity.ErrChunirecDateUserProtected},
		{name: "楽曲の403は運営者トークンの問題なので取得失敗", failedPath: "/2.0/music/showall.json", status: http.StatusForbidden, wantErr: entity.ErrChunirecDateSource},
		{name: "記録の503は取得失敗", failedPath: "/2.0/records/showall.json", status: http.StatusServiceUnavailable, wantErr: entity.ErrChunirecDateSource},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
				if request.URL.Path == tt.failedPath {
					response.WriteHeader(tt.status)
					return
				}
				writeEmptyResponse(t, response, request)
			}))
			defer server.Close()
			client := newClientWithBaseURL(server.Client(), server.URL+"/2.0", "operator-token")

			_, err := client.Fetch(context.Background(), "chunirec-user")

			assert.ErrorIs(t, err, tt.wantErr)
			if !errors.Is(tt.wantErr, entity.ErrChunirecDateSource) {
				assert.NotErrorIs(t, err, entity.ErrChunirecDateSource)
			}
		})
	}
}

func TestClientFetch_429の後はリセット時刻までAPIを呼ばない(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.December, 14, 12, 0, 0, 0, time.UTC)
	reset := now.Add(7 * time.Minute)
	var limited atomic.Bool
	limited.Store(true)
	server, calls := newRecordingServerWith(t, func(response http.ResponseWriter, _ *http.Request) bool {
		if !limited.Load() {
			return false
		}
		response.Header().Set("X-Rate-Limit-Reset", strconv.FormatInt(reset.Unix(), 10))
		response.WriteHeader(http.StatusTooManyRequests)
		return true
	})
	defer server.Close()
	client := newClientWithBaseURL(server.Client(), server.URL+"/2.0", "operator-token")
	client.now = func() time.Time { return now }

	_, err := client.Fetch(context.Background(), "user-a")

	var rateLimit *entity.ChunirecDateRateLimitError
	require.ErrorAs(t, err, &rateLimit)
	assert.True(t, rateLimit.RetryAt.Equal(reset))
	assert.Equal(t, 1, calls.total())

	limited.Store(false)
	_, err = client.Fetch(context.Background(), "user-b")
	require.ErrorAs(t, err, &rateLimit)
	assert.True(t, rateLimit.RetryAt.Equal(reset))
	assert.Equal(t, 1, calls.total())

	now = reset
	_, err = client.Fetch(context.Background(), "user-b")
	require.NoError(t, err)
	assert.Equal(t, 4, calls.total())
}

func TestClientFetch_429のリセット時刻を集計期間の範囲に収める(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.December, 14, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		reset   string
		wantGap time.Duration
	}{
		{name: "リセット時刻がなければ集計期間だけ止める", reset: "", wantGap: info.ChunirecAPIRateLimitWindow},
		{name: "過去のリセット時刻でも1秒は止める", reset: strconv.FormatInt(now.Add(-time.Minute).Unix(), 10), wantGap: time.Second},
		{name: "遠い未来のリセット時刻は集計期間で打ち切る", reset: strconv.FormatInt(now.Add(24*time.Hour).Unix(), 10), wantGap: info.ChunirecAPIRateLimitWindow},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, _ := newRecordingServerWith(t, func(response http.ResponseWriter, _ *http.Request) bool {
				if tt.reset != "" {
					response.Header().Set("X-Rate-Limit-Reset", tt.reset)
				}
				response.WriteHeader(http.StatusTooManyRequests)
				return true
			})
			defer server.Close()
			client := newClientWithBaseURL(server.Client(), server.URL+"/2.0", "operator-token")
			client.now = func() time.Time { return now }

			_, err := client.Fetch(context.Background(), "chunirec-user")

			var rateLimit *entity.ChunirecDateRateLimitError
			require.ErrorAs(t, err, &rateLimit)
			assert.True(t, rateLimit.RetryAt.Equal(now.Add(tt.wantGap)))
		})
	}
}

func TestClientFetch_トークンをエラーへ含めない(t *testing.T) {
	t.Parallel()

	client := newClientWithBaseURL(&http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		return nil, errors.New("upstream unavailable")
	})}, "http://example.test", "super-secret-token")

	_, err := client.Fetch(context.Background(), "chunirec-user")

	require.Error(t, err)
	assert.ErrorIs(t, err, entity.ErrChunirecDateSource)
	assert.NotContains(t, err.Error(), "super-secret-token")
}

func TestClientFetch_キャンセル時にトークンを漏らさずコンテキストエラーを返す(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client := newClientWithBaseURL(http.DefaultClient, "http://example.test", "super-secret-token")

	_, err := client.Fetch(ctx, "chunirec-user")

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
	})}, "http://example.test", "super-secret-token")

	var output any
	err := client.getJSON(ctx, "records/showall.json", nil, &output)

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

type callCounter struct {
	mu    sync.Mutex
	paths map[string]int
}

func (c *callCounter) add(path string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.paths[path]++
}

func (c *callCounter) snapshot() map[string]int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return maps.Clone(c.paths)
}

func (c *callCounter) total() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	total := 0
	for _, count := range c.paths {
		total += count
	}
	return total
}

func newRecordingServer(t *testing.T) (*httptest.Server, *callCounter) {
	return newRecordingServerWith(t, func(http.ResponseWriter, *http.Request) bool { return false })
}

// newRecordingServerWith は呼び出しを数え、intercept が true を返さなければ空の正常応答を返す。
func newRecordingServerWith(t *testing.T, intercept func(http.ResponseWriter, *http.Request) bool) (*httptest.Server, *callCounter) {
	t.Helper()
	calls := &callCounter{paths: make(map[string]int)}
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		calls.add(request.URL.Path)
		if intercept(response, request) {
			return
		}
		writeEmptyResponse(t, response, request)
	}))
	return server, calls
}

func writeEmptyResponse(t *testing.T, response http.ResponseWriter, request *http.Request) {
	t.Helper()
	if request.URL.Path == "/2.0/music/showall.json" {
		writeJSON(t, response, []map[string]any{})
		return
	}
	writeJSON(t, response, map[string]any{"records": []map[string]any{}})
}

func writeJSON(t *testing.T, response http.ResponseWriter, value any) {
	t.Helper()
	response.Header().Set("Content-Type", "application/json")
	require.NoError(t, json.NewEncoder(response).Encode(value))
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}
