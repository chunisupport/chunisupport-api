package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	playerdataresult "github.com/chunisupport/chunisupport-api/internal/usecase/playerdataresult"
)

type temporaryPlayerDataUsecase struct {
	exec              domainrepo.Executor
	repo              domainrepo.TemporaryPlayerDataRepository
	playerDataUsecase PlayerDataUsecase
	masterProvider    domainrepo.PlayerDataMasterProvider
	ttl               time.Duration
	decodePayload     TemporaryPlayerDataPayloadDecoder
}

// NewTemporaryPlayerDataUsecase は TemporaryPlayerDataUsecase の実装を返します。
// masterProvider は確認画面用プロフィールのマスタ名称の解決に使います。
func NewTemporaryPlayerDataUsecase(exec domainrepo.Executor, repo domainrepo.TemporaryPlayerDataRepository, playerDataUsecase PlayerDataUsecase, masterProvider domainrepo.PlayerDataMasterProvider, ttl time.Duration, decodePayload TemporaryPlayerDataPayloadDecoder) TemporaryPlayerDataUsecase {
	return &temporaryPlayerDataUsecase{
		exec:              exec,
		repo:              repo,
		playerDataUsecase: playerDataUsecase,
		masterProvider:    masterProvider,
		ttl:               ttl,
		decodePayload:     decodePayload,
	}
}

func (u *temporaryPlayerDataUsecase) Create(ctx context.Context, input CreateTemporaryPlayerDataInput) (*CreateTemporaryPlayerDataOutput, error) {
	if len(input.Payload) == 0 {
		return nil, &PlayerDataValidationError{Field: "payload", Message: "is required"}
	}
	if input.IPAddress == "" {
		return nil, &PlayerDataValidationError{Field: "ip_address", Message: "is required"}
	}

	token := uuid.NewV4().String()
	now := time.Now().UTC()
	entry, err := entity.NewTemporaryPlayerData(
		token,
		input.IPAddress,
		input.Payload,
		input.BodyHash,
		now,
		now.Add(u.ttl),
	)
	if err != nil {
		return nil, &PlayerDataValidationError{Field: "payload", Message: err.Error(), Err: err}
	}

	if err := u.repo.Create(ctx, u.exec, entry); err != nil {
		switch {
		case errors.Is(err, domainrepo.ErrTemporaryPlayerDataPerIPLimitExceeded):
			return nil, ErrTempDataPerIPLimitExceeded
		case errors.Is(err, domainrepo.ErrTemporaryPlayerDataTotalSizeLimitExceeded):
			return nil, ErrTempDataCapacityExceeded
		default:
			return nil, fmt.Errorf("temporary player data create failed: %w", err)
		}
	}

	return &CreateTemporaryPlayerDataOutput{
		UploadToken: token,
		ExpiresAt:   entry.ExpiresAt,
	}, nil
}

// Commit は一時データを確定保存します。
// 一時的なDB障害やクライアント切断で再アップロードを強いないよう、処理中は予約だけ行い、
// 登録に成功した場合に削除し、失敗した場合は予約を解除して同じトークンで再試行できるようにします。
// 保存本文が読めない場合は再試行しても結果が変わらないため、予約を解除せずに削除します。
//
// 第三者が作ったトークンを開かせて利用者のデータを上書きさせる攻撃を防ぐため、
// 確定時の送信元が一時登録時と異なり、本人の確認も済んでいない場合は登録せず、
// 公式プロフィールを添えた TemporaryPlayerDataConfirmationRequiredError を返します。
// 本人が確認したあと同じトークンで確定できるよう、このときも予約を解除してトークンを残します。
func (u *temporaryPlayerDataUsecase) Commit(ctx context.Context, input CommitTemporaryPlayerDataInput) (*playerdataresult.Result, error) {
	if input.UploadToken == "" {
		return nil, &PlayerDataValidationError{Field: "upload_token", Message: "is required"}
	}

	entry, err := u.repo.Claim(ctx, u.exec, input.UploadToken)
	if err != nil {
		switch {
		case errors.Is(err, domainrepo.ErrTemporaryPlayerDataNotFound):
			return nil, ErrTemporaryPlayerDataNotFound
		case errors.Is(err, domainrepo.ErrTemporaryPlayerDataInUse):
			return nil, ErrTemporaryPlayerDataInProgress
		default:
			return nil, fmt.Errorf("temporary player data claim failed: %w", err)
		}
	}

	// クライアント切断後も予約の解除・削除を確実に行うため、キャンセルを伝播させないcontextを使う。
	finishCtx := context.WithoutCancel(ctx)
	payload, err := u.decodePayload(ctx, entry.Payload)
	if err != nil {
		// 保存本文が読めない状態は再送しても変わらないため、予約を解除せずに破棄する。
		if deleteErr := u.repo.Delete(finishCtx, u.exec, input.UploadToken); deleteErr != nil && !errors.Is(deleteErr, domainrepo.ErrTemporaryPlayerDataNotFound) {
			slog.WarnContext(finishCtx, "読み取れない一時プレイヤーデータの削除に失敗しました", "error", deleteErr)
		}
		return nil, fmt.Errorf("%w: %w", ErrTempDataPayloadInvalidJSON, err)
	}

	if !input.Confirmed && entry.IPAddress != input.IPAddress {
		u.release(finishCtx, input.UploadToken)
		profile, profileErr := u.buildProfile(payload)
		if profileErr != nil {
			return nil, profileErr
		}
		return nil, &TemporaryPlayerDataConfirmationRequiredError{Profile: profile}
	}

	result, err := u.playerDataUsecase.Register(ctx, input.User, payload, entry.BodyHash)
	if err != nil {
		u.release(finishCtx, input.UploadToken)
		return nil, err
	}

	// 登録は完了しているため、削除に失敗しても結果は返す（未削除のデータはTTLで破棄される）。
	if deleteErr := u.repo.Delete(finishCtx, u.exec, input.UploadToken); deleteErr != nil && !errors.Is(deleteErr, domainrepo.ErrTemporaryPlayerDataNotFound) {
		slog.WarnContext(finishCtx, "確定済みの一時プレイヤーデータの削除に失敗しました", "error", deleteErr)
	}
	return result, nil
}

// release は確定しなかったトークンの予約を解除し、同じトークンで再び確定できるようにします。
// 解除に失敗しても予約はTTLで破棄されるため、呼び出し元の結果は変えずに警告だけ記録します。
func (u *temporaryPlayerDataUsecase) release(ctx context.Context, token string) {
	if err := u.repo.Release(ctx, u.exec, token); err != nil && !errors.Is(err, domainrepo.ErrTemporaryPlayerDataNotFound) {
		slog.WarnContext(ctx, "一時プレイヤーデータの予約解除に失敗しました", "error", err)
	}
}

// buildProfile は確認画面に表示する公式プロフィールを、マスタキャッシュの名称で作ります。
func (u *temporaryPlayerDataUsecase) buildProfile(payload *PlayerDataPayload) (*TemporaryPlayerDataProfile, error) {
	if u.masterProvider == nil {
		return nil, errors.New("master cache is not initialized")
	}
	masters := u.masterProvider.PlayerDataMasters()
	if masters == nil {
		return nil, errors.New("master cache is not initialized")
	}
	return buildTemporaryPlayerDataProfile(payload, masters), nil
}

var _ TemporaryPlayerDataUsecase = (*temporaryPlayerDataUsecase)(nil)
