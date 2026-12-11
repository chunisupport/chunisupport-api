package registry

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRequireNonEmptyEnv(t *testing.T) {
	// 環境変数が欠落しているケース
	t.Run("missing environment variable", func(t *testing.T) {
		const key = "TEST_REQUIRE_NON_EMPTY_ENV_MISSING"
		if err := os.Unsetenv(key); err != nil {
			t.Fatalf("failed to unset env: %v", err)
		}

		_, err := requireNonEmptyEnv(key)
		if err == nil || !strings.Contains(err.Error(), "not set") {
			t.Fatalf("expected missing environment variable error, got %v", err)
		}
	})

	// 環境変数が空のケース
	t.Run("blank environment variable", func(t *testing.T) {
		const key = "TEST_REQUIRE_NON_EMPTY_ENV_BLANK"
		t.Setenv(key, "   ")

		_, err := requireNonEmptyEnv(key)
		if err == nil || !strings.Contains(err.Error(), "must not be empty") {
			t.Fatalf("expected empty environment variable error, got %v", err)
		}
	})

	// 有効な環境変数のケース
	t.Run("valid environment variable", func(t *testing.T) {
		const key = "TEST_REQUIRE_NON_EMPTY_ENV_VALID"
		expected := "value"
		t.Setenv(key, expected)

		value, err := requireNonEmptyEnv(key)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if value != expected {
			t.Fatalf("expected %q, got %q", expected, value)
		}
	})

	// CRLF 改行の .env などで前後に空白や \r が混ざるケース
	t.Run("environment variable with surrounding whitespace", func(t *testing.T) {
		const key = "TEST_REQUIRE_NON_EMPTY_ENV_TRIM"
		t.Setenv(key, " https://sheets.example.com/v4/spreadsheets\r\n")

		value, err := requireNonEmptyEnv(key)

		require.NoError(t, err)
		assert.Equal(t, "https://sheets.example.com/v4/spreadsheets", value)
	})
}

func TestResolve_管理画面の取得先から定義を組み立てる(t *testing.T) {
	t.Setenv("CHUNISUPPORT_BATCH_GOOGLE_CLOUD_API_KEY", "api-key")
	t.Setenv("CHUNISUPPORT_BATCH_GOOGLE_SPREADSHEET_BASE_URL", "https://sheets.example.com/v4/spreadsheets")
	tests := []struct {
		name       string
		sourceType string
		location   string
		wantURL    string
		wantParams any
		wantErr    error
	}{
		{name: "URLのデータソースは取得先をそのまま使う", sourceType: "official", location: "https://example.com/music.json", wantURL: "https://example.com/music.json"},
		{
			name: "スプレッドシートのデータソースはIDと環境変数のAPIキーを使う", sourceType: "mainframe", location: "sheet-id",
			wantURL:    "https://docs.google.com/spreadsheets/d/sheet-id",
			wantParams: map[string]string{"apiKey": "api-key", "sheetID": "sheet-id", "baseURL": "https://sheets.example.com/v4/spreadsheets"},
		},
		{name: "URLの取得先が未設定ならエラー", sourceType: "otoge_db", wantErr: errLocationNotSet},
		{name: "スプレッドシートIDが未設定ならエラー", sourceType: "additional_songs", wantErr: errLocationNotSet},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			ds, err := Resolve(tt.sourceType, tt.location)

			// Then
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.sourceType, ds.Type)
			assert.Equal(t, tt.wantURL, ds.URL)
			assert.Equal(t, tt.wantParams, ds.Params)
		})
	}
}
