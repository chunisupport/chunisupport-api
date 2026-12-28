package turnstile

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVerifier_VerifyTurnstile(t *testing.T) {
	tests := []struct {
		name           string
		token          string
		remoteIP       string
		expectedAction string
		allowedOrigins []string
		statusCode     int
		response       siteverifyResponse
		wantErr        error
	}{
		{
			name:           "検証成功ならエラーなし",
			token:          "turnstile-token",
			remoteIP:       "203.0.113.1",
			expectedAction: "login",
			allowedOrigins: []string{"https://app.example.com"},
			statusCode:     http.StatusOK,
			response:       siteverifyResponse{Success: true, Hostname: "app.example.com", Action: "login"},
		},
		{
			name:           "検証失敗ならErrInvalidTurnstileToken",
			token:          "invalid-token",
			expectedAction: "login",
			allowedOrigins: []string{"https://app.example.com"},
			statusCode:     http.StatusOK,
			response:       siteverifyResponse{Success: false, ErrorCodes: []string{"invalid-input-response"}},
			wantErr:        usecase.ErrInvalidTurnstileToken,
		},
		{
			name:           "Siteverifyが5xxならErrInternalError",
			token:          "turnstile-token",
			expectedAction: "login",
			allowedOrigins: []string{"https://app.example.com"},
			statusCode:     http.StatusInternalServerError,
			wantErr:        usecase.ErrInternalError,
		},
		{
			name:           "空トークンならErrInvalidTurnstileToken",
			token:          "  ",
			expectedAction: "login",
			allowedOrigins: []string{"https://app.example.com"},
			wantErr:        usecase.ErrInvalidTurnstileToken,
		},
		{
			name:           "ホスト名が許可オリジンと異なるならErrInvalidTurnstileToken",
			token:          "turnstile-token",
			expectedAction: "login",
			allowedOrigins: []string{"https://app.example.com"},
			statusCode:     http.StatusOK,
			response:       siteverifyResponse{Success: true, Hostname: "evil.example", Action: "login"},
			wantErr:        usecase.ErrInvalidTurnstileToken,
		},
		{
			name:           "ホスト名が空ならErrInvalidTurnstileToken",
			token:          "turnstile-token",
			expectedAction: "login",
			allowedOrigins: []string{"https://app.example.com"},
			statusCode:     http.StatusOK,
			response:       siteverifyResponse{Success: true, Action: "login"},
			wantErr:        usecase.ErrInvalidTurnstileToken,
		},
		{
			name:           "許可ホストが空なら成功応答でもErrInvalidTurnstileToken",
			token:          "turnstile-token",
			expectedAction: "login",
			statusCode:     http.StatusOK,
			response:       siteverifyResponse{Success: true, Hostname: "app.example.com", Action: "login"},
			wantErr:        usecase.ErrInvalidTurnstileToken,
		},
		{
			name:           "actionが期待値と異なるならErrInvalidTurnstileToken",
			token:          "turnstile-token",
			expectedAction: "login",
			allowedOrigins: []string{"https://app.example.com"},
			statusCode:     http.StatusOK,
			response:       siteverifyResponse{Success: true, Hostname: "app.example.com", Action: "signup"},
			wantErr:        usecase.ErrInvalidTurnstileToken,
		},
		{
			name:           "actionが空ならErrInvalidTurnstileToken",
			token:          "turnstile-token",
			expectedAction: "signup",
			allowedOrigins: []string{"https://app.example.com"},
			statusCode:     http.StatusOK,
			response:       siteverifyResponse{Success: true, Hostname: "app.example.com"},
			wantErr:        usecase.ErrInvalidTurnstileToken,
		},
		{
			name:           "期待actionが空ならErrInvalidTurnstileToken",
			token:          "turnstile-token",
			expectedAction: "  ",
			allowedOrigins: []string{"https://app.example.com"},
			statusCode:     http.StatusOK,
			response:       siteverifyResponse{Success: true, Hostname: "app.example.com", Action: "login"},
			wantErr:        usecase.ErrInvalidTurnstileToken,
		},
		{
			name:           "ポート付きオリジンはホスト名だけで照合する",
			token:          "turnstile-token",
			expectedAction: "signup",
			allowedOrigins: []string{"http://localhost:3000"},
			statusCode:     http.StatusOK,
			response:       siteverifyResponse{Success: true, Hostname: "localhost", Action: "signup"},
		},
		{
			name:           "ポート付きホスト名も許可ホストと照合する",
			token:          "turnstile-token",
			expectedAction: "login",
			allowedOrigins: []string{"http://localhost:3000"},
			statusCode:     http.StatusOK,
			response:       siteverifyResponse{Success: true, Hostname: "localhost:3000", Action: "login"},
		},
		{
			name:           "ホスト名の大文字小文字は区別しない",
			token:          "turnstile-token",
			expectedAction: "login",
			allowedOrigins: []string{"https://APP.Example.COM"},
			statusCode:     http.StatusOK,
			response:       siteverifyResponse{Success: true, Hostname: "app.example.com", Action: "login"},
		},
		{
			name:           "複数の許可オリジンのいずれかと一致すれば成功する",
			token:          "turnstile-token",
			expectedAction: "login",
			allowedOrigins: []string{"http://localhost:3000", "https://app.example.com"},
			statusCode:     http.StatusOK,
			response:       siteverifyResponse{Success: true, Hostname: "localhost", Action: "login"},
		},
		{
			name:           "ワイルドカードの許可オリジンに一致すれば成功する",
			token:          "turnstile-token",
			expectedAction: "login",
			allowedOrigins: []string{"https://*.example.pages.dev"},
			statusCode:     http.StatusOK,
			response:       siteverifyResponse{Success: true, Hostname: "preview.example.pages.dev", Action: "login"},
		},
		{
			name:           "ワイルドカードに一致しないホストは拒否する",
			token:          "turnstile-token",
			expectedAction: "login",
			allowedOrigins: []string{"https://*.example.pages.dev"},
			statusCode:     http.StatusOK,
			response:       siteverifyResponse{Success: true, Hostname: "example.pages.dev", Action: "login"},
			wantErr:        usecase.ErrInvalidTurnstileToken,
		},
		{
			name:           "全許可のCORSオリジンはTurnstileのホストとして扱わない",
			token:          "turnstile-token",
			expectedAction: "login",
			allowedOrigins: []string{"*"},
			statusCode:     http.StatusOK,
			response:       siteverifyResponse{Success: true, Hostname: "app.example.com", Action: "login"},
			wantErr:        usecase.ErrInvalidTurnstileToken,
		},
		{
			name:           "ホストが全許可のワイルドカードだけのCORSオリジンはTurnstileのホストとして扱わない",
			token:          "turnstile-token",
			expectedAction: "login",
			allowedOrigins: []string{"https://*"},
			statusCode:     http.StatusOK,
			response:       siteverifyResponse{Success: true, Hostname: "app.example.com", Action: "login"},
			wantErr:        usecase.ErrInvalidTurnstileToken,
		},
		{
			name:           "ホストが複数のワイルドカードだけのCORSオリジンもTurnstileのホストとして扱わない",
			token:          "turnstile-token",
			expectedAction: "login",
			allowedOrigins: []string{"https://**"},
			statusCode:     http.StatusOK,
			response:       siteverifyResponse{Success: true, Hostname: "app.example.com", Action: "login"},
			wantErr:        usecase.ErrInvalidTurnstileToken,
		},
		{
			name:           "テスト用シークレットキーの応答ならホスト名とactionを照合しない",
			token:          "XXXX.DUMMY.TOKEN.XXXX",
			expectedAction: "login",
			allowedOrigins: []string{"http://localhost:3000"},
			statusCode:     http.StatusOK,
			response: siteverifyResponse{
				Success:  true,
				Hostname: "example.com",
				Metadata: siteverifyMetadata{ResultWithTestingKey: true},
			},
		},
		{
			name:           "テスト用シークレットキーの応答でも検証失敗ならErrInvalidTurnstileToken",
			token:          "XXXX.DUMMY.TOKEN.XXXX",
			expectedAction: "login",
			allowedOrigins: []string{"http://localhost:3000"},
			statusCode:     http.StatusOK,
			response: siteverifyResponse{
				Success:    false,
				ErrorCodes: []string{"invalid-input-response"},
				Metadata:   siteverifyMetadata{ResultWithTestingKey: true},
			},
			wantErr: usecase.ErrInvalidTurnstileToken,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var receivedForm url.Values
			var receivedMethod, receivedContentType string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				require.NoError(t, r.ParseForm())
				receivedForm = r.Form
				receivedMethod = r.Method
				receivedContentType = r.Header.Get("Content-Type")
				w.WriteHeader(tt.statusCode)
				if tt.statusCode == http.StatusOK {
					require.NoError(t, json.NewEncoder(w).Encode(tt.response))
				}
			}))
			defer server.Close()

			verifier := newTestVerifier(t, tt.allowedOrigins, server.URL, server.Client())

			err := verifier.VerifyTurnstile(context.Background(), tt.token, tt.remoteIP, tt.expectedAction)

			if tt.wantErr != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}

			require.NoError(t, err)
			expectedForm := url.Values{"secret": {"secret"}, "response": {tt.token}}
			if tt.remoteIP != "" {
				expectedForm.Set("remoteip", tt.remoteIP)
			}
			assert.Equal(t, expectedForm, receivedForm)
			assert.Equal(t, http.MethodPost, receivedMethod)
			assert.Equal(t, "application/x-www-form-urlencoded", receivedContentType)
		})
	}
}

