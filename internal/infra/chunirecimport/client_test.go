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

func newTestClient(httpClient *http.Client, baseURL string) *Client {
	client := newClientWithBaseURL(httpClient, baseURL)
	client.requestInterval = 0
	return client
}

func TestClientFetch_プレイ済み記録を変換し日時不明の1970年を保持する(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		assert.Equal(t, "jp2", request.URL.Query().Get("region"))
		assert.Equal(t, "user-token", request.URL.Query().Get("token"))
		assert.False(t, request.URL.Query().Has("user_name"))
		assert.Equal(t, info.ChunirecAPIUserAgent, request.Header.Get("User-Agent"))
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

	client := newTestClient(server.Client(), server.URL+"/2.0")
	records, err := client.Fetch(context.Background(), "user-token")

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

func TestClientFetch_空トークンならAPIを呼ばずトークンエラー(t *testing.T) {
	t.Parallel()

	called := false
	client := newTestClient(&http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		called = true
		return nil, errors.New("unexpected request")
	})}, "http://example.test")

	records, err := client.Fetch(context.Background(), "   ")

	assert.Nil(t, records)
	assert.ErrorIs(t, err, entity.ErrChunirecDateToken)
	assert.False(t, called)
}

func TestClientFetch_楽曲は全ユーザーで共有し記録はトークンごとに一定時間再利用する(t *testing.T) {
	t.Parallel()

	server, calls := newRecordingServer(t)
	defer server.Close()
	now := time.Date(2026, time.December, 14, 12, 0, 0, 0, time.UTC)
	client := newTestClient(server.Client(), server.URL+"/2.0")
	client.now = func() time.Time { return now }

	_, err := client.Fetch(context.Background(), "token-a")
	require.NoError(t, err)
	_, err = client.Fetch(context.Background(), "token-a")
	require.NoError(t, err)
	assert.Equal(t, map[string]int{"/2.0/music/showall.json": 1, "/2.0/records/showall.json": 1, "/2.0/records/worldsend.json": 1}, calls.snapshot())

	_, err = client.Fetch(context.Background(), "token-b")
	require.NoError(t, err)
	assert.Equal(t, map[string]int{"/2.0/music/showall.json": 1, "/2.0/records/showall.json": 2, "/2.0/records/worldsend.json": 2}, calls.snapshot())

	now = now.Add(info.ChunirecDateRecordsCacheTTL)
	_, err = client.Fetch(context.Background(), "token-a")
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
		{name: "楽曲の401は無効トークン", failedPath: "/2.0/music/showall.json", status: http.StatusUnauthorized, wantErr: entity.ErrChunirecDateToken},
		{name: "楽曲の403は無効トークン", failedPath: "/2.0/music/showall.json", status: http.StatusForbidden, wantErr: entity.ErrChunirecDateToken},
		{name: "記録の401は無効トークン", failedPath: "/2.0/records/showall.json", status: http.StatusUnauthorized, wantErr: entity.ErrChunirecDateToken},
		{name: "記録の403は無効トークン", failedPath: "/2.0/records/showall.json", status: http.StatusForbidden, wantErr: entity.ErrChunirecDateToken},
		{name: "WORLD'S ENDの403は無効トークン", failedPath: "/2.0/records/worldsend.json", status: http.StatusForbidden, wantErr: entity.ErrChunirecDateToken},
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
			client := newTestClient(server.Client(), server.URL+"/2.0")

			_, err := client.Fetch(context.Background(), "user-token")

			assert.ErrorIs(t, err, tt.wantErr)
			if !errors.Is(tt.wantErr, entity.ErrChunirecDateSource) {
				assert.NotErrorIs(t, err, entity.ErrChunirecDateSource)
			}
		})
	}
}

func TestClientFetch_全体の自主上限を超えるとリセット時刻までAPIを呼ばない(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.December, 14, 12, 0, 0, 0, time.UTC)
	server, calls := newRecordingServer(t)
	defer server.Close()
	client := newTestClient(server.Client(), server.URL+"/2.0")
	client.now = func() time.Time { return now }
	// 1ユーザー目の初回取得（music + showall + worldsend = 3回）で上限に達する設定。
	client.globalMaxRequests = 3

	_, err := client.Fetch(context.Background(), "token-a")
	require.NoError(t, err)
	assert.Equal(t, 3, calls.total())

	// キャッシュヒットする同一トークンはAPIを呼ばず成功する。
	_, err = client.Fetch(context.Background(), "token-a")
	require.NoError(t, err)
	assert.Equal(t, 3, calls.total())

	// 別トークンは上限超過でAPIを呼ばずに429用エラーを返す。
	_, err = client.Fetch(context.Background(), "token-b")
	var rateLimit *entity.ChunirecDateRateLimitError
	require.ErrorAs(t, err, &rateLimit)
	assert.True(t, rateLimit.RetryAt.Equal(now.Add(info.ChunirecAPIRateLimitWindow)))
	assert.Equal(t, 3, calls.total())

	// 集計期間経過後は再び取得できる（楽曲はキャッシュ済みのままなので2回増える）。
	now = now.Add(info.ChunirecAPIRateLimitWindow)
	_, err = client.Fetch(context.Background(), "token-b")
	require.NoError(t, err)
	assert.Equal(t, 5, calls.total())
}

