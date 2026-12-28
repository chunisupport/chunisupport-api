// Command image-batch は通常曲と WORLD'S END の現行曲のジャケット画像を取得し、WebP に変換して R2 へアップロードするバッチです。
// 旧 chunisupport-image-batch を移したもので、楽曲一覧は API を経由せず DB から直接読み込みます。
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/config"
	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/chunisupport/chunisupport-api/internal/infra/db"
	"github.com/chunisupport/chunisupport-api/internal/infra/logger"
	"github.com/chunisupport/chunisupport-api/internal/infra/masterdata"
	infrarepo "github.com/chunisupport/chunisupport-api/internal/infra/repository"
	"github.com/chunisupport/chunisupport-api/internal/infra/transaction"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/deepteams/webp"
	"github.com/jmoiron/sqlx"
	"github.com/joho/godotenv"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

const (
	webpContentType = "image/webp"
	// webpQuality と webpMethod は旧バッチのエンコード設定です。変えると既存画像と画質が揃わなくなります。
	webpQuality = 95
	webpMethod  = 4

	// httpTimeout は画像1件の取得（本文の読み込みを含む）にかける上限です。
	httpTimeout = 30 * time.Second
	// maxResponseBytes は成功として扱う応答本文の上限です。
	maxResponseBytes = 10 << 20 // 10 MiB
	// maxImageDimension はピクセルを確保する前に、異常な幅・高さを拒否するための上限です。
	maxImageDimension = 10000
	// maxImagePixels は展開爆弾を拒否するための画素数（幅 × 高さ）の上限です。
	maxImagePixels = 25_000_000
	// maxConcurrentJobs は同時に取得・変換する画像の上限です。
	maxConcurrentJobs = 4
)

var (
	errResponseTooLarge = errors.New("response exceeds size limit")
	errImageTooLarge    = errors.New("image dimensions exceed limit")

	httpClient = &http.Client{Timeout: httpTimeout}
)

// httpStatusError は 2xx 以外の応答を表す。リトライ可否の判定にステータスコードを使う。
type httpStatusError struct {
	endpoint   string
	status     string
	statusCode int
}

func (e *httpStatusError) Error() string {
	return fmt.Sprintf("fetch %s: unexpected status %s", e.endpoint, e.status)
}

// SongImage はジャケットを取得する1曲分の情報です。
type SongImage struct {
	Title  string
	Jacket string
}

// songLoader は削除済みを除いた通常曲と WORLD'S END の楽曲を返します。テストでは DB の代わりに固定値を返します。
type songLoader func(ctx context.Context) ([]SongImage, error)

// batchLocker は多重起動を防ぐ排他ロックを取得します。acquired が false の場合は他プロセスが実行中です。
type batchLocker func(ctx context.Context) (release func(), acquired bool, err error)

// songImages は通常曲と WORLD'S END の楽曲をジャケット取得対象へ変換します。
// ジャケット未設定の楽曲は取得元の URL もオブジェクトキーも決まらないため対象外にします。
func songImages(songs []*entity.Song, worldsendSongs []*entity.WorldsendSongWithChart) []SongImage {
	images := make([]SongImage, 0, len(songs)+len(worldsendSongs))
	add := func(song *entity.Song) {
		if song.Jacket == nil || strings.TrimSpace(*song.Jacket) == "" {
			slog.Info("Skipping song without jacket: " + song.Title)
			return
		}
		images = append(images, SongImage{Title: song.Title, Jacket: *song.Jacket})
	}
	for _, song := range songs {
		add(song)
	}
	for _, worldsendSong := range worldsendSongs {
		add(worldsendSong.Song)
	}
	return images
}

func getBytes(ctx context.Context, client *http.Client, endpoint string) ([]byte, error) {
	if client == nil {
		client = httpClient
	}
	timeout := httpTimeout
	if client.Timeout > 0 {
		timeout = client.Timeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", endpoint, err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", endpoint, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		// 接続を再利用できるよう、上限内で本文を読み捨てる。
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBytes))
		return nil, &httpStatusError{endpoint: endpoint, status: resp.Status, statusCode: resp.StatusCode}
	}

	if resp.ContentLength > maxResponseBytes {
		return nil, fmt.Errorf("fetch %s: %w", endpoint, errResponseTooLarge)
	}

	data, err := readLimited(resp.Body, maxResponseBytes)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", endpoint, err)
	}
	return data, nil
}