func TestVerifier_VerifyTurnstile_検証失敗をログに出力しない(t *testing.T) {
	// 前提
	responseBody, err := json.Marshal(siteverifyResponse{
		Success:    false,
		ErrorCodes: []string{"invalid-input-response"},
	})
	require.NoError(t, err)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(responseBody)
	}))
	defer server.Close()

	var logOutput bytes.Buffer
	previousLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logOutput, nil)))
	t.Cleanup(func() {
		slog.SetDefault(previousLogger)
	})

	verifier := newTestVerifier(t, []string{"https://app.example.com"}, server.URL, server.Client())

	// 実行
	err = verifier.VerifyTurnstile(context.Background(), "invalid-token", "", "login")

	// 検証
	assert.ErrorIs(t, err, usecase.ErrInvalidTurnstileToken)
	assert.Empty(t, logOutput.String())
}

func TestNewVerifier_許可ホストが0件の場合だけ警告する(t *testing.T) {
	tests := []struct {
		name           string
		allowedOrigins []string
		wantWarning    bool
	}{
		{
			name:           "許可オリジンが空なら警告する",
			allowedOrigins: nil,
			wantWarning:    true,
		},
		{
			name:           "全許可のオリジンだけなら警告する",
			allowedOrigins: []string{"*", "https://*", "https://**"},
			wantWarning:    true,
		},
		{
			name:           "除外されるオリジンがあっても許可ホストが残れば警告しない",
			allowedOrigins: []string{"*", "https://app.example.com"},
			wantWarning:    false,
		},
		{
			name:           "ワイルドカードの許可ホストだけでも警告しない",
			allowedOrigins: []string{"https://*.example.pages.dev"},
			wantWarning:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			var logOutput bytes.Buffer
			previousLogger := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&logOutput, nil)))
			t.Cleanup(func() {
				slog.SetDefault(previousLogger)
			})

			// When
			NewVerifier("secret", tt.allowedOrigins)

			// Then
			if tt.wantWarning {
				assert.Contains(t, logOutput.String(), "level=WARN")
				return
			}
			assert.Empty(t, logOutput.String())
		})
	}
}

