package main

import (
	"bytes"
	"context"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/config"
	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/joho/godotenv"
	"github.com/stretchr/testify/assert"
)

func TestSongImages(t *testing.T) {
	tests := []struct {
		name string
		// Given
		songs          []*entity.Song
		worldsendSongs []*entity.WorldsendSongWithChart
		// Then
		want []SongImage
	}{
		{
			name:  "通常曲の後にWORLD'S ENDを並べる",
			songs: []*entity.Song{{Title: "Normal", Jacket: new("normal_jacket")}},
			worldsendSongs: []*entity.WorldsendSongWithChart{
				{Song: &entity.Song{Title: "Worldsend Song", Jacket: new("worldsend_jacket")}},
			},
			want: []SongImage{
				{Title: "Normal", Jacket: "normal_jacket"},
				{Title: "Worldsend Song", Jacket: "worldsend_jacket"},
			},
		},
		{
			name: "ジャケット未設定の楽曲は対象外",
			songs: []*entity.Song{
				{Title: "No jacket"},
				{Title: "Blank jacket", Jacket: new(" ")},
				{Title: "Has jacket", Jacket: new("jacket")},
			},
			worldsendSongs: []*entity.WorldsendSongWithChart{{Song: &entity.Song{Title: "No WE jacket"}}},
			want:           []SongImage{{Title: "Has jacket", Jacket: "jacket"}},
		},
		{
			name: "楽曲がなければ空",
			want: []SongImage{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			got := songImages(tt.songs, tt.worldsendSongs)

			// Then
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestFetchJacketRetriesServerError(t *testing.T) {
	jacketRetryDelay = time.Millisecond
	t.Cleanup(func() { jacketRetryDelay = 5 * time.Second })

	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		_ = jpeg.Encode(w, image.NewRGBA(image.Rect(0, 0, 2, 2)), nil)
	}))
	t.Cleanup(server.Close)

	if _, err := fetchJacket(context.Background(), server.URL+"/jacket.jpg"); err != nil {
		t.Fatalf("fetchJacket() error = %v", err)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("calls = %d, want 2", got)
	}
}

func TestFetchJacketRejectsErrorStatus(t *testing.T) {
	jacketRetryDelay = time.Millisecond
	t.Cleanup(func() { jacketRetryDelay = 5 * time.Second })

	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, "not found", http.StatusNotFound)
	}))
	t.Cleanup(server.Close)

	if _, err := fetchJacket(context.Background(), server.URL+"/jacket.jpg"); err == nil {
		t.Fatal("fetchJacket() error = nil, want an HTTP status error")
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("calls = %d, want 1 (404 should not be retried)", got)
	}
}

func TestFetchJacketRetriesTooManyRequests(t *testing.T) {
	jacketRetryDelay = time.Millisecond
	t.Cleanup(func() { jacketRetryDelay = 5 * time.Second })

	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			http.Error(w, "slow down", http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		_ = jpeg.Encode(w, image.NewRGBA(image.Rect(0, 0, 2, 2)), nil)
	}))
	t.Cleanup(server.Close)

	if _, err := fetchJacket(context.Background(), server.URL+"/jacket.jpg"); err != nil {
		t.Fatalf("fetchJacket() error = %v", err)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("calls = %d, want 2", got)
	}
}

func TestFetchJacketDoesNotRetryPermanentFailures(t *testing.T) {
	jacketRetryDelay = time.Millisecond
	t.Cleanup(func() { jacketRetryDelay = 5 * time.Second })

	tests := []struct {
		name    string
		payload func(t *testing.T) []byte
		wantErr error
	}{
		{name: "oversized dimensions", payload: func(t *testing.T) []byte { return jpegWithDimensions(t, maxImageDimension+1, 1) }, wantErr: errImageTooLarge},
		{name: "not a jpeg", payload: func(*testing.T) []byte { return []byte("<html>not an image</html>") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			payload := tt.payload(t)
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				_, _ = w.Write(payload)
			}))
			t.Cleanup(server.Close)

			_, err := fetchJacket(context.Background(), server.URL+"/jacket.jpg")
			if err == nil {
				t.Fatal("fetchJacket() error = nil, want an error")
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Fatalf("fetchJacket() error = %v, want %v", err, tt.wantErr)
			}
			if got := calls.Load(); got != 1 {
				t.Fatalf("calls = %d, want 1 (permanent failures should not be retried)", got)
			}
		})
	}
}