// readLimited は最大 limit バイトまで読む。超えた場合は切り詰めた成功ではなくエラーにする。
func readLimited(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errResponseTooLarge
	}
	return data, nil
}

const jacketFetchAttempts = 3

// テストで短くできるよう変数にしている。
var jacketRetryDelay = 5 * time.Second

// 画像ジョブの開始間隔。テストで 0 にできる。
var imageJobInterval = time.Second

// fetchJacket はジャケット画像を取得してデコードする。5xx・429・通信エラーはリトライする。
func fetchJacket(ctx context.Context, url string) (image.Image, error) {
	var lastErr error
	for attempt := 1; attempt <= jacketFetchAttempts; attempt++ {
		if attempt > 1 {
			timer := time.NewTimer(jacketRetryDelay * time.Duration(attempt-1))
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, ctx.Err()
			case <-timer.C:
			}
		}

		img, err := fetchJPEG(ctx, httpClient, url)
		if err == nil {
			return img, nil
		}
		lastErr = err
		if ctx.Err() != nil || !isRetryable(err) {
			break
		}
	}
	return nil, lastErr
}

// isRetryable は一時的な失敗かどうかを返す。
// サイズ超過・寸法超過・デコード失敗は何度取得しても同じ結果になるのでリトライしない。
func isRetryable(err error) bool {
	var statusErr *httpStatusError
	if errors.As(err, &statusErr) {
		return statusErr.statusCode >= http.StatusInternalServerError || statusErr.statusCode == http.StatusTooManyRequests
	}
	// タイムアウトを含む通信エラー（context.DeadlineExceeded も net.Error を満たす）。
	var netErr net.Error
	return errors.As(err, &netErr)
}

// fetchJPEG は1回だけ取得し、寸法を確認してからデコードする。
func fetchJPEG(ctx context.Context, client *http.Client, rawURL string) (image.Image, error) {
	data, err := getBytes(ctx, client, rawURL)
	if err != nil {
		return nil, err
	}
	img, err := decodeJPEGLimited(data)
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", rawURL, err)
	}
	return img, nil
}

func decodeJPEGLimited(data []byte) (image.Image, error) {
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode jpeg config: %w", err)
	}
	if err := validateImageDimensions(cfg.Width, cfg.Height); err != nil {
		return nil, err
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode jpeg: %w", err)
	}
	return img, nil
}

func validateImageDimensions(width, height int) error {
	if width <= 0 || height <= 0 || width > maxImageDimension || height > maxImageDimension {
		return fmt.Errorf("%w: %dx%d", errImageTooLarge, width, height)
	}
	pixels := int64(width) * int64(height)
	if pixels > int64(maxImagePixels) {
		return fmt.Errorf("%w: %d pixels", errImageTooLarge, pixels)
	}
	return nil
}

func jacketObjectKey(prefix, jacket string) string {
	return prefix + jacket + ".webp"
}

// runOptions はオプトインの実行モード。既定は既存キーをスキップする通常バッチ。
type runOptions struct {
	backfillCacheControl bool
	refetchExisting      bool
	dryRun               bool
}

// parseRunOptions はコマンドラインを解釈する。
func parseRunOptions(args []string) (runOptions, error) {
	fs := flag.NewFlagSet("image-batch", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var opts runOptions
	fs.BoolVar(&opts.backfillCacheControl, "backfill-cache-control", false, "既存の .webp に Cache-Control を付け直す（オブジェクト本体は送らない）")
	fs.BoolVar(&opts.refetchExisting, "refetch-existing", false, "既存キーも公式画像を取り直して上書きする")
	fs.BoolVar(&opts.dryRun, "dry-run", false, "R2 へ書き込まず対象件数を表示する。backfill では対象キーも表示する")

	if err := fs.Parse(args); err != nil {
		return runOptions{}, err
	}
	if len(fs.Args()) > 0 {
		return runOptions{}, fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	if opts.backfillCacheControl && opts.refetchExisting {
		return runOptions{}, fmt.Errorf("-backfill-cache-control and -refetch-existing cannot be used together")
	}
	return opts, nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], loadSongsFromDB, acquireImageBatchLock))
}

