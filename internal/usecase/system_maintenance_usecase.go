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

// Current はメモリ上の不変スナップショットをロックせず読み、現在時刻で予約の開始を判定して返します。
// 予約日時の到来をDBへ書き戻さずに判定するため、全リクエストで開始時刻が揃います。
// 時刻の取得前後でスナップショットが差し替わった場合は読み直し、
// 差し替え前のスナップショットを差し替え後の時刻で判定しないようにします。
func (u *systemMaintenanceUsecase) Current() MaintenanceState {
	for {
		snapshot := u.currentState.Load()
		now := u.clock.Now()
		if u.currentState.Load() == snapshot {
			return snapshot.at(now)
		}
	}
}

// Update はメンテナンスを即時に開始・コメント更新・終了します。開始予約があれば取り消します。
func (u *systemMaintenanceUsecase) Update(
	ctx context.Context,
	actorUserID int,
	enabled bool,
	comment string,
) (MaintenanceState, error) {
	return u.apply(ctx, actorUserID, publishAfterSave, func(candidate *entity.SystemMaintenance, now time.Time) error {
		if enabled {
			return candidate.Enable(comment, actorUserID, now)
		}
		return candidate.Disable(actorUserID, now)
	})
}

// Schedule はメンテナンスの開始を予約します。既存の予約は置き換えます。
func (u *systemMaintenanceUsecase) Schedule(
	ctx context.Context,
	actorUserID int,
	comment string,
	startAt time.Time,
) (MaintenanceState, error) {
	// 保存後に読み直した値と公開中のスナップショットを一致させるため、DBのDATETIME(6)に揃えます。
	normalizedStartAt := startAt.UTC().Truncate(time.Microsecond)
	return u.apply(ctx, actorUserID, publishAfterSave, func(candidate *entity.SystemMaintenance, now time.Time) error {
		return candidate.Schedule(comment, normalizedStartAt, actorUserID, now)
	})
}

// CancelSchedule は開始前の予約だけを取り消します。
// 終了操作と異なり、予約日時を過ぎて開始済みのメンテナンスは終了させません。
// 判定は更新の直列化と同じロック内で行い、取り消し後の状態はDB保存の前に公開します。
// 公開後の時刻で開始前かを判定し直し、公開までに予約日時を迎えていた場合は元の予約へ戻して取り消しません。
// これにより、判定から保存完了までのどの時点で予約日時を迎えても、公開状態がメンテナンス中から通常運用へ戻ることはありません。
// 保存に失敗した場合も元の予約を公開し直すため、予約日時を過ぎていればその時点からメンテナンス中になります。
func (u *systemMaintenanceUsecase) CancelSchedule(ctx context.Context, actorUserID int) (MaintenanceState, error) {
	return u.apply(ctx, actorUserID, publishBeforeSave, func(candidate *entity.SystemMaintenance, now time.Time) error {
		return candidate.CancelSchedule(actorUserID, now)
	})
}

// maintenancePublishTiming は新しいスナップショットをDB保存の前後どちらで公開するかを表します。
type maintenancePublishTiming int

const (
	// publishAfterSave はDB保存に成功してから公開します。保存失敗時に公開状態は変わりません。
	publishAfterSave maintenancePublishTiming = iota
	// publishBeforeSave はDB保存の前に公開し、公開後の時刻で操作を検証し直します。
	// 検証に失敗した場合や保存に失敗した場合は元のスナップショットへ戻します。
	// 戻したときに起きうる変化が「通常運用からメンテナンス中」だけになる操作に限って使います。
	publishBeforeSave
)

// apply は更新を直列化し、候補を新しいスナップショットとして公開します。
// 公開の時期は timing に従い、DB保存に失敗した候補は公開状態に残しません。
func (u *systemMaintenanceUsecase) apply(
	ctx context.Context,
	actorUserID int,
	timing maintenancePublishTiming,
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

	previousSnapshot := u.currentState.Load()
	currentState := previousSnapshot.at(now)
	candidateSnapshot := maintenanceStateFromEntity(candidate)
	candidateState := candidateSnapshot.at(now)
	if hasSamePublishedMaintenanceState(currentState, candidateState) {
		return currentState, nil
	}

	if timing == publishBeforeSave {
		u.currentState.Store(&candidateSnapshot)
		// Current は時刻の取得前後で同じスナップショットを読んだときだけ結果を返すため、
		// 公開後に取得した時刻で検証が通れば、公開前の状態が予約日時以降に判定されることはありません。
		publishedAt := u.clock.Now().UTC().Truncate(time.Microsecond)
		if err := change(cloneSystemMaintenance(u.currentEntity), publishedAt); err != nil {
			u.currentState.Store(previousSnapshot)
			return MaintenanceState{}, toMaintenanceUpdateError(err)
		}
	}
	if err := u.repo.Save(ctx, candidate); err != nil {
		if timing == publishBeforeSave {
			u.currentState.Store(previousSnapshot)
		}
		return MaintenanceState{}, err
	}

	u.currentEntity = cloneSystemMaintenance(candidate)
	if timing == publishAfterSave {
		u.currentState.Store(&candidateSnapshot)
	}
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

// maintenanceStateFromEntity は永続状態をそのまま写したスナップショットを返します。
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
