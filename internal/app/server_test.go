package app

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/config"
	"github.com/chunisupport/chunisupport-api/internal/info"
	infra "github.com/chunisupport/chunisupport-api/internal/infra/repository"
	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/jmoiron/sqlx"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var testDataTransferHMACSecret = []byte("0123456789abcdef0123456789abcdef")

var testAppHMACSecret = []byte("fedcba9876543210fedcba9876543210")

type shutdownTestDB struct {
	closed atomic.Bool
}

func (db *shutdownTestDB) Close() error {
	db.closed.Store(true)
	return nil
}

// shutdownOrderBatchJobs は Wait に入った時点で DB が閉じられているかを記録します。
type shutdownOrderBatchJobs struct {
	db           *shutdownTestDB
	closedAtWait chan bool
}

func (s *shutdownOrderBatchJobs) Wait() {
	s.closedAtWait <- s.db.closed.Load()
}

// newUnopenedDatabase はネットワーク接続を確立せずに MySQL の接続ハンドルを作ります。
func newUnopenedDatabase(t *testing.T) *sqlx.DB {
	t.Helper()
	db, err := sqlx.Open("mysql", "")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	return db
}

// blockingBatchJobs は Wait の終了をテスト側のチャネルで制御するスタブです。
// 実時間の sleep を使わず、cancel 済みコンテキストとチャネルだけでタイムアウト到達を再現します。
type blockingBatchJobs struct {
	release chan struct{}
	exited  chan struct{}
}

func (b *blockingBatchJobs) Wait() {
	<-b.release
	close(b.exited)
}

func TestServerAddress(t *testing.T) {
	// Given: アプリケーションの待受ポート
	const port = 3000

	// When
	actual := serverAddress(port)

	// Then: ループバックIPv4のみで待ち受ける
	assert.Equal(t, "127.0.0.1:3000", actual)
}

