package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeAndValidateDatabasePoolConfig_ValidValues(t *testing.T) {
	pool := DatabasePoolConfig{
		MaxOpenConns:       new(25),
		MaxIdleConns:       new(25),
		ConnMaxLifetimeSec: new(300),
		ConnMaxIdleTimeSec: new(60),
	}

	if err := normalizeAndValidateDatabasePoolConfig(&pool); err != nil {
		require.Failf(t, "前提条件失敗", "unexpected error: %v", err)
	}
}

func TestNormalizeAndValidateClientIPConfig(t *testing.T) {
	tests := []struct {
		name    string
		cidrs   []string
		wantErr bool
	}{
		{name: "未設定は直接接続として有効", cidrs: nil},
		{name: "CIDRを正規化する", cidrs: []string{" 10.0.0.0/8 "}},
		{name: "不正なCIDRはエラー", cidrs: []string{"not-a-cidr"}, wantErr: true},
		{name: "空のCIDRはエラー", cidrs: []string{""}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clientIP := ClientIP{TrustedProxyCIDRs: tt.cidrs}
			err := normalizeAndValidateClientIPConfig(&clientIP)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			if len(tt.cidrs) > 0 {
				assert.Equal(t, "10.0.0.0/8", clientIP.TrustedProxyCIDRs[0])
			}
		})
	}
}

func TestNormalizeAndValidateCORSConfig(t *testing.T) {
	tests := []struct {
		name             string
		allowOrigins     []string
		allowCredentials bool
		wantErr          bool
	}{
		{name: "完全一致オリジンは有効", allowOrigins: []string{"https://chunisupport.example.com"}},
		{name: "ホストのワイルドカードは有効", allowOrigins: []string{"https://*.pages.dev"}, allowCredentials: true},
		{name: "ワイルドカードのみは認証情報付きで拒否", allowOrigins: []string{"https://*"}, allowCredentials: true, wantErr: true},
		{name: "複数ワイルドカードだけのホストも拒否", allowOrigins: []string{"https://**", "https://*.*"}, allowCredentials: true, wantErr: true},
		{name: "全許可は認証情報付きで拒否", allowOrigins: []string{"*"}, allowCredentials: true, wantErr: true},
		{name: "クエリ記号を含むパターンは拒否", allowOrigins: []string{"https://pr-?.example.com"}, wantErr: true},
		{name: "パス付きオリジンは拒否", allowOrigins: []string{"https://example.com/path"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cors := CORS{AllowOrigins: tt.allowOrigins, AllowCredentials: tt.allowCredentials}
			err := normalizeAndValidateCORSConfig(&cors)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestNormalizeAndValidateTimezone(t *testing.T) {
	tests := []struct {
		name       string
		timezone   string
		wantName   string
		wantOffset int
		wantErr    bool
	}{
		{name: "IANAタイムゾーンを読み込める", timezone: " Asia/Tokyo ", wantName: "Asia/Tokyo", wantOffset: 9 * 60 * 60},
		{name: "UTCを読み込める", timezone: "UTC", wantName: "UTC", wantOffset: 0},
		{name: "未指定はエラー", timezone: "", wantErr: true},
		{name: "不正なタイムゾーンはエラー", timezone: "JST", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Config{Timezone: tt.timezone}

			err := normalizeAndValidateTimezone(&cfg)

			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, cfg.Location)
			assert.Equal(t, tt.wantName, cfg.Timezone)
			assert.Equal(t, tt.wantName, cfg.Location.String())
			_, offset := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).In(cfg.Location).Zone()
			assert.Equal(t, tt.wantOffset, offset)
		})
	}
}

func TestNormalizeAndValidateLoggingConfig(t *testing.T) {
	tests := []struct {
		name       string
		logging    Logging
		loggingSet bool
		wantErr    bool
	}{
		{
			name: "標準出力とファイル出力が指定されていれば通る",
			logging: Logging{
				Level:      "info",
				AppFile:    ".log/app.log",
				AccessFile: ".log/access.log",
				Stdout:     true,
				stdoutSet:  true,
			},
			loggingSet: true,
			wantErr:    false,
		},
		{
			name: "標準出力のみでも通る",
			logging: Logging{
				Level:     "debug",
				Stdout:    true,
				stdoutSet: true,
			},
			loggingSet: true,
			wantErr:    false,
		},
		{
			name: "loggingセクションがなければエラー",
			logging: Logging{
				Level:     "info",
				Stdout:    true,
				stdoutSet: true,
			},
			loggingSet: false,
			wantErr:    true,
		},
		{
			name: "stdout未指定ならエラー",
			logging: Logging{
				Level: "info",
			},
			loggingSet: true,
			wantErr:    true,
		},
		{
			name: "不正なログレベルならエラー",
			logging: Logging{
				Level:     "warning",
				Stdout:    true,
				stdoutSet: true,
			},
			loggingSet: true,
			wantErr:    true,
		},
		{
			name: "stdout=falseでapp_fileが空ならエラー",
			logging: Logging{
				Level:      "info",
				AccessFile: ".log/access.log",
				Stdout:     false,
				stdoutSet:  true,
			},
			loggingSet: true,
			wantErr:    true,
		},
		{
			name: "stdout=falseでaccess_fileが空ならエラー",
			logging: Logging{
				Level:     "info",
				AppFile:   ".log/app.log",
				Stdout:    false,
				stdoutSet: true,
			},
			loggingSet: true,
			wantErr:    true,
		},
		{
			name: "表記差がある同一パスならエラー",
			logging: Logging{
				Level:      "info",
				AppFile:    filepath.Join(".", "log", "app.log"),
				AccessFile: filepath.Join("log", "app.log"),
				Stdout:     true,
				stdoutSet:  true,
			},
			loggingSet: true,
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := normalizeAndValidateLoggingConfig(&tt.logging, tt.loggingSet)
			assert.Equal(t, tt.wantErr, err != nil)
		})
	}
}

