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
	// slot は researchSlotNames のいずれか、枠外なら空文字です。
	slot  string
	order *int
}

// researchChartKey は同じ譜面の重複を見分けるキーです。
type researchChartKey struct {
	idx        int
	difficulty string
}

// buildChartConstantResearchSubmission は入力の枠情報から送信データを組み立てます。
// 枠は CHUNITHM-NET の表示そのものなので、DBの定数や計算結果には依存しません。
// 登録本体と同じく、範囲外のスコアを除いてから同じ譜面は最後の要素を採用します。
// 本体で保存されない不正な枠やスコアを外部へ送らないよう、範囲外のスコアを除くと残らない枠の譜面がある場合や、
// 枠の順位（件数上限を含む）を満たさない場合は送信しません。
// 調査用IDがない、送る譜面がない、または検証に失敗した場合は false を返します。
func buildChartConstantResearchSubmission(payload *PlayerDataPayload) (ChartConstantResearchSubmission, bool) {
	if !researchPlayerIDPattern.MatchString(payload.ResearchPlayerID) {
		return ChartConstantResearchSubmission{}, false
	}

	positions := make(map[researchChartKey]int, len(payload.Scores.Standard))
	entries := make([]researchSlotEntry, 0, len(payload.Scores.Standard))
	// 範囲外のスコアだった枠の譜面です。同じ譜面の範囲内の要素が残るかは、全要素を見るまで分かりません。
	outOfRangeSlotCharts := make(map[researchChartKey]struct{})
	for _, entry := range payload.Scores.Standard {
		// 調査サイトが受け付ける公式IDは 1〜2,147,483,647 です。
		idx, err := strconv.Atoi(strings.TrimSpace(entry.Idx))
		if err != nil || idx < 1 || idx > math.MaxInt32 {
			continue
		}
		// WORLD'S END は difficultyCodeToName にないため、ここで除かれます。
		difficulty, ok := difficultyCodeToName[strings.ToUpper(strings.TrimSpace(entry.Diff))]
		if !ok {
			continue
		}
		slot := ""
		if entry.Slot != nil {
			if name := strings.ToLower(strings.TrimSpace(*entry.Slot)); slices.Contains(researchSlotNames, name) {
				slot = name
			}
		}
		key := researchChartKey{idx: idx, difficulty: difficulty}
		if entry.Score < minScoreValue || entry.Score > maxScoreValue {
			// 本体と同じく範囲外のスコアは除きます。
			if slot != "" {
				outOfRangeSlotCharts[key] = struct{}{}
			}
			continue
		}
		researchEntry := researchSlotEntry{
			chart: ChartConstantResearchChart{Idx: idx, Difficulty: difficulty, Score: entry.Score},
			slot:  slot,
			order: entry.Order,
		}
		if pos, ok := positions[key]; ok {
			entries[pos] = researchEntry
			continue
		}
		positions[key] = len(entries)
		entries = append(entries, researchEntry)
	}
	for key := range outOfRangeSlotCharts {
		// 範囲外のスコアを除くと残らない枠の譜面は、本体で保存されないため送信をやめます。
		if _, ok := positions[key]; !ok {
			return ChartConstantResearchSubmission{}, false
		}
	}

	slots := make(map[string][]researchSlotEntry, len(researchSlotNames))
	seenOrders := make(map[string]map[int]struct{}, len(researchSlotNames))
	for _, entry := range entries {
		if entry.slot == "" {
			continue
		}
		// 順位を 1〜上限で重複なしに限るため、枠の件数も上限を超えません。
		limit, _ := playerDataSlotLimit(entry.slot)
		if entry.order == nil || *entry.order < 1 || *entry.order > limit {
			return ChartConstantResearchSubmission{}, false
		}
		orders := seenOrders[entry.slot]
		if orders == nil {
			orders = make(map[int]struct{}, limit)
			seenOrders[entry.slot] = orders
		}
		if _, exists := orders[*entry.order]; exists {
			return ChartConstantResearchSubmission{}, false
		}
		orders[*entry.order] = struct{}{}
		slots[entry.slot] = append(slots[entry.slot], entry)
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
// 枠内の順位は重複しないことを検証済みです。
func sortedResearchCharts(entries []researchSlotEntry) []ChartConstantResearchChart {
	slices.SortFunc(entries, func(a, b researchSlotEntry) int {
		return cmp.Compare(*a.order, *b.order)
	})
	charts := make([]ChartConstantResearchChart, len(entries))
	for i, entry := range entries {
		charts[i] = entry.chart
	}
	return charts
}
