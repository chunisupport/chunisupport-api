package usecase

import (
	"cmp"
	"context"
	"log/slog"
	"math"
	"regexp"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	api_internal "github.com/chunisupport/chunisupport-api/internal/usecase/playerdataresult"
)

// researchPlayerIDPattern はブックマークレットが作る SHA-256 の16進表記です。
var researchPlayerIDPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// researchSlotNames は送信する枠です。枠外（none）は送りません。
var researchSlotNames = []string{"best", "new", "best_candidate", "new_candidate"}

// ChartConstantResearchChart は送信する1譜面です。
type ChartConstantResearchChart struct {
	Idx int
	// Difficulty は BASIC 〜 ULTIMA の難易度名です。
	Difficulty string
	Score      int
}

// ChartConstantResearchSubmission は譜面定数調査サイトへ送る1人分のベスト枠・新曲枠と各候補枠です。
// 各枠は CHUNITHM-NET の表示順です。
type ChartConstantResearchSubmission struct {
	PlayerID       string
	Best           []ChartConstantResearchChart
	New            []ChartConstantResearchChart
	BestCandidates []ChartConstantResearchChart
	NewCandidates  []ChartConstantResearchChart
}

// ChartConstantResearchSender は譜面定数調査サイトへの送信を表します。
type ChartConstantResearchSender interface {
	Send(ctx context.Context, submission ChartConstantResearchSubmission) error
}

// chartConstantResearchPlayerDataUsecase は登録に成功したデータを譜面定数調査サイトへ送ります。
// 登録処理本体に手を入れずに送信先URLのある環境だけで付け外しできるよう、PlayerDataUsecase を包みます。
type chartConstantResearchPlayerDataUsecase struct {
	PlayerDataUsecase
	sender  ChartConstantResearchSender
	setting ChartConstantResearchSettingProvider
	// sends はバックグラウンドで実行中の送信です。
	sends sync.WaitGroup
}

// NewChartConstantResearchPlayerDataUsecase は登録後に譜面定数調査サイトへ送信する PlayerDataUsecase を生成します。
// 送信するのは、管理者が setting で送信を有効にしている間だけです。
func NewChartConstantResearchPlayerDataUsecase(inner PlayerDataUsecase, sender ChartConstantResearchSender, setting ChartConstantResearchSettingProvider) PlayerDataUsecase {
	return &chartConstantResearchPlayerDataUsecase{PlayerDataUsecase: inner, sender: sender, setting: setting}
}

// Register は登録に成功し、かつ送信が有効なときだけ送信します。
// 送信は調査への協力なので、失敗しても登録結果は変えずにログへ残すだけにします。
// 調査サイトの遅延や障害で登録の応答を遅らせないよう、送信の完了は待たずに返します。
func (u *chartConstantResearchPlayerDataUsecase) Register(ctx context.Context, user *entity.User, payload *PlayerDataPayload, bodyHash string) (*api_internal.PlayerDataResult, error) {
	result, err := u.PlayerDataUsecase.Register(ctx, user, payload, bodyHash)
	if err != nil {
		return nil, err
	}
	if !u.setting.Current().Enabled {
		return result, nil
	}
	submission, ok := buildChartConstantResearchSubmission(payload)
	if !ok {
		return result, nil
	}
	// 登録は確定済みなので、クライアントが切断しても送信は打ち切りません。上限は送信側のタイムアウトで決まります。
	// shortcut: サーバー停止時に送信中のデータは失われる。送信の取りこぼしが問題になったら停止時に sends を待つ。
	sendCtx := context.WithoutCancel(ctx)
	userID := user.ID
	u.sends.Go(func() {
		// リクエスト外のゴルーチンはEchoのRecoverで拾われないため、送信のpanicでAPI全体を落とさないよう回収します。
		defer func() {
			if recovered := recover(); recovered != nil {
				slog.ErrorContext(sendCtx, "panic while sending chart constant research data", "user_id", userID, "panic", recovered, "stack", string(debug.Stack()))
			}
		}()
		if err := u.sender.Send(sendCtx, submission); err != nil {
			slog.WarnContext(sendCtx, "failed to send chart constant research data", "user_id", userID, "error", err)
		}
	})
	return result, nil
}

type researchSlotEntry struct {
	chart ChartConstantResearchChart
	order int
}

// buildChartConstantResearchSubmission は入力の枠情報から送信データを組み立てます。
// 枠は CHUNITHM-NET の表示そのものなので、DBの定数や計算結果には依存しません。
// 調査用IDがない、または送る譜面がない場合は false を返します。
func buildChartConstantResearchSubmission(payload *PlayerDataPayload) (ChartConstantResearchSubmission, bool) {
	if !researchPlayerIDPattern.MatchString(payload.ResearchPlayerID) {
		return ChartConstantResearchSubmission{}, false
	}

	slots := make(map[string][]researchSlotEntry, len(researchSlotNames))
	for _, entry := range payload.Scores.Standard {
		if entry.Slot == nil || entry.Order == nil {
			continue
		}
		slot := strings.ToLower(strings.TrimSpace(*entry.Slot))
		if !slices.Contains(researchSlotNames, slot) {
			continue
		}
		// 調査サイトが受け付ける公式IDは 1〜2,147,483,647 です。
		idx, err := strconv.Atoi(entry.Idx)
		if err != nil || idx < 1 || idx > math.MaxInt32 {
			continue
		}
		// WORLD'S END は difficultyCodeToName にないため、ここで除かれます。
		difficulty, ok := difficultyCodeToName[strings.ToUpper(strings.TrimSpace(entry.Diff))]
		if !ok {
			continue
		}
		slots[slot] = append(slots[slot], researchSlotEntry{
			chart: ChartConstantResearchChart{Idx: idx, Difficulty: difficulty, Score: entry.Score},
			order: *entry.Order,
		})
	}
	if len(slots) == 0 {
		return ChartConstantResearchSubmission{}, false
	}

	return ChartConstantResearchSubmission{
		PlayerID:       payload.ResearchPlayerID,
		Best:           sortedResearchCharts(slots["best"]),
		New:            sortedResearchCharts(slots["new"]),
		BestCandidates: sortedResearchCharts(slots["best_candidate"]),
		NewCandidates:  sortedResearchCharts(slots["new_candidate"]),
	}, true
}

// sortedResearchCharts は CHUNITHM-NET の表示順（順位の昇順）に並べます。
// 調査サイトは順位を定数推定に使うため、同じ順位の譜面も入力の順を保ちます。
func sortedResearchCharts(entries []researchSlotEntry) []ChartConstantResearchChart {
	slices.SortStableFunc(entries, func(a, b researchSlotEntry) int {
		return cmp.Compare(a.order, b.order)
	})
	charts := make([]ChartConstantResearchChart, len(entries))
	for i, entry := range entries {
		charts[i] = entry.chart
	}
	return charts
}