// loadSongsFromDB は、呼び出し元が保持する接続プールを使って楽曲一覧を読み込みます。
// ロック取得と同じプールを共有し、画像バッチが余分なプールを開かないようにします。
func loadSongsFromDB(ctx context.Context, database *sqlx.DB) ([]SongImage, error) {
	masterCache, err := masterdata.Preload(ctx, database)
	if err != nil {
		return nil, fmt.Errorf("preload master data: %w", err)
	}
	transactionManager := transaction.NewTransactionManager(database)
	songs, err := usecase.NewSongUsecase(infrarepo.NewSongRepository(database), masterCache, transactionManager, database).
		GetAllSongsExcludingWorldsend(ctx, false, nil)
	if err != nil {
		return nil, fmt.Errorf("load songs: %w", err)
	}
	worldsendSongs, err := usecase.NewWorldsendUsecase(infrarepo.NewWorldsendChartRepository(database), transactionManager, database, nil).
		GetAllWorldsendSongs(ctx, false, nil)
	if err != nil {
		return nil, fmt.Errorf("load WORLD'S END songs: %w", err)
	}
	return songImages(songs, worldsendSongs), nil
}

// acquireImageBatchLock は、画像一覧の読込にも使う接続プールで排他ロックを取得します。
func acquireImageBatchLock(ctx context.Context, database *sqlx.DB) (func(), bool, error) {
	lock, acquired, err := db.NewAdvisoryLockProvider(database).TryAcquire(ctx, info.ImageBatchLockName)
	if err != nil {
		return nil, false, fmt.Errorf("acquire lock: %w", err)
	}
	if !acquired {
		return nil, false, nil
	}
	release := func() {
		releaseCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := lock.Release(releaseCtx); err != nil {
			slog.Error("Error releasing batch lock:", "error", err)
		}
	}
	return release, true, nil
}

// run は本番CLIを一度実行します。通常モードでは設定・ロガー・DB接続をそれぞれ一度だけ初期化し、
// 同じDB接続プールをアドバイザリロックと楽曲一覧の読込へ渡します。
func run(ctx context.Context, args []string, loadSongs func(context.Context, *sqlx.DB) ([]SongImage, error), acquireLock func(context.Context, *sqlx.DB) (func(), bool, error)) int {
	opts, err := parseRunOptions(args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		slog.Error("Error parsing flags:", "error", err)
		return 1
	}

	_ = godotenv.Load()
	imageCfg, err := config.LoadImageBatchConfigFromEnv(!opts.backfillCacheControl)
	if err != nil {
		slog.Error(fmt.Sprintf("Error loading config: %v", err), "error", err)
		return 1
	}
	if opts.backfillCacheControl {
		// backfill はDBを使わないため、DB設定がない環境でも実行できます。
		return runWithOptions(ctx, opts, imageCfg, nil, nil)
	}

	batchCfg, err := config.LoadBatchConfig()
	if err != nil {
		slog.Error("Error loading batch config:", "error", err)
		return 1
	}
	logHandler, err := logger.NewHandler(batchCfg.Logging)
	if err != nil {
		slog.Error("Error creating logger:", "error", err)
		return 1
	}
	slog.SetDefault(slog.New(logHandler))
	defer logHandler.Close()

	database, err := db.ConnectWithRetry(ctx, batchCfg.Database.DbConfig)
	if err != nil {
		slog.Error(fmt.Sprintf("Error connecting to DB: %v", err), "error", err)
		return 1
	}
	defer database.Close()

	loadSongsWithDatabase := func(loadCtx context.Context) ([]SongImage, error) {
		return loadSongs(loadCtx, database)
	}
	acquireLockWithDatabase := func(lockCtx context.Context) (func(), bool, error) {
		return acquireLock(lockCtx, database)
	}
	return runWithOptions(ctx, opts, imageCfg, loadSongsWithDatabase, acquireLockWithDatabase)
}

// runWithOptions はR2接続、排他制御、画像処理を共通化します。
func runWithOptions(ctx context.Context, opts runOptions, cfg config.ImageBatchConfig, loadSongs songLoader, acquireLock batchLocker) int {
	minioClient, err := minio.New(cfg.R2Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.R2AccessKey, cfg.R2SecretKey, ""),
		Secure: true,
	})
	if err != nil {
		slog.Error(fmt.Sprintf("Error creating MinIO client: %v", err), "error", err)
		return 1
	}

	// backfill はDBに接続しない設計のため、DBのアドバイザリロックは取りません。
	if opts.backfillCacheControl {
		if err := backfillCacheControl(ctx, minioClient, cfg, opts.dryRun); err != nil {
			slog.Error(fmt.Sprintf("Error backfilling cache-control: %v", err), "error", err)
			return 1
		}
		return 0
	}

	if !opts.dryRun && acquireLock != nil {
		release, acquired, err := acquireLock(ctx)
		if err != nil {
			slog.Error(fmt.Sprintf("Error acquiring batch lock: %v", err), "error", err)
			return 1
		}
		if !acquired {
			slog.Info("Skipping image-batch: another instance is already running")
			return 0
		}
		defer release()
	}

	if err := runBatch(ctx, cfg, minioClient, opts, loadSongs); err != nil {
		return 1
	}
	return 0
}