func TestConfigUnmarshalJSON_LoggingStdoutSpecified(t *testing.T) {
	var cfg Config
	err := json.Unmarshal([]byte(`{
		"app_port": 3000,
		"logging": {
			"level": "info",
			"stdout": false,
			"app_file": ".log/app.log",
			"access_file": ".log/access.log"
		}
	}`), &cfg)

	require.NoError(t, err)
	assert.True(t, cfg.loggingSet)
	assert.True(t, cfg.Logging.stdoutSet)
	assert.False(t, cfg.Logging.Stdout)
}

func TestConfigUnmarshalJSON_LoggingStdoutMissing(t *testing.T) {
	var cfg Config
	err := json.Unmarshal([]byte(`{
		"app_port": 3000,
		"logging": {
			"level": "info"
		}
	}`), &cfg)

	require.NoError(t, err)
	assert.True(t, cfg.loggingSet)
	assert.False(t, cfg.Logging.stdoutSet)
}

func TestSameLogPath_ResolvesSymlink(t *testing.T) {
	dir := t.TempDir()
	realDir := filepath.Join(dir, "real")
	require.NoError(t, os.Mkdir(realDir, 0750))
	linkDir := filepath.Join(dir, "link")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Skipf("symlinkを作成できない環境のためスキップします: %v", err)
	}

	assert.True(t, sameLogPath(filepath.Join(realDir, "app.log"), filepath.Join(linkDir, "app.log")))
}

func TestNormalizeAndValidateDatabasePoolConfig_ZeroValues(t *testing.T) {
	pool := DatabasePoolConfig{
		MaxOpenConns:       new(0),
		MaxIdleConns:       new(0),
		ConnMaxLifetimeSec: new(0),
		ConnMaxIdleTimeSec: new(0),
	}

	if err := normalizeAndValidateDatabasePoolConfig(&pool); err != nil {
		require.Failf(t, "前提条件失敗", "unexpected error: %v", err)
	}

	if *pool.MaxOpenConns != 0 {
		require.Failf(t, "前提条件失敗", "MaxOpenConns = %d, want 0", *pool.MaxOpenConns)
	}
	if *pool.MaxIdleConns != 0 {
		require.Failf(t, "前提条件失敗", "MaxIdleConns = %d, want 0", *pool.MaxIdleConns)
	}
	if *pool.ConnMaxLifetimeSec != 0 {
		require.Failf(t, "前提条件失敗", "ConnMaxLifetimeSec = %d, want 0", *pool.ConnMaxLifetimeSec)
	}
	if *pool.ConnMaxIdleTimeSec != 0 {
		require.Failf(t, "前提条件失敗", "ConnMaxIdleTimeSec = %d, want 0", *pool.ConnMaxIdleTimeSec)
	}
}

