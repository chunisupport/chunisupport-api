package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/maintenancecomment"
)

// SystemMaintenanceUsecase は現在状態の参照とADMINによる状態更新を扱います。
type SystemMaintenanceUsecase interface {
	MaintenanceStateProvider
	Update(
		ctx context.Context,
		actorUserID int,
		enabled bool,
		comment string,
	) (MaintenanceState, error)
	Schedule(
		ctx context.Context,
		actorUserID int,
		comment string,
		startAt time.Time,
	) (MaintenanceState, error)
	CancelSchedule(ctx context.Context, actorUserID int) (MaintenanceState, error)
}

type systemMaintenanceUsecase struct {
	repo          repository.SystemMaintenanceRepository
	clock         clock
	logger        *slog.Logger
	updateMu      sync.Mutex
	currentEntity *entity.SystemMaintenance
	currentState  atomic.Pointer[MaintenanceState]
}

// NewSystemMaintenanceUsecase はDBの永続状態を読み込み、読み取り用スナップショットを生成します。
// DBを正として起動するため、読み込みに失敗した場合は通常状態へフォールバックせずエラーを返します。
func NewSystemMaintenanceUsecase(
	ctx context.Context,
	repo repository.SystemMaintenanceRepository,
) (SystemMaintenanceUsecase, error) {
	return newSystemMaintenanceUsecase(ctx, repo, systemClock{}, slog.Default())
}

func newSystemMaintenanceUsecase(
	ctx context.Context,
	repo repository.SystemMaintenanceRepository,
	clock clock,
	logger *slog.Logger,
) (SystemMaintenanceUsecase, error) {
	if repo == nil {
		return nil, errors.Join(ErrInternalError, errors.New("system maintenance repository is nil"))
	}
	if clock == nil {
		return nil, errors.Join(ErrInternalError, errors.New("system maintenance clock is nil"))
	}
	if logger == nil {
		return nil, errors.Join(ErrInternalError, errors.New("system maintenance logger is nil"))
	}

	maintenance, err := repo.Find(ctx)
	if err != nil {
		return nil, fmt.Errorf("システムメンテナンス状態の読み込みに失敗しました: %w", err)
	}
	if maintenance == nil {
		return nil, errors.Join(ErrInternalError, errors.New("system maintenance repository returned nil entity"))
	}

	currentEntity := cloneSystemMaintenance(maintenance)
	currentState := maintenanceStateFromEntity(currentEntity)
	usecase := &systemMaintenanceUsecase{
		repo:          repo,
		clock:         clock,
		logger:        logger,
		currentEntity: currentEntity,
	}
	usecase.currentState.Store(&currentState)
	return usecase, nil
}

// Current はメモリ上の不変スナップショットを読み、現在時刻で予約の開始を判定して返します。
// 予約日時の到来をDBへ書き戻さずに判定するため、全リクエストで開始時刻が揃います。
//
// 予約日時を過ぎた予約は、更新と同じロックを取れた場合だけ開始済みとして確定し、確定した状態を公開し直します。
// 更新はロックを取ってから時刻を読むため、ここで一度メンテナンス中を返した後の取消や予約の置き換えは必ず拒否されます。
// 更新中でロックを取れない場合は待たずに開始前の状態を返します。ただし、読んだスナップショットが
// 既に差し替わっていれば（他の読み取りが開始を確定した場合を含む）読み直します。
// 差し替わっていなければ開始はまだ確定しておらず、実行中の更新は開始前と判定されたものなので、
// 開始前の状態を返しても、メンテナンス中から通常運用へ戻ることはありません。
func (u *systemMaintenanceUsecase) Current() MaintenanceState {
	for {
		snapshot := u.currentState.Load()
		if !snapshot.hasStartedScheduleAt(u.clock.Now()) {
			return *snapshot
		}
		if u.updateMu.TryLock() {
			return u.confirmStartedScheduleLocked()
		}
		if u.currentState.Load() == snapshot {
			return *snapshot
		}
	}
}

// confirmStartedScheduleLocked は予約日時を過ぎた予約を開始済みとして確定し、確定後の状態を返します。
// 呼び出し時に updateMu を保持している必要があり、戻る前に解放します。
func (u *systemMaintenanceUsecase) confirmStartedScheduleLocked() MaintenanceState {
	defer u.updateMu.Unlock()

	snapshot := u.currentState.Load()
	now := u.clock.Now()
	if !snapshot.hasStartedScheduleAt(now) {
		return *snapshot
	}
	started := snapshot.at(now)
	u.currentState.Store(&started)
	return started
}

// Update はメンテナンスを即時に開始・コメント更新・終了します。開始予約があれば取り消します。
func (u *systemMaintenanceUsecase) Update(
	ctx context.Context,
	actorUserID int,
	enabled bool,
	comment string,
) (MaintenanceState, error) {
	return u.apply(ctx, actorUserID, func(candidate *entity.SystemMaintenance, now time.Time) error {
		if enabled {
			return candidate.Enable(comment, actorUserID, now)
		}
		return candidate.Disable(actorUserID, now)
	})
}

