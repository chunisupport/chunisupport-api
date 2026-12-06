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
	ttl               time.Duration
	decodePayload     TemporaryPlayerDataPayloadDecoder
}

// NewTemporaryPlayerDataUsecase は TemporaryPlayerDataUsecase の実装を返します。
func NewTemporaryPlayerDataUsecase(exec domainrepo.Executor, repo domainrepo.TemporaryPlayerDataRepository, playerDataUsecase PlayerDataUsecase, ttl time.Duration, decodePayload TemporaryPlayerDataPayloadDecoder) TemporaryPlayerDataUsecase {
	return &temporaryPlayerDataUsecase{
		exec:              exec,
		repo:              repo,
		playerDataUsecase: playerDataUsecase,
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

	result, err := u.playerDataUsecase.Register(ctx, input.User, payload, entry.BodyHash)
	if err != nil {
		if releaseErr := u.repo.Release(finishCtx, u.exec, input.UploadToken); releaseErr != nil && !errors.Is(releaseErr, domainrepo.ErrTemporaryPlayerDataNotFound) {
			slog.WarnContext(finishCtx, "一時プレイヤーデータの予約解除に失敗しました", "error", releaseErr)
		}
		return nil, err
	}

	// 登録は完了しているため、削除に失敗しても結果は返す（未削除のデータはTTLで破棄される）。
	if deleteErr := u.repo.Delete(finishCtx, u.exec, input.UploadToken); deleteErr != nil && !errors.Is(deleteErr, domainrepo.ErrTemporaryPlayerDataNotFound) {
		slog.WarnContext(finishCtx, "確定済みの一時プレイヤーデータの削除に失敗しました", "error", deleteErr)
	}
	return result, nil
}

var _ TemporaryPlayerDataUsecase = (*temporaryPlayerDataUsecase)(nil)
