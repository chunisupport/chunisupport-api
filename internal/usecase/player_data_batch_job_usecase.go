package usecase

import (
	"context"
	"errors"
	"log/slog"
	"time"
	"uuid"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/info"
)

var (
	// ErrPlayerDataBatchAlreadyRunning は別のプレイヤーデータ再計算バッチが実行中のため開始できないことを表します。
	ErrPlayerDataBatchAlreadyRunning = errors.New("player data batch is already running")
	// ErrInvalidPlayerDataBatchJobID はジョブIDの形式が不正であることを表します。
	ErrInvalidPlayerDataBatchJobID = errors.New("invalid player data batch job id")
	// ErrPlayerDataBatchUnavailable はサーバー停止処理中のため新しいジョブを受け付けられないことを表します。
	ErrPlayerDataBatchUnavailable = errors.New("player data batch is unavailable")
)

// PlayerDataBatchRunner はプレイヤーデータ再計算バッチ1回分を実行します。
type PlayerDataBatchRunner interface {
	Execute(ctx context.Context) (PlayerDataBatchResult, error)
}

// PlayerDataBatchJobUsecase はプレイヤーデータ再計算バッチの実行をジョブとして記録し、CLI と管理画面の両方から起動できるようにします。
// 楽曲の削除・復活などのマスタ変更を、日次の定期実行を待たずに反映できるようにするためのものです。
// ジョブのライフサイクル（ロック・記録・受付停止）は batchJobLifecycle に任せ、プレイヤーデータ再計算バッチ固有の実行内容だけを持ちます。
type PlayerDataBatchJobUsecase struct {
	*batchJobLifecycle[*entity.PlayerDataBatchJob, PlayerDataBatchResult]

	runner PlayerDataBatchRunner
}

// NewPlayerDataBatchJobUsecase は PlayerDataBatchJobUsecase を生成します。
// backgroundCtx は管理画面から起動したジョブの寿命で、サーバー停止時にキャンセルされるものを渡します。
func NewPlayerDataBatchJobUsecase(
	backgroundCtx context.Context,
	lockProvider repository.BatchLockProvider,
	jobRepo repository.PlayerDataBatchJobRepository,
	runner PlayerDataBatchRunner,
) *PlayerDataBatchJobUsecase {
	u := &PlayerDataBatchJobUsecase{runner: runner}
	u.batchJobLifecycle = newBatchJobLifecycle(backgroundCtx, lockProvider, jobRepo, batchJobSpec[*entity.PlayerDataBatchJob, PlayerDataBatchResult]{
		label:             "プレイヤーデータ再計算バッチ",
		lockName:          info.PlayerDataBatchLockName,
		historyLimit:      info.PlayerDataBatchJobHistoryLimit,
		finalizeTimeout:   info.PlayerDataBatchJobFinalizeTimeout,
		errAlreadyRunning: ErrPlayerDataBatchAlreadyRunning,
		errInvalidJobID:   ErrInvalidPlayerDataBatchJobID,
		errUnavailable:    ErrPlayerDataBatchUnavailable,
		logAttrs: func(job *entity.PlayerDataBatchJob) []any {
			return []any{"job_id", job.ID(), "trigger", job.Trigger()}
		},
		execute: u.execute,
		interruptOrphan: func(job *entity.PlayerDataBatchJob, finishedAt time.Time) error {
			return job.Interrupt("", finishedAt)
		},
		complete: func(job *entity.PlayerDataBatchJob, _ PlayerDataBatchResult, finishedAt time.Time) error {
			return job.Complete(finishedAt)
		},
		// キャンセルと同時に別のエラーで失敗した可能性もあるため、エラー内容を中断の理由として残す
		interrupt: func(job *entity.PlayerDataBatchJob, _ PlayerDataBatchResult, execErr error, finishedAt time.Time) error {
			return job.Interrupt(execErr.Error(), finishedAt)
		},
		fail: func(job *entity.PlayerDataBatchJob, _ PlayerDataBatchResult, execErr error, finishedAt time.Time) error {
			return job.Fail(execErr.Error(), finishedAt)
		},
		// 件数は成否にかかわらず execute で記録するため、ここでは所要時間だけを残す
		completedLogAttrs: func(job *entity.PlayerDataBatchJob, _ PlayerDataBatchResult, finishedAt time.Time) []any {
			return []any{"elapsed", finishedAt.Sub(job.StartedAt()).String()}
		},
	})
	return u
}

// RunFromCLI は CLI からプレイヤーデータ再計算バッチを同期実行します。
// 別のプレイヤーデータ再計算バッチが実行中の場合は実行せず acquired=false を返します。
func (u *PlayerDataBatchJobUsecase) RunFromCLI(ctx context.Context) (acquired bool, err error) {
	return u.runFromCLI(ctx, func(id uuid.UUID, startedAt time.Time) *entity.PlayerDataBatchJob {
		return entity.StartPlayerDataBatchJobFromCLI(id, startedAt)
	})
}

// StartFromAdmin は管理画面からの実行要求を受け付け、バックグラウンドでプレイヤーデータ再計算バッチを実行します。
// 全プレイヤーの再計算には時間がかかるため、ジョブを記録した時点で呼び出し元へ返し、結果は履歴から確認させます。
func (u *PlayerDataBatchJobUsecase) StartFromAdmin(ctx context.Context, requester entity.PlayerDataBatchJobRequester) (*entity.PlayerDataBatchJob, error) {
	return u.startFromAdmin(ctx,
		func(id uuid.UUID, startedAt time.Time) *entity.PlayerDataBatchJob {
			return entity.StartPlayerDataBatchJobFromAdmin(id, requester, startedAt)
		},
		// バックグラウンド処理がジョブを更新するため、呼び出し元には開始時点の複製を返す
		func(job *entity.PlayerDataBatchJob) *entity.PlayerDataBatchJob {
			started := *job
			return &started
		},
	)
}

// execute はプレイヤーデータ再計算バッチを実行します。
// 失敗や中断でも処理済みのプレイヤーは確定しているため、成否にかかわらず件数をログに残します。
func (u *PlayerDataBatchJobUsecase) execute(ctx context.Context, _ *entity.PlayerDataBatchJob, logger *slog.Logger) (PlayerDataBatchResult, error) {
	logger.Info("プレイヤーデータ再計算バッチを開始します")
	result, err := u.runner.Execute(ctx)
	logger.Info("プレイヤーデータ再計算バッチの処理件数",
		"started_at", result.StartedAt, "duration", time.Since(result.StartedAt).String(),
		"operational_date", result.OperationalDate.Format(time.DateOnly),
		"current_version", result.CurrentVersion, "master_fingerprint", result.MasterFingerprint.String(),
		"upper_bound_player_id", result.UpperBoundPlayerID,
		"processed", result.Processed, "success", result.Success, "current_preserved", result.CurrentPreserved,
		"current_broken_rebuilt", result.CurrentBrokenRebuilt, "legacy_rebuilt", result.LegacyRebuilt,
		"slots_unchanged", result.SlotsUnchanged,
		"conflict_skipped", result.ConflictSkipped,
		"deleted_skipped", result.DeletedSkipped, "failed", result.Failed,
		"last_player_id", result.LastPlayerID)
	return result, err
}
