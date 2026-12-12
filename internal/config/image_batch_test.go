package config

import (
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setImageBatchEnv(t *testing.T) {
	t.Helper()
	t.Setenv(info.ImageBatchEnvImageBaseURL, "https://example.invalid/images/")
	t.Setenv(info.ImageBatchEnvR2Endpoint, "example.invalid")
	t.Setenv(info.ImageBatchEnvR2Bucket, "example-bucket")
	t.Setenv(info.ImageBatchEnvR2Prefix, "jackets/")
	t.Setenv(info.ImageBatchEnvR2AccessKey, "access")
	t.Setenv(info.ImageBatchEnvR2SecretKey, "secret")
	t.Setenv(info.ImageBatchEnvR2CacheControl, "")
}

func TestResolveImageBatchCacheControl(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{name: "未設定なら既定値", raw: "", want: info.ImageBatchDefaultCacheControl},
		{name: "空白だけなら既定値", raw: " \t", want: info.ImageBatchDefaultCacheControl},
		{name: "前後の空白を除いて採用する", raw: "  public, max-age=60  ", want: "public, max-age=60"},
		{name: "改行を含むとエラー", raw: "public\nmax-age=1", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := resolveImageBatchCacheControl(tt.raw)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestLoadImageBatchConfigFromEnv(t *testing.T) {
	t.Run("環境変数の値をそのまま使い、Cache-Controlは既定値を補う", func(t *testing.T) {
		setImageBatchEnv(t)

		cfg, err := LoadImageBatchConfigFromEnv(true)

		require.NoError(t, err)
		assert.Equal(t, ImageBatchConfig{
			ImageBaseURL:   "https://example.invalid/images/",
			R2Endpoint:     "example.invalid",
			R2Bucket:       "example-bucket",
			R2Prefix:       "jackets/",
			R2AccessKey:    "access",
			R2SecretKey:    "secret",
			R2CacheControl: info.ImageBatchDefaultCacheControl,
		}, cfg)
	})

	t.Run("R2_CACHE_CONTROLで上書きできる", func(t *testing.T) {
		setImageBatchEnv(t)
		t.Setenv(info.ImageBatchEnvR2CacheControl, "public, max-age=60")

		cfg, err := LoadImageBatchConfigFromEnv(true)

		require.NoError(t, err)
		assert.Equal(t, "public, max-age=60", cfg.R2CacheControl)
	})

	t.Run("R2_CACHE_CONTROLに制御文字があるとエラー", func(t *testing.T) {
		setImageBatchEnv(t)
		t.Setenv(info.ImageBatchEnvR2CacheControl, "public\r\nmax-age=1")

		_, err := LoadImageBatchConfigFromEnv(true)

		assert.Error(t, err)
	})

	t.Run("R2_PREFIXは省略できる", func(t *testing.T) {
		setImageBatchEnv(t)
		t.Setenv(info.ImageBatchEnvR2Prefix, "")

		cfg, err := LoadImageBatchConfigFromEnv(true)

		require.NoError(t, err)
		assert.Empty(t, cfg.R2Prefix)
	})

	t.Run("不足した変数をすべて名前で返す", func(t *testing.T) {
		for _, name := range []string{
			info.ImageBatchEnvImageBaseURL,
			info.ImageBatchEnvR2Endpoint,
			info.ImageBatchEnvR2Bucket,
			info.ImageBatchEnvR2Prefix,
			info.ImageBatchEnvR2AccessKey,
			info.ImageBatchEnvR2SecretKey,
			info.ImageBatchEnvR2CacheControl,
		} {
			t.Setenv(name, "")
		}

		_, err := LoadImageBatchConfigFromEnv(true)

		require.Error(t, err)
		assert.EqualError(t, err, "missing env: IMAGE_BASE_URL, R2_ENDPOINT, R2_BUCKET, R2_ACCESS_KEY, R2_SECRET_KEY")
	})

	t.Run("画像を取得しないモードではIMAGE_BASE_URLを求めない", func(t *testing.T) {
		setImageBatchEnv(t)
		t.Setenv(info.ImageBatchEnvImageBaseURL, "")

		_, err := LoadImageBatchConfigFromEnv(false)

		assert.NoError(t, err)
	})
}
