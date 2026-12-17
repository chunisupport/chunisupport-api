package usecase

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/info"
)

var (
	ErrChunirecDatePlayer  = errors.New("chunirec date correction requires player data")
	ErrChunirecDatePreview = errors.New("chunirec date preview is stale or already applied")
)

type ChunirecDateSource interface {
	// Fetch は利用者本人の chunirec API トークンでプレイ記録を取得する。
	Fetch(ctx context.Context, token string) ([]entity.ChunirecDateRecord, error)
}

type ChunirecDatePreview struct {
	entity.ChunirecDatePlan
	ID string
}

type ChunirecDateUsecase struct {
	tm      TransactionManager
	players repository.PlayerRepository
	users   repository.UserRepository
	records repository.ChunirecDateRepository
	source  ChunirecDateSource
	secret  []byte
}

func NewChunirecDateUsecase(tm TransactionManager, players repository.PlayerRepository, users repository.UserRepository, records repository.ChunirecDateRepository, source ChunirecDateSource, secret []byte) *ChunirecDateUsecase {
	return &ChunirecDateUsecase{tm: tm, players: players, users: users, records: records, source: source, secret: secret}
}

func (u *ChunirecDateUsecase) Preview(ctx context.Context, userID int, token string) (ChunirecDatePreview, error) {
	return u.run(ctx, userID, token, "")
}

// Apply はプレビューと同じ計画を適用し、適用した計画を返す。
func (u *ChunirecDateUsecase) Apply(ctx context.Context, userID int, token, previewID string) (ChunirecDatePreview, error) {
	if len(previewID) != hex.EncodedLen(sha256.Size) {
		return ChunirecDatePreview{}, ErrChunirecDatePreview
	}
	return u.run(ctx, userID, token, previewID)
}

// run は利用者本人の chunirec API トークンで記録を取得し、初回同期時の日時補正と履歴の追加を計画または適用する。
// 利用者が自分で発行したトークンを使うため、取得した記録は本人のものとして扱い、本人確認はしない。
func (u *ChunirecDateUsecase) run(ctx context.Context, userID int, token, expectedID string) (ChunirecDatePreview, error) {
	token = strings.TrimSpace(token)
	if token == "" || utf8.RuneCountInString(token) > info.ChunirecDateMaxTokenLength {
		return ChunirecDatePreview{}, entity.ErrChunirecDateToken
	}
	source, err := u.source.Fetch(ctx, token)
	if err != nil {
		return ChunirecDatePreview{}, err
	}

	var result ChunirecDatePreview
	err = u.tm.Transactional(ctx, func(tx repository.Executor) error {
		if expectedID != "" {
			// 通常のスコア登録と同じ順序でロックし、プレビュー後のスコア更新と同時に補正しない。
			if _, err := u.users.FindByIDForUpdate(ctx, tx, userID); err != nil {
				return err
			}
		}
		findPlayer := u.players.FindByUserID
		if expectedID != "" {
			findPlayer = u.players.FindByUserIDForUpdate
		}
		player, err := findPlayer(ctx, tx, userID)
		if err != nil {
			return err
		}
		if player == nil {
			return ErrChunirecDatePlayer
		}
		snapshot, err := u.records.Load(ctx, tx, player.ID)
		if err != nil {
			return err
		}
		result.ChunirecDatePlan = entity.PlanChunirecDates(snapshot, source, info.ChunirecDateMinimumSyncCharts)
		result.ID, err = u.previewID(player.ID, result.ChunirecDatePlan)
		if err != nil {
			return err
		}
		if expectedID == "" {
			return nil
		}
		empty := len(result.Changes) == 0 && len(result.Histories) == 0
		if empty || !hmac.Equal([]byte(expectedID), []byte(result.ID)) {
			return ErrChunirecDatePreview
		}
		return u.records.Apply(ctx, tx, player.ID, result.ChunirecDatePlan)
	})
	return result, err
}

func (u *ChunirecDateUsecase) previewID(playerID int, plan entity.ChunirecDatePlan) (string, error) {
	signature := hmac.New(sha256.New, u.secret)
	if err := json.NewEncoder(signature).Encode(struct {
		Purpose string
		Player  int
		Plan    entity.ChunirecDatePlan
	}{"chunirec-date-preview", playerID, plan}); err != nil {
		return "", fmt.Errorf("encode chunirec date preview: %w", err)
	}
	return hex.EncodeToString(signature.Sum(nil)), nil
}