func TestNormalizeAndValidateDatabasePoolConfig_InvalidValue(t *testing.T) {
	pool := DatabasePoolConfig{
		MaxOpenConns:       new(-1),
		MaxIdleConns:       new(1),
		ConnMaxLifetimeSec: new(1),
		ConnMaxIdleTimeSec: new(1),
	}

	if err := normalizeAndValidateDatabasePoolConfig(&pool); err == nil {
		require.Fail(t, "expected error, got nil")
	}
}

func TestNormalizeAndValidateDatabasePoolConfig_IdleGreaterThanOpen(t *testing.T) {
	pool := DatabasePoolConfig{MaxOpenConns: new(10), MaxIdleConns: new(11), ConnMaxLifetimeSec: new(300), ConnMaxIdleTimeSec: new(60)}

	if err := normalizeAndValidateDatabasePoolConfig(&pool); err != nil {
		require.Failf(t, "前提条件失敗", "unexpected error: %v", err)
	}

	if *pool.MaxIdleConns != 10 {
		require.Failf(t, "前提条件失敗", "MaxIdleConns = %d, want 10", *pool.MaxIdleConns)
	}
}

func TestNormalizeAndValidateDatabasePoolConfig_MissingValues(t *testing.T) {
	tests := []struct {
		name string
		pool DatabasePoolConfig
	}{
		{name: "max_open_conns", pool: DatabasePoolConfig{MaxIdleConns: new(1), ConnMaxLifetimeSec: new(1), ConnMaxIdleTimeSec: new(1)}},
		{name: "max_idle_conns", pool: DatabasePoolConfig{MaxOpenConns: new(1), ConnMaxLifetimeSec: new(1), ConnMaxIdleTimeSec: new(1)}},
		{name: "conn_max_lifetime_sec", pool: DatabasePoolConfig{MaxOpenConns: new(1), MaxIdleConns: new(1), ConnMaxIdleTimeSec: new(1)}},
		{name: "conn_max_idle_time_sec", pool: DatabasePoolConfig{MaxOpenConns: new(1), MaxIdleConns: new(1), ConnMaxLifetimeSec: new(1)}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := normalizeAndValidateDatabasePoolConfig(&tc.pool); err == nil {
				require.Fail(t, "expected error, got nil")
			}
		})
	}
}

func TestNormalizeAndValidateDatabasePoolConfig_MultipleErrors(t *testing.T) {
	// 複数のフィールドが欠けている場合、すべてのエラーが報告されることを検証
	pool := DatabasePoolConfig{}

	err := normalizeAndValidateDatabasePoolConfig(&pool)
	if err == nil {
		require.Fail(t, "expected error, got nil")
	}

	errMsg := err.Error()

	// すべての必須フィールドのエラーメッセージが含まれているか確認
	expectedErrors := []string{
		"max_open_conns is required",
		"max_idle_conns is required",
		"conn_max_lifetime_sec is required",
		"conn_max_idle_time_sec is required",
	}

	for _, expected := range expectedErrors {
		if !strings.Contains(errMsg, expected) {
			assert.Failf(t, "アサーション失敗", "error message should contain %q, but got: %s", expected, errMsg)
		}
	}
}

