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
)

// ChartConstantResearchSettingState は譜面定数調査の送信設定の不変スナップショットです。
type ChartConstantResearchSettingState struct {
	// Enabled は管理者が送信を有効にしているかです。
	Enabled bool
	// Available は送信先URLが設定され、送信できる環境かです。
	Available bool
	UpdatedAt time.Time
}

// ChartConstantResearchSettingProvider は送信設定の読み取り専用アクセスを提供します。
// データ登録のたびに参照するため、実装はDBアクセスやロックを行いません。
type ChartConstantResearchSettingProvider interface {
	Current() ChartConstantResearchSettingState
}

// ChartConstantResearchSettingUsecase は送信設定の参照とADMINによる切り替えを扱います。
type ChartConstantResearchSettingUsecase interface {
	ChartConstantResearchSettingProvider
	Update(ctx context.Context, actorUserID int, enabled bool) (ChartConstantResearchSettingState, error)
}

type chartConstantResearchSettingUsecase struct {
	repo          repository.ChartConstantResearchSettingRepository
	available     bool
	clock         clock
	logger        *slog.Logger
	updateMu      sync.Mutex
	currentEntity entity.ChartConstantResearchSetting
	currentState  atomic.Pointer[ChartConstantResearchSettingState]
}

// NewChartConstantResearchSettingUsecase はDBの送信設定を読み込み、読み取り用スナップショットを生成します。
// available は送信先URLが設定されているかで、false の環境では有効化を拒否します。
// DBを正として起動するため、読み込みに失敗した場合は無効へフォールバックせずエラーを返します。
func NewChartConstantResearchSettingUsecase(ctx context.Context, repo repository.ChartConstantResearchSettingRepository, available bool) (ChartConstantResearchSettingUsecase, error) {
	return newChartConstantResearchSettingUsecase(ctx, repo, available, systemClock{}, slog.Default())
}

func newChartConstantResearchSettingUsecase(ctx context.Context, repo repository.ChartConstantResearchSettingRepository, available bool, clock clock, logger *slog.Logger) (ChartConstantResearchSettingUsecase, error) {
	setting, err := repo.Find(ctx)
	if err != nil {
		return nil, fmt.Errorf("譜面定数調査の送信設定の読み込みに失敗しました: %w", err)
	}
	if setting == nil {
		return nil, errors.Join(ErrInternalError, errors.New("chart constant research setting repository returned nil entity"))
	}

	uc := &chartConstantResearchSettingUsecase{
		repo:          repo,
		available:     available,
		clock:         clock,
		logger:        logger,
		currentEntity: *setting,
	}
	state := uc.stateFromEntity(setting)
	uc.currentState.Store(&state)
	return uc, nil
}

// Current はメモリ上の不変スナップショットをロックせず返します。
func (u *chartConstantResearchSettingUsecase) Current() ChartConstantResearchSettingState {
	return *u.currentState.Load()
}

// Update は更新を直列化し、DB保存に成功した状態だけを公開します。
// 送信先が未設定の環境では、有効にしても送れないため有効化を拒否します。無効化は常に受け付けます。
func (u *chartConstantResearchSettingUsecase) Update(ctx context.Context, actorUserID int, enabled bool) (ChartConstantResearchSettingState, error) {
	u.updateMu.Lock()
	defer u.updateMu.Unlock()

	if enabled && !u.available {
		return ChartConstantResearchSettingState{}, ErrChartConstantResearchUnavailable
	}
	if u.currentEntity.Enabled == enabled {
		return u.Current(), nil
	}

	candidate := u.currentEntity
	// DBのDATETIME(6)と公開中のスナップショットを一致させるため、UTCのマイクロ秒精度へ揃えます。
	now := u.clock.Now().UTC().Truncate(time.Microsecond)
	if err := candidate.SetEnabled(enabled, actorUserID, now); err != nil {
		return ChartConstantResearchSettingState{}, err
	}
	if err := u.repo.Save(ctx, &candidate); err != nil {
		return ChartConstantResearchSettingState{}, err
	}

	u.currentEntity = candidate
	state := u.stateFromEntity(&candidate)
	u.currentState.Store(&state)
	u.logger.InfoContext(ctx, "譜面定数調査の送信設定を更新しました", "actor_user_id", actorUserID, "enabled", enabled)
	return state, nil
}

func (u *chartConstantResearchSettingUsecase) stateFromEntity(setting *entity.ChartConstantResearchSetting) ChartConstantResearchSettingState {
	return ChartConstantResearchSettingState{
		Enabled:   setting.Enabled,
		Available: u.available,
		UpdatedAt: setting.UpdatedAt,
	}
}

var _ ChartConstantResearchSettingUsecase = (*chartConstantResearchSettingUsecase)(nil)