// listWebPKeys は prefix 配下の .webp キーを昇順で返す。
func listWebPKeys(ctx context.Context, client *minio.Client, bucket, prefix string) ([]string, error) {
	objects := client.ListObjects(ctx, bucket, minio.ListObjectsOptions{
		Prefix:    prefix,
		Recursive: true,
	})
	var keys []string
	for obj := range objects {
		if obj.Err != nil {
			return nil, obj.Err
		}
		if !strings.HasSuffix(obj.Key, ".webp") {
			continue
		}
		keys = append(keys, obj.Key)
	}
	sort.Strings(keys)
	return keys, nil
}

// backfillCacheControl は既存 .webp のメタデータだけを付け直す。本体は再アップロードしない。
func backfillCacheControl(ctx context.Context, client *minio.Client, cfg config.ImageBatchConfig, dryRun bool) error {
	keys, err := listWebPKeys(ctx, client, cfg.R2Bucket, cfg.R2Prefix)
	if err != nil {
		return err
	}
	slog.Info(fmt.Sprintf("backfill cache-control: %d object(s), bucket=%s, prefix=%q, cache-control=%q", len(keys), cfg.R2Bucket, cfg.R2Prefix, cfg.R2CacheControl))
	for _, key := range keys {
		slog.Info(key)
	}
	if dryRun {
		slog.Info("dry-run: metadata was not updated")
		return nil
	}

	var failures int
	for _, key := range keys {
		if err := ctx.Err(); err != nil {
			return err
		}
		_, err := client.CopyObject(ctx, minio.CopyDestOptions{
			Bucket:          cfg.R2Bucket,
			Object:          key,
			ContentType:     webpContentType,
			CacheControl:    cfg.R2CacheControl,
			ReplaceMetadata: true,
		}, minio.CopySrcOptions{
			Bucket: cfg.R2Bucket,
			Object: key,
		})
		if err != nil {
			slog.Error(fmt.Sprintf("Error updating metadata for %s: %v", key, err))
			failures++
			continue
		}
	}
	if failures > 0 {
		return fmt.Errorf("%d object(s) failed cache-control backfill", failures)
	}
	return nil
}

// planJackets はアップロード対象とスキップ件数を決める。refetchExisting が false のとき既存キーは対象外。
func planJackets(songs []SongImage, existing map[string]bool, prefix string, refetchExisting bool) (upload []SongImage, skipped int) {
	for _, song := range songs {
		if !refetchExisting && existing[jacketObjectKey(prefix, song.Jacket)] {
			skipped++
			continue
		}
		upload = append(upload, song)
	}
	return upload, skipped
}

// runBatch は楽曲を先に読み込む。DB 設定の不足や DB 障害では R2 に触れずに終了させるため。
func runBatch(ctx context.Context, cfg config.ImageBatchConfig, minioClient *minio.Client, opts runOptions, loadSongs songLoader) error {
	songs, err := loadSongs(ctx)
	if err != nil {
		slog.Error(fmt.Sprintf("Error loading songs: %v", err), "error", err)
		return err
	}

	keys, err := listWebPKeys(ctx, minioClient, cfg.R2Bucket, cfg.R2Prefix)
	if err != nil {
		slog.Error("Error listing objects:", "error", err)
		return err
	}
	existing := make(map[string]bool, len(keys))
	for _, key := range keys {
		existing[key] = true
	}

	upload, skipped := planJackets(songs, existing, cfg.R2Prefix, opts.refetchExisting)
	if opts.dryRun {
		printJacketDryRun(cfg, upload, existing, skipped, opts.refetchExisting)
		return nil
	}

	for _, song := range songs {
		if opts.refetchExisting || !existing[jacketObjectKey(cfg.R2Prefix, song.Jacket)] {
			continue
		}
		slog.Info("Skipping existing file: " + song.Title + " (" + song.Jacket + ".webp)")
	}

	failures := runImageJobs(ctx, upload, func(jobCtx context.Context, song SongImage) error {
		return processSong(jobCtx, cfg, minioClient, song)
	})
	if failures > 0 {
		slog.Error(fmt.Sprintf("Error: %d image processing failure(s)", failures))
		return fmt.Errorf("%d image processing failure(s)", failures)
	}
	return nil
}