func TestIsRetryable(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "503", err: &httpStatusError{statusCode: http.StatusServiceUnavailable}, want: true},
		{name: "429", err: &httpStatusError{statusCode: http.StatusTooManyRequests}, want: true},
		{name: "404", err: &httpStatusError{statusCode: http.StatusNotFound}, want: false},
		{name: "timeout", err: fmt.Errorf("fetch x: %w", context.DeadlineExceeded), want: true},
		{name: "oversized response", err: fmt.Errorf("fetch x: %w", errResponseTooLarge), want: false},
		{name: "oversized image", err: fmt.Errorf("decode x: %w", errImageTooLarge), want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isRetryable(tt.err); got != tt.want {
				t.Fatalf("isRetryable(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}

func TestRunImageJobsCountsFailuresAndContinues(t *testing.T) {
	imageJobInterval = 0
	t.Cleanup(func() { imageJobInterval = time.Second })

	var calls atomic.Int32
	songs := []SongImage{
		{Title: "ok", Jacket: "ok"},
		{Title: "bad", Jacket: "bad"},
		{Title: "also bad", Jacket: "also-bad"},
	}
	failures := runImageJobs(context.Background(), songs, func(_ context.Context, song SongImage) error {
		calls.Add(1)
		if song.Jacket == "bad" || song.Jacket == "also-bad" {
			return fmt.Errorf("process %s", song.Jacket)
		}
		return nil
	})
	if failures != 2 {
		t.Fatalf("failures = %d, want 2", failures)
	}
	if got := calls.Load(); got != 3 {
		t.Fatalf("calls = %d, want 3 (a failure does not stop the rest)", got)
	}
}

func TestRunImageJobsSucceedsWhenEmptyOrAllSuccessful(t *testing.T) {
	imageJobInterval = 0
	t.Cleanup(func() { imageJobInterval = time.Second })

	songs := []SongImage{{Title: "a", Jacket: "a"}, {Title: "b", Jacket: "b"}}
	if got := runImageJobs(context.Background(), nil, func(context.Context, SongImage) error {
		t.Error("process should not be called for an empty song list")
		return nil
	}); got != 0 {
		t.Fatalf("failures = %d, want 0", got)
	}
	if got := runImageJobs(context.Background(), songs, func(context.Context, SongImage) error {
		return nil
	}); got != 0 {
		t.Fatalf("failures = %d, want 0", got)
	}
}

func TestRunImageJobsStopsOnCanceledContext(t *testing.T) {
	// Given: 長い開始間隔があってもキャンセル時は即座に停止する
	imageJobInterval = time.Hour
	t.Cleanup(func() { imageJobInterval = time.Second })

	ctx, cancel := context.WithCancel(context.Background())
	var calls atomic.Int32
	songs := []SongImage{
		{Title: "first", Jacket: "first"},
		{Title: "second", Jacket: "second"},
		{Title: "third", Jacket: "third"},
	}

	// When: 1曲目の処理中にキャンセルする
	failures := runImageJobs(ctx, songs, func(context.Context, SongImage) error {
		calls.Add(1)
		cancel()
		return nil
	})

	// Then: 残りの2曲を開始せず未処理分を失敗件数として返す
	assert.Equal(t, int32(1), calls.Load())
	assert.Equal(t, 2, failures)
}

func TestFetchJacketStopsRetryOnCanceledContext(t *testing.T) {
	// Given
	jacketRetryDelay = time.Hour
	t.Cleanup(func() { jacketRetryDelay = 5 * time.Second })

	ctx, cancel := context.WithCancel(context.Background())
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		cancel()
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	t.Cleanup(server.Close)

	// When
	_, err := fetchJacket(ctx, server.URL+"/jacket.jpg")

	// Then
	assert.Error(t, err)
	assert.Equal(t, int32(1), calls.Load())
}

// runWithImageConfig はテストがDB設定なしでR2処理へ依存性を注入するための経路です。
func runWithImageConfig(ctx context.Context, args []string, loadSongs songLoader, acquireLock batchLocker) int {
	opts, err := parseRunOptions(args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		fmt.Println("Error parsing flags:", err)
		return 1
	}

	_ = godotenv.Load()
	cfg, err := config.LoadImageBatchConfigFromEnv(!opts.backfillCacheControl)
	if err != nil {
		fmt.Println("Error loading config:", err)
		return 1
	}
	return runWithOptions(ctx, opts, cfg, loadSongs, acquireLock)
}

func TestRunWithContextSkipsWhenBatchLockNotAcquired(t *testing.T) {
	// Given
	t.Setenv(info.ImageBatchEnvImageBaseURL, "https://example.test/images/")
	t.Setenv(info.ImageBatchEnvR2Endpoint, "example.test")
	t.Setenv(info.ImageBatchEnvR2Bucket, "bucket")
	t.Setenv(info.ImageBatchEnvR2AccessKey, "access")
	t.Setenv(info.ImageBatchEnvR2SecretKey, "secret")

	songLoadCalled := false
	lockCalled := false

	// When
	code := runWithImageConfig(context.Background(), nil, func(context.Context) ([]SongImage, error) {
		songLoadCalled = true
		return nil, nil
	}, func(context.Context) (func(), bool, error) {
		lockCalled = true
		return nil, false, nil
	})

	// Then: 他のインスタンスが実行中なら楽曲読込やR2操作を行わず終了コード0でスキップする
	assert.Equal(t, 0, code)
	assert.True(t, lockCalled)
	assert.False(t, songLoadCalled)
}

func TestRunWithContextFailsWhenBatchLockErrors(t *testing.T) {
	// Given
	t.Setenv(info.ImageBatchEnvImageBaseURL, "https://example.test/images/")
	t.Setenv(info.ImageBatchEnvR2Endpoint, "example.test")
	t.Setenv(info.ImageBatchEnvR2Bucket, "bucket")
	t.Setenv(info.ImageBatchEnvR2AccessKey, "access")
	t.Setenv(info.ImageBatchEnvR2SecretKey, "secret")

	songLoadCalled := false

	// When
	code := runWithImageConfig(context.Background(), nil, func(context.Context) ([]SongImage, error) {
		songLoadCalled = true
		return nil, nil
	}, func(context.Context) (func(), bool, error) {
		return nil, false, errors.New("db lock failed")
	})

	// Then
	assert.Equal(t, 1, code)
	assert.False(t, songLoadCalled)
}

func TestProcessSongReturnsFetchError(t *testing.T) {
	jacketRetryDelay = time.Millisecond
	t.Cleanup(func() { jacketRetryDelay = 5 * time.Second })

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "fixture: jacket missing", http.StatusNotFound)
	}))
	t.Cleanup(server.Close)

	err := processSong(context.Background(), config.ImageBatchConfig{ImageBaseURL: server.URL + "/images/"}, nil, SongImage{
		Title:  "Local failing jacket",
		Jacket: "missing",
	})
	if err == nil {
		t.Fatal("processSong() error = nil, want a fetch error")
	}
	if !strings.Contains(err.Error(), "404 Not Found") {
		t.Fatalf("processSong() error = %v, want 404 Not Found", err)
	}
}