func TestNewServer_メンテナンス状態を復元できなければ起動準備に失敗する(t *testing.T) {
	// Given
	database := newUnopenedDatabase(t)
	require.NoError(t, database.Close())

	// When
	server, err := NewServer(
		context.Background(),
		context.Background(),
		database,
		config.Config{DataTransferHMACSecret: testDataTransferHMACSecret, AppHMACSecret: testAppHMACSecret,
			CORS: config.CORS{
				AllowOrigins: []string{"https://example.com"},
			},
		},
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	// Then
	require.Error(t, err)
	assert.Nil(t, server)
	assert.Contains(t, err.Error(), "failed to initialize system maintenance state")
}

func TestNewServer_起動期限が切れていたらメンテナンス状態を読み込めない(t *testing.T) {
	// Given
	database := newUnopenedDatabase(t)
	lifetimeCtx := context.Background()
	startupCtx, cancel := context.WithDeadline(lifetimeCtx, time.Now().Add(-time.Second))
	defer cancel()

	// When
	server, err := NewServer(
		startupCtx,
		lifetimeCtx,
		database,
		config.Config{DataTransferHMACSecret: testDataTransferHMACSecret, AppHMACSecret: testAppHMACSecret,
			CORS: config.CORS{
				AllowOrigins: []string{"https://example.com"},
			},
		},
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	// Then
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Nil(t, server)
}

func TestServer_Start_待受開始前にキャンセルされたら起動しない(t *testing.T) {
	// Given
	startupCtx, cancel := context.WithCancel(context.Background())
	cancel()
	server := &Server{startDone: make(chan struct{})}

	// When
	err := server.Start(startupCtx)

	// Then
	assert.ErrorIs(t, err, context.Canceled)
	select {
	case <-server.startDone:
	default:
		assert.Fail(t, "Shutdown が待機する開始処理の終了が通知されていません")
	}
}

func TestNewRouter_永続化済みメンテナンス状態を全体へ適用する(t *testing.T) {
	// Given
	database := mysqltest.NewDatabase(t, "")
	_, err := database.Exec(
		`UPDATE system_maintenance SET enabled = ?, comment = ?, updated_at = ? WHERE id = 1`,
		true,
		"データ更新中です",
		time.Date(2026, time.July, 26, 3, 30, 0, 0, time.UTC),
	)
	require.NoError(t, err)
	cfg := config.Config{DataTransferHMACSecret: testDataTransferHMACSecret, AppHMACSecret: testAppHMACSecret,
		Location: time.FixedZone("JST", 9*60*60),
		CORS: config.CORS{
			AllowOrigins: []string{"https://example.com"},
		},
	}
	var accessLog bytes.Buffer
	router, err := NewRouter(
		context.Background(),
		database,
		cfg,
		nil,
		nil,
		tokenVerifierWithRecentSignIn{},
		nil,
		nil,
		&accessLog,
	)
	require.NoError(t, err)

	tests := []struct {
		name       string
		path       string
		wantStatus int
		wantCode   string
		wantBody   string
	}{
		{name: "ヘルスチェックは維持する", path: "/healthz", wantStatus: http.StatusNoContent},
		{
			name:       "状態確認は設定タイムゾーンで公開する",
			path:       "/internal/system/status",
			wantStatus: http.StatusOK,
			wantBody:   `"updated_at":"2026-07-26T12:30:00+09:00"`,
		},
		{name: "ルートは遮断する", path: "/", wantStatus: http.StatusServiceUnavailable, wantCode: `"code":"maintenance_mode"`},
		{name: "バージョンAPIは遮断する", path: "/version", wantStatus: http.StatusServiceUnavailable, wantCode: `"code":"maintenance_mode"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, tt.path, nil)
			rec := httptest.NewRecorder()

			// When
			router.ServeHTTP(rec, req)

			// Then
			require.Equal(t, tt.wantStatus, rec.Code)
			if tt.wantCode != "" {
				assert.Contains(t, rec.Body.String(), tt.wantCode)
				assert.Equal(t, "60", rec.Header().Get(echo.HeaderRetryAfter))
			}
			if tt.wantBody != "" {
				assert.Contains(t, rec.Body.String(), tt.wantBody)
			}
		})
	}

	assert.Contains(t, accessLog.String(), "uri=/")
	assert.Contains(t, accessLog.String(), "status=503")
}

func TestServerShutdown_バッチ終了後にDBを閉じてキャンセルを通知する(t *testing.T) {
	// Given: 実ネットリスンを使わない直接構築のサーバーとDB のクローズを記録するスタブ
	database := &shutdownTestDB{}
	cancelNotified := make(chan struct{}, 1)
	closedAtWait := make(chan bool, 1)
	server := &Server{
		db: database,
		cancelBatchJobs: func() {
			cancelNotified <- struct{}{}
		},
		batchJobs: []backgroundBatchJobs{
			&shutdownOrderBatchJobs{db: database, closedAtWait: closedAtWait},
		},
	}

	// When: 正常コンテキストで停止する
	err := server.Shutdown(context.Background())

	// Then: エラーなく停止する
	require.NoError(t, err)
	// Then: Wait 実行時点では DB がまだ利用可能だった（順序逆転があれば失敗する）
	require.Len(t, closedAtWait, 1)
	assert.False(t, <-closedAtWait)
	// Then: バッチのキャンセルが通知された（cancel 呼び出しの削除を検知する）
	select {
	case <-cancelNotified:
	default:
		assert.Fail(t, "バッチのキャンセルが通知されませんでした")
	}
	// Then: 終了後は DB が閉じられている
	assert.True(t, database.closed.Load())
}

func TestServerShutdown_バッチ待ちがctx期限で失敗してもDBを閉じる(t *testing.T) {
	// Given: 終了しないバッチとDB のクローズを記録するスタブ（実時間の待機は使わない）
	database := &shutdownTestDB{}
	release := make(chan struct{})
	exited := make(chan struct{})
	// Shutdown 前に失敗しても Wait を取り残さないため、解放だけを保証する。
	released := false
	defer func() {
		if !released {
			close(release)
		}
	}()
	cancelNotified := make(chan struct{}, 1)
	server := &Server{
		db: database,
		cancelBatchJobs: func() {
			cancelNotified <- struct{}{}
		},
		batchJobs: []backgroundBatchJobs{
			&blockingBatchJobs{release: release, exited: exited},
		},
	}
	// cancel 済みコンテキストで期限切れ到達を確定的に再現する。
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// When: 終了しないバッチを期限切れコンテキストで停止する
	err := server.Shutdown(ctx)
	released = true
	close(release)

	// Then: 原因を保持したまま期限切れを返す
	require.Error(t, err)
	assert.ErrorIs(t, err, context.Canceled)
	// Then: バッチのキャンセルが通知された（cancel 呼び出しの削除を検知する）
	select {
	case <-cancelNotified:
	default:
		assert.Fail(t, "バッチのキャンセルが通知されませんでした")
	}
	// Then: 期限切れでも DB は閉じられている
	assert.True(t, database.closed.Load())

	// When: 残ったバッチを解放してゴルーチンの終了を待つ（リーク防止）
	<-exited
}

func TestStartSongCatalogWatcher_コンテキスト終了で停止しWaitが戻る(t *testing.T) {
	// Given: クローズ済みの DB（初回構築は失敗する）
	database := newUnopenedDatabase(t)
	require.NoError(t, database.Close())
	ctx, cancel := context.WithCancel(context.Background())
	songCatalog := infra.NewSongCatalogProvider(database)
	watcher := startBackgroundWatcher(func() { songCatalog.Run(ctx, info.SongCatalogRevisionPollInterval) })

	// When: サーバー停止と同じくコンテキストを終了する
	cancel()
	done := make(chan struct{})
	go func() {
		watcher.Wait()
		close(done)
	}()

	// Then: 初回構築の失敗で止まらず、停止要求で終了する
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		assert.Fail(t, "楽曲カタログの世代確認が停止しませんでした")
	}
}