func TestNormalizeAndValidateDatabasePoolConfig_MultipleInvalidValues(t *testing.T) {
	// 複数のフィールドが無効な値の場合、すべてのエラーが報告されることを検証
	pool := DatabasePoolConfig{
		MaxOpenConns:       new(-1),
		MaxIdleConns:       new(-2),
		ConnMaxLifetimeSec: new(-3),
		ConnMaxIdleTimeSec: new(-4),
	}

	err := normalizeAndValidateDatabasePoolConfig(&pool)
	if err == nil {
		require.Fail(t, "expected error, got nil")
	}

	errMsg := err.Error()

	// すべてのバリデーションエラーが含まれているか確認
	expectedErrors := []string{
		"max_open_conns must be 0 or greater",
		"max_idle_conns must be 0 or greater",
		"conn_max_lifetime_sec must be 0 or greater",
		"conn_max_idle_time_sec must be 0 or greater",
	}

	for _, expected := range expectedErrors {
		if !strings.Contains(errMsg, expected) {
			assert.Failf(t, "アサーション失敗", "error message should contain %q, but got: %s", expected, errMsg)
		}
	}
}

func TestNormalizeAndValidateFirebaseConfig(t *testing.T) {
	tests := []struct {
		name    string
		config  Firebase
		wantErr bool
	}{
		{
			name:    "資格情報ファイルがなければエラーになる",
			config:  Firebase{},
			wantErr: true,
		},
		{
			name:    "資格情報ファイルがあれば通る",
			config:  Firebase{CredentialsFile: "  /tmp/firebase.json  "},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := normalizeAndValidateFirebaseConfig(&tt.config)
			assert.Equal(t, tt.wantErr, err != nil)
			if !tt.wantErr {
				assert.Equal(t, strings.TrimSpace(tt.config.CredentialsFile), tt.config.CredentialsFile)
			}
		})
	}
}

func TestNormalizeAndValidateTurnstileConfig(t *testing.T) {
	tests := []struct {
		name    string
		config  Turnstile
		wantErr bool
	}{
		{
			name:    "シークレットキーがなければエラーになる",
			config:  Turnstile{},
			wantErr: true,
		},
		{
			name:    "シークレットキーがあれば通る",
			config:  Turnstile{SecretKey: "  turnstile-secret  "},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := normalizeAndValidateTurnstileConfig(&tt.config)
			assert.Equal(t, tt.wantErr, err != nil)
			if !tt.wantErr {
				assert.Equal(t, strings.TrimSpace(tt.config.SecretKey), tt.config.SecretKey)
			}
		})
	}
}

func TestApplyOpenAIConfig(t *testing.T) {
	tests := []struct {
		name    string
		key     string
		wantKey string
	}{
		{name: "無効なら空でも通る"},
		{name: "無効なら空白だけでも通る", key: "  "},
		{name: "無効でも値は空白を除いて残す", key: "  sk  ", wantKey: "sk"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			openAI := OpenAI{APIKey: tt.key}
			// When
			err := applyOpenAIConfig(&openAI, false)
			// Then
			require.NoError(t, err)
			assert.Equal(t, tt.wantKey, openAI.APIKey)
		})
	}
}

func TestNormalizeAndValidateChartConstantResearchConfig(t *testing.T) {
	tests := []struct {
		name      string
		url       string
		token     string
		wantURL   string
		wantToken string
		wantErr   bool
	}{
		{name: "未設定なら送信しない環境として通る"},
		{name: "空白だけなら未設定として通る", url: "  "},
		{name: "URLとトークンの前後の空白を除いて通る", url: "  https://example.com/api/external/best-frame  ", token: " token ", wantURL: "https://example.com/api/external/best-frame", wantToken: "token"},
		{name: "localhostへのhttpなら通る", url: "http://localhost:3000/api", token: "token", wantURL: "http://localhost:3000/api", wantToken: "token"},
		{name: "ループバックIPへのhttpなら通る", url: "http://[::1]:3000/api", token: "token", wantURL: "http://[::1]:3000/api", wantToken: "token"},
		{name: "localhost以外へのhttpはトークンが平文で流れるためエラー", url: "http://example.com/api", token: "token", wantErr: true},
		{name: "URLがあるのにトークンがなければエラー", url: "https://example.com/api", token: "  ", wantErr: true},
		{name: "http以外のスキームならエラー", url: "ftp://example.com/api", token: "token", wantErr: true},
		{name: "ホストがなければエラー", url: "https:///api", token: "token", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			research := ChartConstantResearch{URL: tt.url, Token: tt.token}
			// When
			err := normalizeAndValidateChartConstantResearchConfig(&research)
			// Then
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantURL, research.URL)
			assert.Equal(t, tt.wantToken, research.Token)
		})
	}
}

