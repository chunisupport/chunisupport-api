package chartconstantresearch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
)

// maxResponseBytes は読み取る応答本文の上限です。応答は短いJSONだけなので、超える分は読み捨てます。
const maxResponseBytes = 64 * 1024

// difficultyCodes は送信先の難易度表記です。
var difficultyCodes = map[string]string{
	"BASIC":    "BAS",
	"ADVANCED": "ADV",
	"EXPERT":   "EXP",
	"MASTER":   "MAS",
	"ULTIMA":   "ULT",
}

type sender struct {
	url    string
	token  string
	client *http.Client
}

// request は譜面定数調査サイトのベスト枠提出APIの本文です。
type request struct {
	PlayerKey      string  `json:"playerKey"`
	Best           []chart `json:"best"`
	New            []chart `json:"new"`
	BestCandidates []chart `json:"bestCandidates"`
	NewCandidates  []chart `json:"newCandidates"`
}

type chart struct {
	OfficialIdx string `json:"officialIdx"`
	Difficulty  string `json:"difficulty"`
	Score       int    `json:"score"`
}

// response は応答本文のうち、送信結果の判断に使う項目です。
type response struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

// NewSender は譜面定数調査サイトへベスト枠データを送る ChartConstantResearchSender を生成します。
func NewSender(url, token string) usecase.ChartConstantResearchSender {
	return newSender(url, token, &http.Client{
		Timeout: info.ChartConstantResearchRequestTimeout,
		// トークンを別の宛先や http へ送らないよう、リダイレクトには従わず 200 以外の応答として扱います。
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	})
}

func newSender(url, token string, client *http.Client) *sender {
	return &sender{url: url, token: token, client: client}
}

// Send は提出が保存されなかった場合と、保存されても計算結果を適用できなかった場合（status=failed）にエラーを返します。
// 提出済み（duplicate）と保留受付（held）は再送不要なため成功として扱います。
// 受付停止中（503）の Retry-After には従わず、次の登録時に改めて送ります。
func (s *sender) Send(ctx context.Context, submission usecase.ChartConstantResearchSubmission) error {
	body, err := encodeRequest(submission)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build chart constant research request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.token)

	resp, err := s.client.Do(req) // #nosec G704 -- 送信先は起動時に検証した環境変数のURLだけ
	if err != nil {
		return fmt.Errorf("chart constant research request: %w", err)
	}
	defer func() {
		// 接続を再利用するため、読み残しを上限まで読み捨てます。
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBytes))
		if err := resp.Body.Close(); err != nil {
			slog.WarnContext(ctx, "failed to close response body", "error", err)
		}
	}()

	var result response
	decodeErr := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&result)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("chart constant research api returned status %d: %s", resp.StatusCode, result.Message)
	}
	if decodeErr != nil {
		return fmt.Errorf("decode chart constant research response: %w", decodeErr)
	}
	if result.Status == "failed" {
		return fmt.Errorf("chart constant research api saved the submission but failed to apply the calculation")
	}
	return nil
}

func encodeRequest(submission usecase.ChartConstantResearchSubmission) ([]byte, error) {
	req := request{PlayerKey: submission.PlayerID}
	for _, slot := range []struct {
		dst *[]chart
		src []usecase.ChartConstantResearchChart
	}{
		{&req.Best, submission.Best},
		{&req.New, submission.New},
		{&req.BestCandidates, submission.BestCandidates},
		{&req.NewCandidates, submission.NewCandidates},
	} {
		// 空の枠も null ではなく [] で送る仕様のため、必ずスライスを作ります。
		*slot.dst = make([]chart, len(slot.src))
		for i, c := range slot.src {
			code, ok := difficultyCodes[c.Difficulty]
			if !ok {
				return nil, fmt.Errorf("unsupported chart constant research difficulty: %s", c.Difficulty)
			}
			(*slot.dst)[i] = chart{OfficialIdx: strconv.Itoa(c.Idx), Difficulty: code, Score: c.Score}
		}
	}
	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("encode chart constant research request: %w", err)
	}
	return body, nil
}

var _ usecase.ChartConstantResearchSender = (*sender)(nil)