func TestVerifier_VerifyTurnstile_応答がJSONでなければ内部エラーとして原因を保持する(t *testing.T) {
	// 前提
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("not json"))
	}))
	defer server.Close()

	verifier := newTestVerifier(t, []string{"https://app.example.com"}, server.URL, server.Client())

	// 実行
	err := verifier.VerifyTurnstile(context.Background(), "turnstile-token", "", "login")

	// 検証
	require.Error(t, err)
	assert.ErrorIs(t, err, usecase.ErrInternalError)
	var syntaxErr *json.SyntaxError
	assert.ErrorAs(t, err, &syntaxErr)
}

func TestVerifier_VerifyTurnstile_通信エラーの原因を保持する(t *testing.T) {
	// 前提
	sentinel := errors.New("sentinel transport error")
	called := false
	client := &http.Client{Transport: requestContractTransport(func(_ *http.Request) (*http.Response, error) {
		called = true
		return nil, sentinel
	})}
	verifier := newTestVerifier(t, []string{"https://app.example.com"}, "http://example.invalid/siteverify", client)

	// 実行
	err := verifier.VerifyTurnstile(context.Background(), "turnstile-token", "", "login")

	// 検証
	require.Error(t, err)
	assert.ErrorIs(t, err, usecase.ErrInternalError)
	assert.ErrorIs(t, err, sentinel)
	assert.True(t, called)
}