func TestNormalizeAndValidateOpenAIConfig(t *testing.T) {
	tests := []struct {
		name    string
		config  OpenAI
		wantErr string
	}{
		{name: "APIキーがあれば前後の空白を除いて通る", config: OpenAI{APIKey: "  key  "}},
		{name: "APIキーが空白だけならエラーになる", config: OpenAI{APIKey: "  "}, wantErr: "OPENAI_API_KEY environment variable is required"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			err := normalizeAndValidateOpenAIConfig(&tt.config)

			// Then
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, OpenAI{APIKey: "key"}, tt.config)
		})
	}
}

func TestNormalizeAndValidateXAPIConfig(t *testing.T) {
	tests := []struct {
		name    string
		config  XAPI
		wantErr string
	}{
		{
			name:    "コンシューマーキーとシークレットが揃えば前後の空白を除いて通る",
			config:  XAPI{ConsumerKey: "  key  ", ConsumerSecret: " secret "},
			wantErr: "",
		},
		{
			name:    "コンシューマーキーがなければエラーになる",
			config:  XAPI{ConsumerSecret: "secret"},
			wantErr: "X_API_KEY environment variable is required",
		},
		{
			name:    "シークレットがなければエラーになる",
			config:  XAPI{ConsumerKey: "key"},
			wantErr: "X_API_KEY_SECRET environment variable is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			err := normalizeAndValidateXAPIConfig(&tt.config)

			// Then
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, XAPI{ConsumerKey: "key", ConsumerSecret: "secret"}, tt.config)
		})
	}
}

func TestNormalizeAndValidateDatabaseStartupConfig(t *testing.T) {
	tests := []struct {
		name                string
		config              DatabaseStartupConfig
		wantErr             bool
		expectedMaxWaitSec  int
		expectedIntervalSec int
	}{
		{
			name:                "未設定の場合はデフォルト値が入る",
			config:              DatabaseStartupConfig{},
			wantErr:             false,
			expectedMaxWaitSec:  info.DefaultDBStartupMaxWaitSec,
			expectedIntervalSec: info.DefaultDBStartupIntervalSec,
		},
		{
			name: "明示した待機設定があればその値を使う",
			config: DatabaseStartupConfig{
				MaxWaitSec:  new(60),
				IntervalSec: new(2),
			},
			wantErr:             false,
			expectedMaxWaitSec:  60,
			expectedIntervalSec: 2,
		},
		{
			name: "最大待機秒数は0なら即時失敗として許可する",
			config: DatabaseStartupConfig{
				MaxWaitSec:  new(0),
				IntervalSec: new(1),
			},
			wantErr:             false,
			expectedMaxWaitSec:  0,
			expectedIntervalSec: 1,
		},
		{
			name: "最大待機秒数が負数ならエラーになる",
			config: DatabaseStartupConfig{
				MaxWaitSec:  new(-1),
				IntervalSec: new(1),
			},
			wantErr: true,
		},
		{
			name: "再試行間隔が0ならエラーになる",
			config: DatabaseStartupConfig{
				MaxWaitSec:  new(60),
				IntervalSec: new(0),
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := normalizeAndValidateDatabaseStartupConfig(&tt.config)

			assert.Equal(t, tt.wantErr, err != nil)
			if tt.wantErr {
				return
			}

			require.NotNil(t, tt.config.MaxWaitSec)
			require.NotNil(t, tt.config.IntervalSec)
			assert.Equal(t, tt.expectedMaxWaitSec, *tt.config.MaxWaitSec)
			assert.Equal(t, tt.expectedIntervalSec, *tt.config.IntervalSec)
		})
	}
}