func TestBatchExitCode(t *testing.T) {
	if os.Getenv("IMAGE_BATCH_EXIT_TEST") == "1" {
		// DB の代わりにモードごとの固定楽曲を返す。読み込んだ回数は親プロセスが出力から数える。
		os.Exit(runWithImageConfig(context.Background(), strings.Fields(os.Getenv("IMAGE_BATCH_ARGS")), func(context.Context) ([]SongImage, error) {
			fmt.Println(fixtureSongsLoaded)
			mode := os.Getenv("IMAGE_BATCH_FIXTURE_MODE")
			if mode == "load-fail" {
				return nil, errors.New("fixture: db unavailable")
			}
			return fixtureSongs(mode), nil
		}, nil))
	}

	t.Run("fetch failure", func(t *testing.T) {
		got := runBatchFixture(t, "fetch-fail")
		if got.exitCode == 0 {
			t.Fatalf("exit code = 0, want non-zero\n%s", got.output)
		}
		if got.images != 1 || got.uploads != 0 {
			t.Fatalf("images=%d uploads=%d, want 1 and 0\n%s", got.images, got.uploads, got.output)
		}
		if !strings.Contains(got.output, "404 Not Found") {
			t.Fatalf("output missing fetch error:\n%s", got.output)
		}
		if !strings.Contains(got.output, "Error: 1 image processing failure(s)") {
			t.Fatalf("output missing failure summary:\n%s", got.output)
		}
	})

	t.Run("upload failure", func(t *testing.T) {
		got := runBatchFixture(t, "upload-fail")
		if got.exitCode == 0 {
			t.Fatalf("exit code = 0, want non-zero\n%s", got.output)
		}
		if got.images != 1 || got.uploads != 1 {
			t.Fatalf("images=%d uploads=%d, want 1 and 1\n%s", got.images, got.uploads, got.output)
		}
		if !strings.Contains(got.output, "Error uploading to R2: fixture: R2 upload denied") {
			t.Fatalf("output missing upload error:\n%s", got.output)
		}
		if !strings.Contains(got.output, "Error: 1 image processing failure(s)") {
			t.Fatalf("output missing failure summary:\n%s", got.output)
		}
	})

	t.Run("success", func(t *testing.T) {
		got := runBatchFixture(t, "success")
		if got.exitCode != 0 {
			t.Fatalf("exit code = %d, want 0\n%s", got.exitCode, got.output)
		}
		if got.images != 1 || got.uploads != 1 {
			t.Fatalf("images=%d uploads=%d, want 1 and 1\n%s", got.images, got.uploads, got.output)
		}
		if strings.Contains(got.output, "image processing failure") {
			t.Fatalf("successful run reported a failure:\n%s", got.output)
		}
	})

	t.Run("skip existing", func(t *testing.T) {
		got := runBatchFixture(t, "skip")
		if got.exitCode != 0 {
			t.Fatalf("exit code = %d, want 0\n%s", got.exitCode, got.output)
		}
		if got.images != 0 || got.uploads != 0 {
			t.Fatalf("images=%d uploads=%d, want 0 and 0\n%s", got.images, got.uploads, got.output)
		}
		if !strings.Contains(got.output, "Skipping existing file:") {
			t.Fatalf("output missing skip log:\n%s", got.output)
		}
	})

	t.Run("continues after failure", func(t *testing.T) {
		got := runBatchFixture(t, "mixed")
		if got.exitCode == 0 {
			t.Fatalf("exit code = 0, want non-zero\n%s", got.output)
		}
		if got.images != 2 || got.uploads != 1 {
			t.Fatalf("images=%d uploads=%d, want 2 and 1\n%s", got.images, got.uploads, got.output)
		}
		if !strings.Contains(got.output, "Error: 1 image processing failure(s)") {
			t.Fatalf("output missing failure summary:\n%s", got.output)
		}
	})

	t.Run("success sets cache-control", func(t *testing.T) {
		got := runBatchFixture(t, "success")
		if got.exitCode != 0 {
			t.Fatalf("exit code = %d, want 0\n%s", got.exitCode, got.output)
		}
		if got.copies != 0 || got.deletes != 0 {
			t.Fatalf("copies=%d deletes=%d, want 0 and 0\n%s", got.copies, got.deletes, got.output)
		}
		assertWebPPut(t, got, info.ImageBatchDefaultCacheControl)
	})

	t.Run("cache-control override", func(t *testing.T) {
		const custom = "public, max-age=60"
		got := runBatchFixtureWith(t, "success", "", custom)
		if got.exitCode != 0 {
			t.Fatalf("exit code = %d, want 0\n%s", got.exitCode, got.output)
		}
		assertWebPPut(t, got, custom)
		if strings.Contains(got.puts[0].cacheControl, "immutable") {
			t.Fatalf("cache-control = %q, want no immutable", got.puts[0].cacheControl)
		}
	})

	t.Run("refetch overwrites existing", func(t *testing.T) {
		got := runBatchFixtureWith(t, "refetch", "-refetch-existing", "")
		if got.exitCode != 0 {
			t.Fatalf("exit code = %d, want 0\n%s", got.exitCode, got.output)
		}
		if got.images != 1 || got.uploads != 1 || got.copies != 0 || got.deletes != 0 {
			t.Fatalf("images=%d uploads=%d copies=%d deletes=%d, want 1, 1, 0, 0\n%s", got.images, got.uploads, got.copies, got.deletes, got.output)
		}
		if strings.Contains(got.output, "Skipping existing file:") {
			t.Fatalf("refetch skipped an existing file:\n%s", got.output)
		}
		assertWebPPut(t, got, info.ImageBatchDefaultCacheControl)
	})

	t.Run("refetch failure does not upload", func(t *testing.T) {
		got := runBatchFixtureWith(t, "refetch-fail", "-refetch-existing", "")
		if got.exitCode == 0 {
			t.Fatalf("exit code = 0, want non-zero\n%s", got.output)
		}
		if got.images != 1 || got.uploads != 0 || got.copies != 0 || got.deletes != 0 {
			t.Fatalf("images=%d uploads=%d copies=%d deletes=%d, want 1, 0, 0, 0\n%s", got.images, got.uploads, got.copies, got.deletes, got.output)
		}
		if !strings.Contains(got.output, "Error: 1 image processing failure(s)") {
			t.Fatalf("output missing failure summary:\n%s", got.output)
		}
	})

	t.Run("refetch continues after failure without touching the failed object", func(t *testing.T) {
		got := runBatchFixtureWith(t, "refetch-mixed", "-refetch-existing", "")
		if got.exitCode == 0 {
			t.Fatalf("exit code = 0, want non-zero\n%s", got.output)
		}
		if got.images != 2 || got.uploads != 1 || got.deletes != 0 {
			t.Fatalf("images=%d uploads=%d deletes=%d, want 2, 1, 0\n%s", got.images, got.uploads, got.deletes, got.output)
		}
		if len(got.puts) != 1 || !strings.Contains(got.puts[0].path, "ok.webp") {
			t.Fatalf("puts = %+v, want only ok.webp", got.puts)
		}
		if strings.Contains(got.puts[0].path, "missing.webp") {
			t.Fatalf("failed jacket was uploaded: %+v", got.puts)
		}
	})

	t.Run("refetch dry-run prints counts without fetching images", func(t *testing.T) {
		got := runBatchFixtureWith(t, "refetch-dry-run", "-refetch-existing -dry-run", "")
		if got.exitCode != 0 {
			t.Fatalf("exit code = %d, want 0\n%s", got.exitCode, got.output)
		}
		if got.images != 0 || got.uploads != 0 || got.copies != 0 || got.deletes != 0 {
			t.Fatalf("images=%d uploads=%d copies=%d deletes=%d, want no requests that write or download images\n%s", got.images, got.uploads, got.copies, got.deletes, got.output)
		}
		if !strings.Contains(got.output, `dry-run: refetch-existing: 2 song(s) would be uploaded (1 overwrite existing, 1 new), 0 skipped`) {
			t.Fatalf("output missing refetch dry-run summary:\n%s", got.output)
		}
		if !strings.Contains(got.output, "overwrite missing.webp") || !strings.Contains(got.output, "new fresh.webp") {
			t.Fatalf("output missing dry-run targets:\n%s", got.output)
		}
	})

	t.Run("default dry-run still skips existing", func(t *testing.T) {
		got := runBatchFixtureWith(t, "dry-run", "-dry-run", "")
		if got.exitCode != 0 {
			t.Fatalf("exit code = %d, want 0\n%s", got.exitCode, got.output)
		}
		if got.images != 0 || got.uploads != 0 || got.copies != 0 {
			t.Fatalf("images=%d uploads=%d copies=%d, want no image fetch or upload\n%s", got.images, got.uploads, got.copies, got.output)
		}
		if !strings.Contains(got.output, `dry-run: upload-missing: 1 song(s) would be uploaded (0 overwrite existing, 1 new), 1 skipped`) {
			t.Fatalf("output missing default dry-run summary:\n%s", got.output)
		}
	})

	t.Run("backfill dry-run lists keys without copying", func(t *testing.T) {
		got := runBatchFixtureWith(t, "backfill-dry-run", "-backfill-cache-control -dry-run", "")
		if got.exitCode != 0 {
			t.Fatalf("exit code = %d, want 0\n%s", got.exitCode, got.output)
		}
		if got.songRequests != 0 || got.images != 0 || got.uploads != 0 || got.copies != 0 || got.deletes != 0 {
			t.Fatalf("songRequests=%d images=%d uploads=%d copies=%d deletes=%d, want no song fetch and no writes\n%s", got.songRequests, got.images, got.uploads, got.copies, got.deletes, got.output)
		}
		if !strings.Contains(got.output, `backfill cache-control: 2 object(s), bucket=fixture-bucket, prefix="jackets/", cache-control="public, max-age=2592000"`) {
			t.Fatalf("output missing backfill summary:\n%s", got.output)
		}
		if !strings.Contains(got.output, "jackets/a.webp") || !strings.Contains(got.output, "jackets/b.webp") {
			t.Fatalf("output missing target keys:\n%s", got.output)
		}
		if strings.Contains(got.output, "note.txt") || strings.Contains(got.output, "other/c.webp") {
			t.Fatalf("output included keys outside the webp prefix set:\n%s", got.output)
		}
		if !strings.Contains(got.output, "dry-run: metadata was not updated") {
			t.Fatalf("output missing dry-run notice:\n%s", got.output)
		}
	})

	t.Run("backfill replaces metadata", func(t *testing.T) {
		got := runBatchFixtureWith(t, "backfill", "-backfill-cache-control", "")
		if got.exitCode != 0 {
			t.Fatalf("exit code = %d, want 0\n%s", got.exitCode, got.output)
		}
		if got.songRequests != 0 || got.uploads != 0 || got.copies != 2 || got.deletes != 0 {
			t.Fatalf("songRequests=%d uploads=%d copies=%d deletes=%d, want 0, 0, 2, 0\n%s", got.songRequests, got.uploads, got.copies, got.deletes, got.output)
		}
		if len(got.puts) != 2 {
			t.Fatalf("puts = %+v, want 2 copies", got.puts)
		}
		for _, put := range got.puts {
			if put.metadataDirective != "REPLACE" || put.contentType != webpContentType || put.cacheControl != info.ImageBatchDefaultCacheControl {
				t.Fatalf("copy headers = %+v", put)
			}
			if put.copySource != "fixture-bucket/jackets/a.webp" && put.copySource != "fixture-bucket/jackets/b.webp" {
				t.Fatalf("copy source = %q", put.copySource)
			}
			if strings.Contains(put.cacheControl, "immutable") {
				t.Fatalf("cache-control = %q", put.cacheControl)
			}
		}
	})

	t.Run("backfill reports copy failures", func(t *testing.T) {
		got := runBatchFixtureWith(t, "backfill-fail", "-backfill-cache-control", "")
		if got.exitCode == 0 {
			t.Fatalf("exit code = 0, want non-zero\n%s", got.output)
		}
		if got.copies != 2 {
			t.Fatalf("copies = %d, want 2 (the remaining object is still updated)\n%s", got.copies, got.output)
		}
		if !strings.Contains(got.output, "Error updating metadata for jackets/a.webp") {
			t.Fatalf("output missing per-object error:\n%s", got.output)
		}
		if !strings.Contains(got.output, "Error backfilling cache-control: 1 object(s) failed cache-control backfill") {
			t.Fatalf("output missing backfill summary:\n%s", got.output)
		}
	})

	t.Run("conflicting flags do not touch R2", func(t *testing.T) {
		got := runBatchFixtureWith(t, "success", "-backfill-cache-control -refetch-existing", "")
		if got.exitCode == 0 {
			t.Fatalf("exit code = 0, want non-zero\n%s", got.output)
		}
		if got.r2Requests != 0 || got.songRequests != 0 || got.images != 0 {
			t.Fatalf("r2Requests=%d songRequests=%d images=%d, want no outbound calls\n%s", got.r2Requests, got.songRequests, got.images, got.output)
		}
		if !strings.Contains(got.output, "-backfill-cache-control and -refetch-existing cannot be used together") {
			t.Fatalf("output missing conflict error:\n%s", got.output)
		}
	})

	t.Run("missing config does not touch R2", func(t *testing.T) {
		got := runBatchFixtureWith(t, "missing-config", "", "")

		assert.NotZero(t, got.exitCode, got.output)
		assert.Zero(t, got.r2Requests, got.output)
		assert.Zero(t, got.songRequests, got.output)
		assert.Zero(t, got.images, got.output)
		assert.Contains(t, got.output, "missing env: IMAGE_BASE_URL, R2_SECRET_KEY")
	})

	t.Run("song load failure does not touch R2", func(t *testing.T) {
		got := runBatchFixtureWith(t, "load-fail", "", "")

		assert.NotZero(t, got.exitCode, got.output)
		assert.Zero(t, got.r2Requests, got.output)
		assert.Zero(t, got.images, got.output)
		assert.Contains(t, got.output, "Error loading songs: fixture: db unavailable")
	})
}