// Schedule はメンテナンスの開始を予約します。開始前の既存の予約は置き換えます。
func (u *systemMaintenanceUsecase) Schedule(
	ctx context.Context,
	actorUserID int,
	comment string,
	startAt time.Time,
) (MaintenanceState, error) {
	// 保存後に読み直した値と公開中のスナップショットを一致させるため、DBのDATETIME(6)に揃えます。
	normalizedStartAt := startAt.UTC().Truncate(time.Microsecond)
	return u.apply(ctx, actorUserID, func(candidate *entity.SystemMaintenance, now time.Time) error {
		return candidate.Schedule(comment, normalizedStartAt, actorUserID, now)
	})
}

// CancelSchedule は開始前の予約だけを取り消します。
// 終了操作と異なり、予約日時を過ぎて開始済みのメンテナンスは終了させません。
// 開始前かはロック取得後の時刻で判定します。予約日時を過ぎた予約の開始もこのロック内で確定するため、
// 一度メンテナンス中として返した予約は取り消しません（Current を参照）。
func (u *systemMaintenanceUsecase) CancelSchedule(ctx context.Context, actorUserID int) (MaintenanceState, error) {
	return u.apply(ctx, actorUserID, func(candidate *entity.SystemMaintenance, now time.Time) error {
		return candidate.CancelSchedule(actorUserID, now)
	})
}

// apply は更新を直列化し、DB保存に成功した候補だけを新しいスナップショットとして公開します。
// 現在時刻はロック取得後に読むため、それまでに Current が開始を確定した予約は開始済みとして扱われます。
func (u *systemMaintenanceUsecase) apply(
	ctx context.Context,
	actorUserID int,
	change func(candidate *entity.SystemMaintenance, now time.Time) error,
) (MaintenanceState, error) {
	u.updateMu.Lock()
	defer u.updateMu.Unlock()

	candidate := cloneSystemMaintenance(u.currentEntity)
	// DBのDATETIME(6)と公開中のスナップショットを一致させるため、
	// 保存前にUTCのマイクロ秒精度へ揃えます。
	now := u.clock.Now().UTC().Truncate(time.Microsecond)
	if err := change(candidate, now); err != nil {
		return MaintenanceState{}, toMaintenanceUpdateError(err)
	}

	currentState := u.currentState.Load().at(now)
	candidateSnapshot := maintenanceStateFromEntity(candidate)
	candidateState := candidateSnapshot.at(now)
	if hasSamePublishedMaintenanceState(currentState, candidateState) {
		return currentState, nil
	}

	if err := u.repo.Save(ctx, candidate); err != nil {
		return MaintenanceState{}, err
	}

	u.currentEntity = cloneSystemMaintenance(candidate)
	u.currentState.Store(&candidateSnapshot)
	logArgs := []any{
		"actor_user_id",
		actorUserID,
		"enabled",
		candidateState.Enabled,
		"updated_at",
		candidateState.UpdatedAt,
	}
	if !candidateState.ScheduledStartAt.IsZero() {
		logArgs = append(logArgs, "scheduled_start_at", candidateState.ScheduledStartAt)
	}
	u.logger.InfoContext(ctx, "メンテナンス状態を更新しました", logArgs...)
	return candidateState, nil
}

// maintenanceStateFromEntity は永続状態をそのまま複製したスナップショットを返します。
// 予約の開始判定は参照時に MaintenanceState.at で行います。
func maintenanceStateFromEntity(maintenance *entity.SystemMaintenance) MaintenanceState {
	state := MaintenanceState{
		Enabled:   maintenance.Enabled,
		Comment:   maintenance.Comment.String(),
		UpdatedAt: maintenance.UpdatedAt,
	}
	if maintenance.ScheduledStartAt != nil {
		state.ScheduledStartAt = *maintenance.ScheduledStartAt
	}
	return state
}

func hasSamePublishedMaintenanceState(current MaintenanceState, candidate MaintenanceState) bool {
	return current.Enabled == candidate.Enabled &&
		current.Comment == candidate.Comment &&
		current.ScheduledStartAt.Equal(candidate.ScheduledStartAt)
}

func toMaintenanceUpdateError(err error) error {
	switch {
	case isInvalidMaintenanceCommentError(err):
		return errors.Join(ErrInvalidMaintenanceComment, err)
	case errors.Is(err, entity.ErrSystemMaintenanceScheduledStartNotFuture):
		return errors.Join(ErrInvalidMaintenanceSchedule, err)
	case errors.Is(err, entity.ErrSystemMaintenanceAlreadyStarted):
		return errors.Join(ErrMaintenanceAlreadyStarted, err)
	case errors.Is(err, entity.ErrSystemMaintenanceNoPendingSchedule):
		return errors.Join(ErrNoPendingMaintenanceSchedule, err)
	default:
		return err
	}
}

func isInvalidMaintenanceCommentError(err error) bool {
	return errors.Is(err, maintenancecomment.ErrRequired) ||
		errors.Is(err, maintenancecomment.ErrTooLong) ||
		errors.Is(err, maintenancecomment.ErrControlCharacter)
}

func cloneSystemMaintenance(source *entity.SystemMaintenance) *entity.SystemMaintenance {
	cloned := *source
	if source.ScheduledStartAt != nil {
		cloned.ScheduledStartAt = new(*source.ScheduledStartAt)
	}
	if source.UpdatedByUserID != nil {
		cloned.UpdatedByUserID = new(*source.UpdatedByUserID)
	}
	return &cloned
}

var _ SystemMaintenanceUsecase = (*systemMaintenanceUsecase)(nil)
var _ MaintenanceStateProvider = (*systemMaintenanceUsecase)(nil)
