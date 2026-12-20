package info

// ジャケット画像バッチ（image-batch）で使用する定数です。
const (
	// ImageBatchDefaultCacheControl はブラウザと Cloudflare に 30 日キャッシュさせる既定値です。
	// キーは内容ハッシュではなく、同じキーを手で差し替えられるようにするため immutable は付けません。
	ImageBatchDefaultCacheControl = "public, max-age=2592000"
)

// image-batch が参照する環境変数名です。
// 旧 chunisupport-image-batch の EnvironmentFile をそのまま使えるよう、旧リポジトリの名前を引き継ぎます。
const (
	// ImageBatchEnvImageBaseURL はジャケット画像（JPEG）の取得元ベースURLを指す環境変数名です。
	ImageBatchEnvImageBaseURL = "IMAGE_BASE_URL"
	// ImageBatchEnvR2Endpoint は R2 の S3 互換エンドポイント（ホスト名）を指す環境変数名です。
	ImageBatchEnvR2Endpoint = "R2_ENDPOINT"
	// ImageBatchEnvR2Bucket はアップロード先バケット名を指す環境変数名です。
	ImageBatchEnvR2Bucket = "R2_BUCKET"
	// ImageBatchEnvR2Prefix はオブジェクトキーのプレフィックスを指す環境変数名です。未設定ならバケット直下に置きます。
	ImageBatchEnvR2Prefix = "R2_PREFIX"
	// ImageBatchEnvR2AccessKey は R2 のアクセスキーIDを指す環境変数名です。
	ImageBatchEnvR2AccessKey = "R2_ACCESS_KEY" // #nosec G101 -- 秘密情報ではなく環境変数名のため
	// ImageBatchEnvR2SecretKey は R2 のシークレットアクセスキーを指す環境変数名です。
	ImageBatchEnvR2SecretKey = "R2_SECRET_KEY" // #nosec G101 -- 秘密情報ではなく環境変数名のため
	// ImageBatchEnvR2CacheControl はアップロードする WebP の Cache-Control を上書きする環境変数名です。
	ImageBatchEnvR2CacheControl = "R2_CACHE_CONTROL"
)
