package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/config"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/chunisupport/chunisupport-api/internal/infra/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/jmoiron/sqlx"
	"github.com/labstack/echo/v5"
)

// Server はアプリケーションサーバーを表します
type Server struct {
	echo            *echo.Echo
	startCtx        context.Context
	cancelStart     context.CancelFunc
	startDone       chan struct{}
	db              io.Closer
	cfg             config.Config
	cancelBatchJobs context.CancelFunc
	batchJobs       []backgroundBatchJobs
}

// NewServer は永続化済みの運用状態を読み込んでServerインスタンスを作成します。
// startupCtx は起動時の読み込みに、ctx は起動後のバックグラウンド処理に使います。
func NewServer(startupCtx, ctx context.Context, db *sqlx.DB, cfg config.Config, masterCache *masterdata.Cache, staticMasterCache *masterdata.StaticCache, firebaseTokenVerifier usecase.TokenVerifier, firebaseUserDeleter usecase.FirebaseUserDeleter, firebaseProviderFinder usecase.FirebaseProviderAccountFinder, echoLogWriter io.Writer) (*Server, error) {
	// 管理画面から起動したバッチを、停止シグナルに加えて Shutdown でもキャンセルできるようにします。
	routerCtx, cancelBatchJobs := context.WithCancel(ctx)
	router, batchJobs, songCatalog, scorePercentiles, err := newRouter(startupCtx, routerCtx, db, cfg, masterCache, staticMasterCache, firebaseTokenVerifier, firebaseUserDeleter, firebaseProviderFinder, echoLogWriter)
	if err != nil {
		cancelBatchJobs()
		return nil, err
	}
	if err := startupCtx.Err(); err != nil {
		cancelBatchJobs()
		return nil, err
	}
	// 楽曲カタログと上位%スナップショットを先行構築し、別プロセス（CLIのバッチ）による変更を定期的に取り込みます。
	// DBを閉じる前に停止を待つため、バッチと同じく停止時に待機する対象へ加えます。
	// 開始直後に初回構築を行い、失敗しても起動は止めず、参照時と次の周期で再試行します。
	batchJobs = append(batchJobs,
		startBackgroundWatcher(func() { songCatalog.Run(routerCtx, info.SongCatalogRevisionPollInterval) }),
		startBackgroundWatcher(func() { scorePercentiles.Run(routerCtx, info.ScorePercentileRevisionPollInterval) }),
	)

	startCtx, cancelStart := context.WithCancel(context.Background())
	return &Server{
		echo:            router,
		startCtx:        startCtx,
		cancelStart:     cancelStart,
		startDone:       make(chan struct{}),
		db:              db,
		cfg:             cfg,
		cancelBatchJobs: cancelBatchJobs,
		batchJobs:       batchJobs,
	}, nil
}

// Start は起動準備のキャンセルを確認してから HTTP の待受を開始します。
func (s *Server) Start(startupCtx context.Context) error {
	defer close(s.startDone)
	if err := startupCtx.Err(); err != nil {
		return err
	}

	address := serverAddress(s.cfg.AppPort)
	slog.Info("Starting server", "address", address)
	startConfig := newStartConfig(address, time.Duration(s.cfg.ShutdownTimeoutSeconds)*time.Second)
	if err := startConfig.Start(s.startCtx, s.echo); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("Failed to start server", "error", err)
		return err
	}

	return nil
}

// newStartConfig はEchoの起動設定を組み立てます。
// タイムアウトはBeforeServeFuncでhttp.Serverへ直接設定するため、Echoの既定値変更に左右されません。
func newStartConfig(address string, gracefulTimeout time.Duration) echo.StartConfig {
	return echo.StartConfig{
		Address:         address,
		GracefulTimeout: gracefulTimeout,
		BeforeServeFunc: func(s *http.Server) error {
			applyHTTPServerTimeouts(s)
			return nil
		},
	}
}

// applyHTTPServerTimeouts はHTTPサーバーのタイムアウト方針を適用します。
// Slowloris対策のReadHeaderTimeoutを短めにしつつ、通常リクエストの読み書きと待受接続の維持に必要な時間を確保します。
func applyHTTPServerTimeouts(s *http.Server) {
	s.ReadHeaderTimeout = info.HTTPReadHeaderTimeout
	s.ReadTimeout = info.HTTPReadTimeout
	s.WriteTimeout = info.HTTPWriteTimeout
	s.IdleTimeout = info.HTTPIdleTimeout
}

// serverAddress はNginxからのプロキシ接続だけを受け付けるループバック待受アドレスを返します。
func serverAddress(port int) string {
	return net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
}

// Shutdown はサーバーを正常に終了します
func (s *Server) Shutdown(ctx context.Context) error {
	var shutdownErrs []error

	if s.echo != nil {
		s.cancelStart()
		select {
		case <-s.startDone:
		case <-ctx.Done():
			slog.Error("Failed to shutdown echo server", "error", ctx.Err())
			shutdownErrs = append(shutdownErrs, ctx.Err())
		}
	}

	if len(s.batchJobs) > 0 {
		// ロールバックと中断の記録にDB接続が必要なため、バッチの終了を待ってから接続を閉じます。
		s.cancelBatchJobs()
		done := make(chan struct{})
		go func() {
			for _, jobs := range s.batchJobs {
				jobs.Wait()
			}
			close(done)
		}()
		select {
		case <-done:
		case <-ctx.Done():
			slog.Error("Failed to wait for batch jobs", "error", ctx.Err())
			shutdownErrs = append(shutdownErrs, ctx.Err())
		}
	}

	if s.db != nil {
		if err := s.db.Close(); err != nil {
			slog.Error("Failed to close database connection", "error", err)
			shutdownErrs = append(shutdownErrs, err)
		}
	}

	return errors.Join(shutdownErrs...)
}

// backgroundWatcher は別プロセスによる変更を定期的に取り込むバックグラウンド処理です。
type backgroundWatcher struct {
	done chan struct{}
}

// startBackgroundWatcher は run を別ゴルーチンで実行し、run が戻るまで Wait で待てるようにします。
// run には ctx が終了するまで世代確認を続ける処理を渡します。
func startBackgroundWatcher(run func()) *backgroundWatcher {
	watcher := &backgroundWatcher{done: make(chan struct{})}
	go func() {
		defer close(watcher.done)
		run()
	}()
	return watcher
}

// Wait は世代確認の停止を待ちます。
func (w *backgroundWatcher) Wait() {
	<-w.done
}
