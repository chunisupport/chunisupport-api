package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/chunisupport/chunisupport-api/internal/config"
	"github.com/chunisupport/chunisupport-api/internal/infra/db"
	"github.com/chunisupport/chunisupport-api/internal/infra/logger"
	infrarepo "github.com/chunisupport/chunisupport-api/internal/infra/repository"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

// validateArgs は引数がないことを確認します。
// --dry-run などの未知の引数を無視すると、更新されないと誤認したままプレイヤーデータを書き換えるおそれがあるため、エラーにします。
func validateArgs(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("unexpected arguments: %v", args)
	}
	return nil
}

func run(args []string) int {
	if err := validateArgs(args); err != nil {
		slog.Error("引数が不正です", "error", err)
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg, err := config.LoadBatchConfig()
	if err != nil {
		slog.Error("設定の読み込みに失敗しました", "error", err)
		return 1
	}
	handler, err := logger.NewHandler(cfg.Logging)
	if err != nil {
		slog.Error("ロガーの初期化に失敗しました", "error", err)
		return 1
	}
	slog.SetDefault(slog.New(handler))
	defer handler.Close()
	database, err := db.ConnectWithRetry(ctx, cfg.Database.DbConfig)
	if err != nil {
		slog.Error("DB接続に失敗しました", "error", err)
		return 1
	}
	defer database.Close()
	// 管理画面と同じジョブとして記録し、実行履歴に CLI からの実行も残す
	jobUsecase := usecase.NewPlayerDataBatchJobUsecase(
		ctx,
		db.NewAdvisoryLockProvider(database),
		infrarepo.NewPlayerDataBatchJobRepository(database),
		usecase.NewPlayerDataRecalculationBatchUsecase(infrarepo.NewPlayerDataBatchRepository(database)),
	)
	acquired, err := jobUsecase.RunFromCLI(ctx)
	// 停止シグナルによる中断は処理済みのプレイヤーが確定しており次回に続きを再計算できるため、正常終了として扱う
	if ctx.Err() != nil {
		return 0
	}
	if err != nil {
		slog.Error("プレイヤーデータ再計算バッチに失敗しました", "error", err)
		return 1
	}
	if !acquired {
		slog.Info("別のプレイヤーデータ再計算バッチが実行中のためスキップします")
	}
	return 0
}