func printJacketDryRun(cfg config.ImageBatchConfig, upload []SongImage, existing map[string]bool, skipped int, refetchExisting bool) {
	mode := "upload-missing"
	if refetchExisting {
		mode = "refetch-existing"
	}
	overwrite := 0
	for _, song := range upload {
		if existing[jacketObjectKey(cfg.R2Prefix, song.Jacket)] {
			overwrite++
		}
	}
	slog.Info(fmt.Sprintf("dry-run: %s: %d song(s) would be uploaded (%d overwrite existing, %d new), %d skipped, cache-control=%q", mode, len(upload), overwrite, len(upload)-overwrite, skipped, cfg.R2CacheControl))
	for _, song := range upload {
		key := jacketObjectKey(cfg.R2Prefix, song.Jacket)
		if existing[key] {
			slog.Info(fmt.Sprintf("overwrite %s", key))
			continue
		}
		slog.Info(fmt.Sprintf("new %s", key))
	}
}

func webpPutOptions(cfg config.ImageBatchConfig) minio.PutObjectOptions {
	return minio.PutObjectOptions{
		ContentType:  webpContentType,
		CacheControl: cfg.R2CacheControl,
	}
}

// processSong は1曲のジャケットを取得して WebP に変換し、R2 へアップロードする。
// 取得または変換に失敗したときは PutObject を呼ばない。既存オブジェクトは上書きされない。
func processSong(ctx context.Context, cfg config.ImageBatchConfig, minioClient *minio.Client, song SongImage) error {
	slog.Info("Fetching: " + song.Title + " (" + song.Jacket + ".jpg)")

	img, err := fetchJacket(ctx, cfg.ImageBaseURL+song.Jacket+".jpg")
	if err != nil {
		slog.Error(fmt.Sprintf("Error fetching image: %s: %v", song.Title, err), "song", song.Title, "error", err)
		return err
	}

	var buf bytes.Buffer

	if err := webp.Encode(&buf, img, &webp.EncoderOptions{
		Quality: webpQuality,
		Method:  webpMethod,
	}); err != nil {
		slog.Error(fmt.Sprintf("Error encoding WebP: %v", err), "error", err)
		return err
	}

	_, err = minioClient.PutObject(
		ctx,
		cfg.R2Bucket,
		jacketObjectKey(cfg.R2Prefix, song.Jacket),
		bytes.NewReader(buf.Bytes()),
		int64(buf.Len()),
		webpPutOptions(cfg),
	)
	if err != nil {
		slog.Error(fmt.Sprintf("Error uploading to R2: %v", err), "error", err)
		return err
	}
	return nil
}

// runImageJobs は対象楽曲を処理し、失敗件数を返す。
// 1件が失敗しても残りの処理は続ける。同時に処理するのは maxConcurrentJobs 件まで。
// ctx がキャンセルされた場合は新規ジョブの投入を止め、未処理分も失敗件数に含めて終了する。
func runImageJobs(ctx context.Context, songs []SongImage, process func(context.Context, SongImage) error) int {
	sem := make(chan struct{}, maxConcurrentJobs)
	var wg sync.WaitGroup
	var failures atomic.Int32

	for i, song := range songs {
		select {
		case <-ctx.Done():
			wg.Wait()
			return int(failures.Load()) + len(songs) - i
		case sem <- struct{}{}:
		}

		wg.Go(func() {
			defer func() { <-sem }()
			if err := process(ctx, song); err != nil {
				failures.Add(1)
			}
		})

		if i+1 < len(songs) && imageJobInterval > 0 {
			timer := time.NewTimer(imageJobInterval)
			select {
			case <-ctx.Done():
				timer.Stop()
				wg.Wait()
				return int(failures.Load()) + len(songs) - i - 1
			case <-timer.C:
			}
		}
	}

	wg.Wait()
	return int(failures.Load())
}