func TestClientFetch_リクエスト間隔を空けて直列に送信する(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.December, 14, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	var slept []time.Duration
	var inFlight atomic.Int32
	var maxInFlight atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		current := inFlight.Add(1)
		for {
			prev := maxInFlight.Load()
			if current <= prev || maxInFlight.CompareAndSwap(prev, current) {
				break
			}
		}
		defer inFlight.Add(-1)
		writeEmptyResponse(t, response, request)
	}))
	defer server.Close()

	client := newClientWithBaseURL(server.Client(), server.URL+"/2.0")
	client.now = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	client.sleep = func(_ context.Context, d time.Duration) error {
		mu.Lock()
		slept = append(slept, d)
		now = now.Add(d)
		mu.Unlock()
		return nil
	}

	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, token := range []string{"token-a", "token-b"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := client.Fetch(context.Background(), token)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}
	assert.Equal(t, int32(1), maxInFlight.Load())
	// music(1) + token-a(2) + token-b(2) = 5リクエストなので、2回目以降の4回で間隔待ちが起きる。
	assert.Equal(t, []time.Duration{
		info.ChunirecAPIRequestInterval,
		info.ChunirecAPIRequestInterval,
		info.ChunirecAPIRequestInterval,
		info.ChunirecAPIRequestInterval,
	}, slept)
}

func TestClientFetch_429は受けたリクエストだけに返し他のトークンを止めない(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.December, 14, 12, 0, 0, 0, time.UTC)
	reset := now.Add(7 * time.Minute)
	server, calls := newRecordingServerWith(t, func(response http.ResponseWriter, request *http.Request) bool {
		if request.URL.Query().Get("token") != "limited-token" {
			return false
		}
		response.Header().Set("X-Rate-Limit-Reset", strconv.FormatInt(reset.Unix(), 10))
		response.WriteHeader(http.StatusTooManyRequests)
		return true
	})
	defer server.Close()
	client := newTestClient(server.Client(), server.URL+"/2.0")
	client.now = func() time.Time { return now }

	// chunirec 側で上限に達したトークンは、リセット時刻を再試行時刻とする429用エラーになる。
	_, err := client.Fetch(context.Background(), "limited-token")
	var rateLimit *entity.ChunirecDateRateLimitError
	require.ErrorAs(t, err, &rateLimit)
	assert.True(t, rateLimit.RetryAt.Equal(reset))
	assert.Equal(t, 1, calls.total())

	// 別トークンはリセット時刻を待たずに取得できる（music + showall + worldsend = 3回増える）。
	_, err = client.Fetch(context.Background(), "token-b")
	require.NoError(t, err)
	assert.Equal(t, 4, calls.total())

	// 429を受けたトークンも特別扱いせず、全体の自主上限の範囲で再び送信する（楽曲はキャッシュ済み）。
	_, err = client.Fetch(context.Background(), "limited-token")
	require.ErrorAs(t, err, &rateLimit)
	assert.True(t, rateLimit.RetryAt.Equal(reset))
	assert.Equal(t, 5, calls.total())
}

func TestClientFetch_429のリセット時刻を集計期間の範囲に収める(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.December, 14, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		reset   string
		wantGap time.Duration
	}{
		{name: "リセット時刻がなければ集計期間後を再試行時刻にする", reset: "", wantGap: info.ChunirecAPIRateLimitWindow},
		{name: "過去のリセット時刻でも1秒後を再試行時刻にする", reset: strconv.FormatInt(now.Add(-time.Minute).Unix(), 10), wantGap: time.Second},
		{name: "遠い未来のリセット時刻は集計期間後で打ち切る", reset: strconv.FormatInt(now.Add(24*time.Hour).Unix(), 10), wantGap: info.ChunirecAPIRateLimitWindow},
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
			client := newTestClient(server.Client(), server.URL+"/2.0")
			client.now = func() time.Time { return now }

			_, err := client.Fetch(context.Background(), "user-token")

			var rateLimit *entity.ChunirecDateRateLimitError
			require.ErrorAs(t, err, &rateLimit)
			assert.True(t, rateLimit.RetryAt.Equal(now.Add(tt.wantGap)))
		})
	}
}

func TestClientFetch_トークンをエラーへ含めない(t *testing.T) {
	t.Parallel()

	client := newTestClient(&http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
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
	client := newTestClient(http.DefaultClient, "http://example.test")

	_, err := client.Fetch(ctx, "super-secret-token")

	assert.ErrorIs(t, err, context.Canceled)
	assert.NotContains(t, err.Error(), "super-secret-token")
}

func TestClientGetJSON_レスポンス読み込み中のキャンセルを保持する(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	client := newTestClient(&http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       cancelingBody{cancel: cancel},
		}, nil
	})}, "http://example.test")

	var output any
	err := client.getJSON(ctx, "records/showall.json", "super-secret-token", &output)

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
