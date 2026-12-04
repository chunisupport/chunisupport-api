package chartconstantresearch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
)

// maxDiscardBytes は接続を再利用するために読み捨てる応答本文の上限です。
const maxDiscardBytes = 64 * 1024

type sender struct {
	url    string
	client *http.Client
}

// request は調査サイトのブックマークレットが送る形式と同じです。
// 譜面は [公式ID, 難易度番号, スコア] の配列で表します。
type request struct {
	PlayerID string   `json:"playerId"`
	Best     [][3]int `json:"best"`
	New      [][3]int `json:"new"`
}

// NewSender は譜面定数調査サイトへベスト枠データを送る ChartConstantResearchSender を生成します。
func NewSender(url string) usecase.ChartConstantResearchSender {
	return newSender(url, &http.Client{Timeout: info.ChartConstantResearchRequestTimeout})
}

func newSender(url string, client *http.Client) *sender {
	return &sender{url: url, client: client}
}

// Send は2xx以外の応答をエラーにします。応答本文（判明件数など）は使わないので読み捨てます。
func (s *sender) Send(ctx context.Context, submission usecase.ChartConstantResearchSubmission) error {
	body, err := json.Marshal(request{
		PlayerID: submission.PlayerID,
		Best:     toCharts(submission.Best),
		New:      toCharts(submission.New),
	})
	if err != nil {
		return fmt.Errorf("encode chart constant research request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build chart constant research request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req) // #nosec G704 -- 送信先は起動時に検証した環境変数のURLだけ
	if err != nil {
		return fmt.Errorf("chart constant research request: %w", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxDiscardBytes))
		if err := resp.Body.Close(); err != nil {
			slog.WarnContext(ctx, "failed to close response body", "error", err)
		}
	}()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("chart constant research api returned status %d", resp.StatusCode)
	}
	return nil
}

func toCharts(charts []usecase.ChartConstantResearchChart) [][3]int {
	result := make([][3]int, len(charts))
	for i, chart := range charts {
		result[i] = [3]int{chart.Idx, chart.Difficulty, chart.Score}
	}
	return result
}

var _ usecase.ChartConstantResearchSender = (*sender)(nil)
