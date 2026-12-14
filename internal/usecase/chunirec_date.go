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
	ErrChunirecDatePlayer      = errors.New("chunirec date correction requires player data")
	ErrChunirecDatePreview     = errors.New("chunirec date preview is stale or already applied")
	ErrChunirecDateScoreHigher = errors.New("chunirec has higher scores than player records")
)

type ChunirecDateSource interface {
	// Fetch は chunirec の公開ユーザーの記録を、運営者のトークンで取得する。
	Fetch(ctx context.Context, userName string) ([]entity.ChunirecDateRecord, error)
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

func (u *ChunirecDateUsecase) Preview(ctx context.Context, userID int, userName string) (ChunirecDatePreview, error) {
	return u.run(ctx, userID, userName, "")
}

func (u *ChunirecDateUsecase) Apply(ctx context.Context, userID int, userName, previewID string) (int, error) {
	if len(previewID) != hex.EncodedLen(sha256.Size) {
		return 0, ErrChunirecDatePreview
	}
	result, err := u.run(ctx, userID, userName, previewID)
	if err != nil {
		return 0, err
	}
	return len(result.Changes), nil
}

// run は本人確認をしない。補正は chunirec と成績が完全に一致する自分の行の日時だけを動かし、
// 確定前にプレビューで対象を確認できるため、他人のユーザー名を指定しても影響は依頼者のデータに留まる。
// ただし chunirec に自分の最高スコアを上回る記録があれば止める。ChuniSupport に最新のスコアを同期していれば
// 本人の記録では起きないため、同期漏れか別人のユーザー名と考えられ、どちらも利用者に直してもらう必要がある。
func (u *ChunirecDateUsecase) run(ctx context.Context, userID int, userName, expectedID string) (ChunirecDatePreview, error) {
	userName = strings.TrimSpace(userName)
	if userName == "" || utf8.RuneCountInString(userName) > info.ChunirecDateMaxUserNameLength {
		return ChunirecDatePreview{}, entity.ErrChunirecDateUserName
	}
	source, err := u.source.Fetch(ctx, userName)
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
		if result.HigherScoreCount > 0 {
			return fmt.Errorf("%w: charts=%d", ErrChunirecDateScoreHigher, result.HigherScoreCount)
		}
		result.ID, err = u.previewID(player.ID, result.ChunirecDatePlan)
		if err != nil {
			return err
		}
		if expectedID == "" {
			return nil
		}
		if len(result.Changes) == 0 || !hmac.Equal([]byte(expectedID), []byte(result.ID)) {
			return ErrChunirecDatePreview
		}
		return u.records.Apply(ctx, tx, player.ID, result.Changes)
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
