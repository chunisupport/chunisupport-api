package registry

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/chunisupport/chunisupport-api/internal/info"
)

// errLocationNotSet は管理画面でデータソースの取得先が設定されていないことを表します。
var errLocationNotSet = errors.New("datasource location is not set in the admin settings")

// init registers available datasource providers.
func init() {
	Register("official", urlProvider("official"))
	Register("additional_songs", sheetProvider("additional_songs"))
	Register("st1027", urlProvider("st1027"))
	Register("mainframe", sheetProvider("mainframe"))
	Register("otoge_db", urlProvider("otoge_db"))
}

// urlProvider は管理画面で設定したURLから取得するデータソースのプロバイダーを返します。
func urlProvider(sourceType string) Provider {
	return func(location string) (Definition, error) {
		if location == "" {
			return Definition{}, errLocationNotSet
		}
		return Definition{Type: sourceType, URL: location}, nil
	}
}

// sheetProvider は管理画面で設定したスプレッドシートIDから取得するデータソースのプロバイダーを返します。
// APIキーは秘密情報のため、Sheets APIのベースURLとともに環境変数から読みます。
func sheetProvider(sourceType string) Provider {
	return func(sheetID string) (Definition, error) {
		if sheetID == "" {
			return Definition{}, errLocationNotSet
		}
		apiKey, err := requireNonEmptyEnv(info.SongBatchEnvGoogleCloudAPIKey)
		if err != nil {
			return Definition{}, fmt.Errorf("%s requires Google Cloud API key: %w", sourceType, err)
		}
		baseURL, err := requireNonEmptyEnv(info.SongBatchEnvGoogleSpreadsheetBaseURL)
		if err != nil {
			return Definition{}, fmt.Errorf("%s requires Google Spreadsheet base URL: %w", sourceType, err)
		}
		// URLフィールドはダウンロードに使わないが、ログでの識別用にシートのURLを設定する
		return Definition{
			Type: sourceType,
			URL:  fmt.Sprintf("https://docs.google.com/spreadsheets/d/%s", sheetID),
			Params: map[string]string{
				"apiKey":  apiKey,
				"sheetID": sheetID,
				"baseURL": baseURL,
			},
		}, nil
	}
}

// requireNonEmptyEnv は必須の環境変数を前後の空白を除いて返します。
// CRLF 改行の .env などで末尾に \r が混ざっても URL や API キーを壊さないよう、空白を除いた値を使います。
func requireNonEmptyEnv(key string) (string, error) {
	value, ok := os.LookupEnv(key)
	if !ok {
		return "", fmt.Errorf("%s environment variable not set", key)
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fmt.Errorf("%s environment variable must not be empty", key)
	}
	return value, nil
}
