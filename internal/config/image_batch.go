package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/chunisupport/chunisupport-api/internal/info"
)

// ImageBatchConfig はジャケット画像バッチの画像取得先と R2 の接続設定です。
// API 本体は読み込まないため、画像バッチ専用の実行環境にだけ設定します。
type ImageBatchConfig struct {
	ImageBaseURL   string
	R2Endpoint     string
	R2Bucket       string
	R2Prefix       string
	R2AccessKey    string
	R2SecretKey    string
	R2CacheControl string
}

// LoadImageBatchConfigFromEnv は画像バッチの設定を環境変数から読み込みます。
// Cache-Control の付け直しは画像を取得しないため、requireImageBaseURL が false のときは IMAGE_BASE_URL を求めません。
// 不足した変数はすべて名前で返し、R2 へ接続する前に終了できるようにします。
func LoadImageBatchConfigFromEnv(requireImageBaseURL bool) (ImageBatchConfig, error) {
	cacheControl, err := resolveImageBatchCacheControl(os.Getenv(info.ImageBatchEnvR2CacheControl))
	if err != nil {
		return ImageBatchConfig{}, err
	}

	cfg := ImageBatchConfig{
		ImageBaseURL:   strings.TrimSpace(os.Getenv(info.ImageBatchEnvImageBaseURL)),
		R2Endpoint:     strings.TrimSpace(os.Getenv(info.ImageBatchEnvR2Endpoint)),
		R2Bucket:       strings.TrimSpace(os.Getenv(info.ImageBatchEnvR2Bucket)),
		R2Prefix:       strings.TrimSpace(os.Getenv(info.ImageBatchEnvR2Prefix)),
		R2AccessKey:    strings.TrimSpace(os.Getenv(info.ImageBatchEnvR2AccessKey)),
		R2SecretKey:    strings.TrimSpace(os.Getenv(info.ImageBatchEnvR2SecretKey)),
		R2CacheControl: cacheControl,
	}

	var missing []string
	require := func(name, value string) {
		if value == "" {
			missing = append(missing, name)
		}
	}
	if requireImageBaseURL {
		require(info.ImageBatchEnvImageBaseURL, cfg.ImageBaseURL)
	}
	require(info.ImageBatchEnvR2Endpoint, cfg.R2Endpoint)
	require(info.ImageBatchEnvR2Bucket, cfg.R2Bucket)
	require(info.ImageBatchEnvR2AccessKey, cfg.R2AccessKey)
	require(info.ImageBatchEnvR2SecretKey, cfg.R2SecretKey)
	if len(missing) > 0 {
		return ImageBatchConfig{}, fmt.Errorf("missing env: %s", strings.Join(missing, ", "))
	}
	return cfg, nil
}

// resolveImageBatchCacheControl は R2_CACHE_CONTROL を解釈します。未設定または空白なら 30 日の既定値を返します。
// ヘッダーへそのまま入るため、改行などの制御文字は拒否します。
func resolveImageBatchCacheControl(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return info.ImageBatchDefaultCacheControl, nil
	}
	if strings.ContainsAny(value, "\r\n\x00") {
		return "", fmt.Errorf("%s contains a control character", info.ImageBatchEnvR2CacheControl)
	}
	return value, nil
}