func assertWebPPut(t *testing.T, got batchFixtureResult, cacheControl string) {
	t.Helper()
	if len(got.puts) != 1 {
		t.Fatalf("puts = %+v, want 1 upload", got.puts)
	}
	put := got.puts[0]
	if put.copySource != "" {
		t.Fatalf("upload was a copy: %+v", put)
	}
	if put.contentType != webpContentType || put.cacheControl != cacheControl {
		t.Fatalf("put = %+v, want content-type %s and cache-control %s", put, webpContentType, cacheControl)
	}
}

type recordedPut struct {
	path              string
	cacheControl      string
	contentType       string
	copySource        string
	metadataDirective string
}

type batchFixtureResult struct {
	exitCode     int
	output       string
	images       int32
	uploads      int32
	copies       int32
	deletes      int32
	songRequests int
	r2Requests   int32
	puts         []recordedPut
}

func runBatchFixture(t *testing.T, mode string) batchFixtureResult {
	t.Helper()
	return runBatchFixtureWith(t, mode, "", "")
}

func runBatchFixtureWith(t *testing.T, mode, args, cacheControl string) batchFixtureResult {
	t.Helper()

	var imageRequests atomic.Int32
	var uploadRequests atomic.Int32
	var copyRequests atomic.Int32
	var deleteRequests atomic.Int32
	var r2Requests atomic.Int32
	var unexpectedMu sync.Mutex
	var unexpected []string
	var putsMu sync.Mutex
	var puts []recordedPut
	noteUnexpected := func(r *http.Request) {
		unexpectedMu.Lock()
		unexpected = append(unexpected, r.Method+" "+r.URL.RequestURI())
		unexpectedMu.Unlock()
	}

	images := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/images/") && strings.HasSuffix(r.URL.Path, ".jpg") {
			imageRequests.Add(1)
			if fixtureServesJPEG(mode, r.URL.Path) {
				w.Header().Set("Content-Type", "image/jpeg")
				if err := jpeg.Encode(w, image.NewRGBA(image.Rect(0, 0, 2, 2)), nil); err != nil {
					t.Errorf("encode jpeg: %v", err)
				}
				return
			}
			http.Error(w, "fixture: jacket missing", http.StatusNotFound)
			return
		}
		noteUnexpected(r)
		http.Error(w, "unexpected fixture path", http.StatusNotFound)
	}))
	t.Cleanup(images.Close)

	r2 := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r2Requests.Add(1)
		if r.Method == http.MethodDelete {
			deleteRequests.Add(1)
			noteUnexpected(r)
			http.Error(w, "unexpected delete", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/xml")
		switch {
		case r.Method == http.MethodGet && r.URL.Query().Has("location"):
			fmt.Fprint(w, `<LocationConstraint xmlns="http://s3.amazonaws.com/doc/2006-03-01/">us-east-1</LocationConstraint>`)
		case r.Method == http.MethodGet && r.URL.Query().Get("list-type") == "2":
			writeFixtureList(w, r.URL.Query().Get("prefix"), fixtureObjectKeys(mode))
		case r.Method == http.MethodPut:
			put := recordedPut{
				path:              r.URL.Path,
				cacheControl:      r.Header.Get("Cache-Control"),
				contentType:       r.Header.Get("Content-Type"),
				copySource:        r.Header.Get("x-amz-copy-source"),
				metadataDirective: r.Header.Get("x-amz-metadata-directive"),
			}
			putsMu.Lock()
			puts = append(puts, put)
			putsMu.Unlock()
			if put.copySource != "" {
				copyRequests.Add(1)
				if mode == "backfill-fail" && strings.Contains(put.copySource, "jackets/a.webp") {
					w.WriteHeader(http.StatusForbidden)
					fmt.Fprint(w, `<Error><Code>AccessDenied</Code><Message>fixture: metadata update denied</Message><Resource>/fixture-bucket/jackets/a.webp</Resource><RequestId>fixture-request</RequestId></Error>`)
					return
				}
				fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?><CopyObjectResult><ETag>&quot;fixture-etag&quot;</ETag><LastModified>2026-01-01T00:00:00.000Z</LastModified></CopyObjectResult>`)
				return
			}
			uploadRequests.Add(1)
			if mode == "upload-fail" {
				w.WriteHeader(http.StatusForbidden)
				fmt.Fprint(w, `<Error><Code>AccessDenied</Code><Message>fixture: R2 upload denied</Message><Resource>/fixture-bucket/missing.webp</Resource><RequestId>fixture-request</RequestId></Error>`)
				return
			}
			w.Header().Set("ETag", `"fixture-etag"`)
			w.WriteHeader(http.StatusOK)
		default:
			noteUnexpected(r)
			http.Error(w, "unexpected fixture R2 request", http.StatusBadRequest)
		}
	}))
	t.Cleanup(r2.Close)

	tmp := t.TempDir()
	certFile := filepath.Join(tmp, "fixture.pem")
	if err := os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: r2.Certificate().Raw}), 0o600); err != nil {
		t.Fatalf("write fixture cert: %v", err)
	}

	prefix := ""
	if strings.HasPrefix(mode, "backfill") {
		prefix = "jackets/"
	}
	set := []string{
		"IMAGE_BATCH_EXIT_TEST=1",
		"IMAGE_BATCH_ARGS=" + args,
		"IMAGE_BATCH_FIXTURE_MODE=" + mode,
		"IMAGE_BASE_URL=" + images.URL + "/images/",
		"R2_ENDPOINT=" + strings.TrimPrefix(r2.URL, "https://"),
		"R2_BUCKET=fixture-bucket",
		"R2_PREFIX=" + prefix,
		"R2_ACCESS_KEY=fixture-access",
		"R2_SECRET_KEY=fixture-secret",
		"SSL_CERT_FILE=" + certFile,
	}
	if cacheControl != "" {
		set = append(set, "R2_CACHE_CONTROL="+cacheControl)
	}
	if mode == "missing-config" {
		set = commandEnv(set, []string{"IMAGE_BASE_URL", "R2_SECRET_KEY"}, nil)
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestBatchExitCode$")
	cmd.Dir = tmp
	// 開発機の環境変数が混ざらないよう、画像バッチの変数は set で渡したものだけにする。
	cmd.Env = commandEnv(os.Environ(), []string{
		info.ImageBatchEnvImageBaseURL,
		info.ImageBatchEnvR2Endpoint,
		info.ImageBatchEnvR2Bucket,
		info.ImageBatchEnvR2Prefix,
		info.ImageBatchEnvR2AccessKey,
		info.ImageBatchEnvR2SecretKey,
		info.ImageBatchEnvR2CacheControl,
	}, set)
	output, err := cmd.CombinedOutput()
	exitCode := 0
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("run batch: %v\n%s", err, output)
		}
		exitCode = exitErr.ExitCode()
	}

	unexpectedMu.Lock()
	extra := strings.Join(unexpected, "\n")
	unexpectedMu.Unlock()
	if extra != "" {
		output = append(output, []byte("\nunexpected requests:\n"+extra+"\n")...)
	}
	putsMu.Lock()
	recorded := append([]recordedPut(nil), puts...)
	putsMu.Unlock()

	return batchFixtureResult{
		exitCode:     exitCode,
		output:       string(output),
		images:       imageRequests.Load(),
		uploads:      uploadRequests.Load(),
		copies:       copyRequests.Load(),
		deletes:      deleteRequests.Load(),
		songRequests: strings.Count(string(output), fixtureSongsLoaded),
		r2Requests:   r2Requests.Load(),
		puts:         recorded,
	}
}

// fixtureSongsLoaded はテスト用の楽曲を読み込んだときに子プロセスが出力する目印。
const fixtureSongsLoaded = "fixture: songs loaded"

func fixtureSongs(mode string) []SongImage {
	switch mode {
	case "mixed", "refetch-mixed":
		return []SongImage{{Title: "Local failing jacket", Jacket: "missing"}, {Title: "Local ok jacket", Jacket: "ok"}}
	case "refetch-dry-run", "dry-run":
		return []SongImage{{Title: "Local existing jacket", Jacket: "missing"}, {Title: "Local new jacket", Jacket: "fresh"}}
	default:
		return []SongImage{{Title: "Local failing jacket", Jacket: "missing"}}
	}
}

func fixtureServesJPEG(mode, path string) bool {
	switch mode {
	case "upload-fail", "success", "refetch":
		return true
	case "mixed", "refetch-mixed":
		return path == "/images/ok.jpg"
	default:
		return false
	}
}

func fixtureObjectKeys(mode string) []string {
	switch mode {
	case "skip", "refetch", "refetch-fail", "refetch-mixed", "refetch-dry-run", "dry-run":
		return []string{"missing.webp"}
	case "backfill", "backfill-dry-run", "backfill-fail":
		return []string{"jackets/a.webp", "jackets/b.webp", "jackets/note.txt", "other/c.webp"}
	default:
		return nil
	}
}

func writeFixtureList(w http.ResponseWriter, prefix string, keys []string) {
	var body strings.Builder
	matched := 0
	for _, key := range keys {
		if !strings.HasPrefix(key, prefix) {
			continue
		}
		matched++
		fmt.Fprintf(&body, "<Contents><Key>%s</Key><Size>1</Size></Contents>", key)
	}
	fmt.Fprintf(w, `<ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Name>fixture-bucket</Name><Prefix>%s</Prefix><KeyCount>%d</KeyCount><MaxKeys>1000</MaxKeys><IsTruncated>false</IsTruncated>%s</ListBucketResult>`, prefix, matched, body.String())
}

func commandEnv(inherited, drop, set []string) []string {
	skip := make(map[string]bool, len(drop)+len(set))
	for _, name := range drop {
		skip[name] = true
	}
	for _, kv := range set {
		name, _, _ := strings.Cut(kv, "=")
		skip[name] = true
	}
	out := make([]string, 0, len(inherited)+len(set))
	for _, kv := range inherited {
		name, _, _ := strings.Cut(kv, "=")
		if skip[name] {
			continue
		}
		out = append(out, kv)
	}
	return append(out, set...)
}

func TestLimitDefaults(t *testing.T) {
	if httpTimeout != 30*time.Second {
		t.Fatalf("httpTimeout = %s, want 30s", httpTimeout)
	}
	if httpClient.Timeout != httpTimeout {
		t.Fatalf("httpClient.Timeout = %s, want %s", httpClient.Timeout, httpTimeout)
	}
	if maxResponseBytes != 10<<20 {
		t.Fatalf("maxResponseBytes = %d, want %d", maxResponseBytes, 10<<20)
	}
	if maxImageDimension != 10000 {
		t.Fatalf("maxImageDimension = %d, want 10000", maxImageDimension)
	}
	if maxImagePixels != 25_000_000 {
		t.Fatalf("maxImagePixels = %d, want 25000000", maxImagePixels)
	}
	if maxConcurrentJobs != 4 {
		t.Fatalf("maxConcurrentJobs = %d, want 4", maxConcurrentJobs)
	}
	if info.ImageBatchDefaultCacheControl != "public, max-age=2592000" {
		t.Fatalf("ImageBatchDefaultCacheControl = %q, want public, max-age=2592000", info.ImageBatchDefaultCacheControl)
	}
	if strings.Contains(info.ImageBatchDefaultCacheControl, "immutable") {
		t.Fatalf("ImageBatchDefaultCacheControl = %q, want no immutable", info.ImageBatchDefaultCacheControl)
	}
}

func TestWebpPutOptions(t *testing.T) {
	opts := webpPutOptions(config.ImageBatchConfig{R2CacheControl: "public, max-age=60"})
	if opts.ContentType != webpContentType || opts.CacheControl != "public, max-age=60" {
		t.Fatalf("webpPutOptions = %+v", opts)
	}
}

func TestPlanJackets(t *testing.T) {
	songs := []SongImage{{Title: "a", Jacket: "a"}, {Title: "b", Jacket: "b"}, {Title: "c", Jacket: "c"}}
	existing := map[string]bool{"pfx/a.webp": true, "pfx/c.webp": true}

	upload, skipped := planJackets(songs, existing, "pfx/", false)
	if skipped != 2 || len(upload) != 1 || upload[0].Jacket != "b" {
		t.Fatalf("default plan upload=%+v skipped=%d", upload, skipped)
	}

	upload, skipped = planJackets(songs, existing, "pfx/", true)
	if skipped != 0 || len(upload) != 3 {
		t.Fatalf("refetch plan upload=%+v skipped=%d", upload, skipped)
	}
}

func TestParseRunOptions(t *testing.T) {
	opts, err := parseRunOptions(nil)
	if err != nil || opts != (runOptions{}) {
		t.Fatalf("default opts=%+v err=%v", opts, err)
	}

	opts, err = parseRunOptions([]string{"-refetch-existing", "-dry-run"})
	if err != nil || !opts.refetchExisting || !opts.dryRun || opts.backfillCacheControl {
		t.Fatalf("refetch opts=%+v err=%v", opts, err)
	}

	opts, err = parseRunOptions([]string{"-backfill-cache-control"})
	if err != nil || !opts.backfillCacheControl || opts.refetchExisting || opts.dryRun {
		t.Fatalf("backfill opts=%+v err=%v", opts, err)
	}

	if _, err := parseRunOptions([]string{"-backfill-cache-control", "-refetch-existing"}); err == nil {
		t.Fatal("conflicting flags error = nil")
	}
	if _, err := parseRunOptions([]string{"positional"}); err == nil {
		t.Fatal("positional argument error = nil")
	}
	if _, err := parseRunOptions([]string{"-unknown"}); err == nil {
		t.Fatal("unknown flag error = nil")
	}
}

func TestSlowResponsesFailFast(t *testing.T) {
	client := &http.Client{Timeout: 300 * time.Millisecond}
	tests := []struct {
		name string
		call func(url string) error
	}{
		{
			name: "jpeg",
			call: func(url string) error {
				_, err := fetchJPEG(context.Background(), client, url)
				return err
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newSlowServer(t, 5*time.Second)
			start := time.Now()
			err := tt.call(server.URL)
			elapsed := time.Since(start)
			if err == nil {
				t.Fatal("error = nil, want a timeout")
			}
			if errors.Is(err, errResponseTooLarge) || errors.Is(err, errImageTooLarge) {
				t.Fatalf("error = %v, want a timeout rather than a size error", err)
			}
			if elapsed > 2*time.Second {
				t.Fatalf("took %s, want under 2s", elapsed)
			}
		})
	}
}

func TestOversizedResponsesAreRejected(t *testing.T) {
	t.Run("jpeg", func(t *testing.T) {
		server := newOversizedServer(t)
		start := time.Now()
		img, err := fetchJPEG(context.Background(), httpClient, server.URL)
		elapsed := time.Since(start)
		if !errors.Is(err, errResponseTooLarge) {
			t.Fatalf("fetchJPEG() error = %v, want errResponseTooLarge", err)
		}
		if img != nil {
			t.Fatal("fetchJPEG() returned an image for an oversized body")
		}
		if elapsed > 3*time.Second {
			t.Fatalf("fetchJPEG() took %s, want under 3s", elapsed)
		}
	})
}

func TestFetchJPEGRejectsOversizedDimensions(t *testing.T) {
	tests := []struct {
		name   string
		width  int
		height int
	}{
		{name: "absurd width", width: maxImageDimension + 1, height: 1},
		{name: "absurd height", width: 1, height: maxImageDimension + 1},
		{name: "too many pixels", width: 5000, height: 5001},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			payload := jpegWithDimensions(t, tt.width, tt.height)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "image/jpeg")
				_, _ = w.Write(payload)
			}))
			t.Cleanup(server.Close)

			start := time.Now()
			img, err := fetchJPEG(context.Background(), httpClient, server.URL)
			elapsed := time.Since(start)
			if !errors.Is(err, errImageTooLarge) {
				t.Fatalf("fetchJPEG() error = %v, want errImageTooLarge", err)
			}
			if img != nil {
				t.Fatal("fetchJPEG() returned an image for oversized dimensions")
			}
			if elapsed > 2*time.Second {
				t.Fatalf("fetchJPEG() took %s, want under 2s", elapsed)
			}
		})
	}
}

func TestFetchJPEGAcceptsSmallImage(t *testing.T) {
	payload := smallJPEG(t, 2, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(payload)
	}))
	t.Cleanup(server.Close)

	img, err := fetchJPEG(context.Background(), httpClient, server.URL)
	if err != nil {
		t.Fatalf("fetchJPEG() error = %v", err)
	}
	bounds := img.Bounds()
	if bounds.Dx() != 2 || bounds.Dy() != 2 {
		t.Fatalf("bounds = %v, want 2x2", bounds)
	}
}

func TestValidateImageDimensionsBoundaries(t *testing.T) {
	if err := validateImageDimensions(maxImageDimension, 1); err != nil {
		t.Fatalf("max edge: %v", err)
	}
	if err := validateImageDimensions(5000, 5000); err != nil {
		t.Fatalf("pixel limit boundary: %v", err)
	}
	if err := validateImageDimensions(0, 1); !errors.Is(err, errImageTooLarge) {
		t.Fatalf("zero width error = %v", err)
	}
}

func TestRunImageJobsCapsConcurrency(t *testing.T) {
	imageJobInterval = 0
	t.Cleanup(func() { imageJobInterval = time.Second })

	const jobs = 8
	songs := make([]SongImage, jobs)

	var mu sync.Mutex
	running := 0
	peak := 0
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once

	done := make(chan struct{})
	go func() {
		runImageJobs(context.Background(), songs, func(context.Context, SongImage) error {
			mu.Lock()
			running++
			if running > peak {
				peak = running
			}
			if running == maxConcurrentJobs {
				once.Do(func() { close(started) })
			}
			mu.Unlock()

			<-release

			mu.Lock()
			running--
			mu.Unlock()
			return nil
		})
		close(done)
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the worker cap to fill")
	}

	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	gotRunning := running
	gotPeak := peak
	mu.Unlock()
	if gotRunning != maxConcurrentJobs {
		t.Fatalf("running = %d, want %d", gotRunning, maxConcurrentJobs)
	}
	if gotPeak > maxConcurrentJobs {
		t.Fatalf("peak concurrency = %d, want <= %d", gotPeak, maxConcurrentJobs)
	}

	close(release)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("workers did not finish")
	}
	mu.Lock()
	defer mu.Unlock()
	if peak > maxConcurrentJobs {
		t.Fatalf("peak concurrency = %d, want <= %d", peak, maxConcurrentJobs)
	}
}

func newSlowServer(t *testing.T, delay time.Duration) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-r.Context().Done():
		case <-timer.C:
			_, _ = w.Write([]byte(`{"songs":[]}`))
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func newOversizedServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, 32*1024)
		remaining := int64(maxResponseBytes) + 1
		for remaining > 0 {
			n := int64(len(buf))
			if n > remaining {
				n = remaining
			}
			written, err := w.Write(buf[:n])
			remaining -= int64(written)
			if err != nil {
				return
			}
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}
		<-r.Context().Done()
	}))
	t.Cleanup(server.Close)
	return server
}

// jpegWithDimensions builds a JFIF header DecodeConfig accepts without allocating pixels.
func jpegWithDimensions(t *testing.T, width, height int) []byte {
	t.Helper()
	if width < 0 || width > 65535 || height < 0 || height > 65535 {
		t.Fatalf("dimensions %dx%d do not fit in a JPEG SOF", width, height)
	}
	return []byte{
		0xff, 0xd8,
		0xff, 0xe0,
		0x00, 0x10,
		'J', 'F', 'I', 'F', 0x00,
		0x01, 0x01,
		0x00,
		0x00, 0x01,
		0x00, 0x01,
		0x00, 0x00,
		0xff, 0xc0,
		0x00, 0x11,
		0x08,
		byte(height >> 8), byte(height),
		byte(width >> 8), byte(width),
		0x03,
		0x01, 0x11, 0x00,
		0x02, 0x11, 0x01,
		0x03, 0x11, 0x01,
	}
}

func smallJPEG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatalf("jpeg.Encode: %v", err)
	}
	return buf.Bytes()
}