func newTestVerifier(t *testing.T, allowedOrigins []string, endpoint string, client *http.Client) *verifier {
	t.Helper()

	verifier, ok := NewVerifier("secret", allowedOrigins).(*verifier)
	require.True(t, ok)
	verifier.endpoint = endpoint
	verifier.client = client

	return verifier
}

func TestVerifier_VerifyTurnstile_不正な形のオリジンは除外する(t *testing.T) {
	tests := []struct {
		name string
		// Given: 正しいオリジンと一緒に設定する不正なオリジン
		invalidOrigin string
		// Then: 除外された値と同じオリジンからの検証で使うホスト名
		invalidHostname string
	}{
		{
			name:            "スキームが無いオリジンは除外する",
			invalidOrigin:   "//evil-scheme.example",
			invalidHostname: "evil-scheme.example",
		},
		{
			name:            "パス付きオリジンは除外する",
			invalidOrigin:   "https://evil-path.example/extra",
			invalidHostname: "evil-path.example",
		},
		{
			name:            "クエリ付きオリジンは除外する",
			invalidOrigin:   "https://evil-query.example?x=1",
			invalidHostname: "evil-query.example",
		},
		{
			name:            "フラグメント付きオリジンは除外する",
			invalidOrigin:   "https://evil-fragment.example#frag",
			invalidHostname: "evil-fragment.example",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: 正しいオリジンと不正なオリジンを一緒に設定する。
			allowedOrigins := []string{"https://app.example.com", tt.invalidOrigin}
			newSuccessVerifier := func(hostname string) *verifier {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					require.NoError(t, json.NewEncoder(w).Encode(siteverifyResponse{
						Success:  true,
						Hostname: hostname,
						Action:   "login",
					}))
				}))
				t.Cleanup(server.Close)
				return newTestVerifier(t, allowedOrigins, server.URL, server.Client())
			}

			// When: 正しいオリジンのホストで検証する。
			err := newSuccessVerifier("app.example.com").VerifyTurnstile(context.Background(), "turnstile-token", "", "login")

			// Then: 正しいものだけが許可される。
			assert.NoError(t, err)

			// When: 除外された値と同じオリジンのホストで検証する。
			err = newSuccessVerifier(tt.invalidHostname).VerifyTurnstile(context.Background(), "turnstile-token", "", "login")

			// Then: 拒否される。
			assert.ErrorIs(t, err, usecase.ErrInvalidTurnstileToken)
		})
	}
}

func TestVerifier_VerifyTurnstile_エラー本文の読み捨てを制限する(t *testing.T) {
	body := &turnstileCountingBody{reader: strings.NewReader(strings.Repeat("x", maxResponseBytes*2))}
	client := &http.Client{Transport: requestContractTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusInternalServerError,
			Status:     "500 Internal Server Error",
			Header:     make(http.Header),
			Body:       body,
			Request:    r,
		}, nil
	})}
	verifier := newTestVerifier(t, []string{"https://app.example.com"}, "https://challenges.cloudflare.com/turnstile/v0/siteverify", client)

	err := verifier.VerifyTurnstile(context.Background(), "turnstile-token", "", "login")

	require.Error(t, err)
	assert.LessOrEqual(t, body.read, int64(maxResponseBytes))
}

type turnstileCountingBody struct {
	reader *strings.Reader
	read   int64
}

func (b *turnstileCountingBody) Read(p []byte) (int, error) {
	n, err := b.reader.Read(p)
	b.read += int64(n)
	return n, err
}

func (b *turnstileCountingBody) Close() error { return nil }
