package datasource

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/info"
)

// MainframeDownloader はGoogleスプレッドシートからmainframeデータをダウンロードします
type MainframeDownloader struct {
	httpClient *http.Client
	outputDir  string
	apiKey     string
	sheetID    string
	baseURL    string
}

// MainframeChartData はmainframeデータソースの単一の譜面エントリを表します
type MainframeChartData struct {
	Title string  `json:"title"`
	Diff  string  `json:"diff"`
	Genre string  `json:"genre"`
	Const float64 `json:"const"`
}

type sheetsResponse struct {
	Sheets []struct {
		Properties struct {
			Title string `json:"title"`
		} `json:"properties"`
	} `json:"sheets"`
}

type batchGetResponse struct {
	ValueRanges []struct {
		Range  string     `json:"range"`
		Values [][]string `json:"values"`
	} `json:"valueRanges"`
}

var chunithmDifficultiesShort = []string{"BAS", "ADV", "EXP", "MAS", "ULT"}

// NewMainframeDownloader は新しいMainframeDownloaderのインスタンスを生成します
func NewMainframeDownloader(outputDir, apiKey, sheetID, baseURL string) *MainframeDownloader {
	return &MainframeDownloader{
		httpClient: &http.Client{
			Timeout: 60 * time.Second,
		},
		outputDir: outputDir,
		apiKey:    apiKey,
		sheetID:   sheetID,
		baseURL:   baseURL,
	}
}

// Download はGoogleスプレッドシートからデータをダウンロードし、JSONファイルとして保存します
func (d *MainframeDownloader) Download(ctx context.Context) error {
	if err := os.MkdirAll(d.outputDir, 0750); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	slog.Info("Fetching mainframe data from Google Sheets", "sheetID", d.sheetID)

	sheetNames, err := d.getSheetNames(ctx)
	if err != nil {
		return fmt.Errorf("failed to get sheet names: %w", err)
	}

	slog.Info("Retrieved sheet names", "count", len(sheetNames))

	allData, err := d.batchGetSheetData(ctx, sheetNames)
	if err != nil {
		return fmt.Errorf("failed to batch get sheet data: %w", err)
	}

	charts := d.parseSheetData(allData)

	slog.Info("Parsed mainframe chart data", "count", len(charts))

	filename := "mainframe.json"
	filePath := filepath.Join(d.outputDir, filename)

	jsonData, err := json.Marshal(charts)
	if err != nil {
		return fmt.Errorf("failed to marshal JSON: %w", err)
	}

	if err := os.WriteFile(filePath, jsonData, 0600); err != nil {
		return fmt.Errorf("failed to write file: %w", err)
	}

	slog.Info("Successfully saved mainframe data", "path", filePath, "size", len(jsonData))

	return nil
}

// getSheetNames はスプレッドシートからすべてのシート名を取得します
func (d *MainframeDownloader) getSheetNames(ctx context.Context) ([]string, error) {
	baseURL := fmt.Sprintf("%s/%s", d.baseURL, d.sheetID)
	reqURL := fmt.Sprintf("%s?key=%s", baseURL, d.apiKey)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	resp, err := d.httpClient.Do(req)
	if err != nil {
		return nil, wrapRequestError(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil, httpStatusError{status: resp.StatusCode}
	}

	data, err := readLimitedResponseBody(resp.Body, info.SongBatchDatasourceResponseMaxBytes)
	if err != nil {
		return nil, err
	}
	var sheetsResp sheetsResponse
	if err := json.Unmarshal(data, &sheetsResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	sheetNames := make([]string, 0, len(sheetsResp.Sheets))
	for _, sheet := range sheetsResp.Sheets {
		sheetNames = append(sheetNames, sheet.Properties.Title)
	}

	return sheetNames, nil
}

// batchGetSheetData は複数のシートのデータを一括取得します
func (d *MainframeDownloader) batchGetSheetData(ctx context.Context, sheetNames []string) (*batchGetResponse, error) {
	baseURL := fmt.Sprintf("%s/%s/values:batchGet", d.baseURL, d.sheetID)

	params := url.Values{}
	params.Set("key", d.apiKey)
	for _, name := range sheetNames {
		params.Add("ranges", name)
	}

	reqURL := fmt.Sprintf("%s?%s", baseURL, params.Encode())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	resp, err := d.httpClient.Do(req)
	if err != nil {
		return nil, wrapRequestError(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil, httpStatusError{status: resp.StatusCode}
	}

	data, err := readLimitedResponseBody(resp.Body, info.SongBatchDatasourceResponseMaxBytes)
	if err != nil {
		return nil, err
	}
	var batchResp batchGetResponse
	if err := json.Unmarshal(data, &batchResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &batchResp, nil
}

// parseSheetData はスプレッドシートのデータを解析してMainframeChartDataのスライスに変換します
func (d *MainframeDownloader) parseSheetData(data *batchGetResponse) []MainframeChartData {
	resultMap := make(map[string]MainframeChartData)
	// 定数未入力の空欄はバージョンシートをまたいで定常的に大量発生する。
	// Discordへ転送するWARNにはせず、空欄以外のパース失敗だけを件数で1回にまとめる。
	var skippedEmptyConst int
	var skippedInvalidConst int

	for _, valueRange := range data.ValueRanges {
		for _, row := range valueRange.Values {
			for colIdx, cell := range row {
				if !isDifficultyShort(cell) {
					continue
				}

				if colIdx-1 < 0 || colIdx-1 >= len(row) {
					continue
				}
				title := row[colIdx-1]
				if title == "" {
					continue
				}

				if colIdx+1 >= len(row) {
					continue
				}
				genre := row[colIdx+1]

				if colIdx+3 >= len(row) {
					continue
				}
				constStr := strings.TrimSpace(row[colIdx+3])
				if constStr == "" {
					skippedEmptyConst++
					continue
				}
				constValue, err := strconv.ParseFloat(constStr, 64)
				if err != nil {
					skippedInvalidConst++
					continue
				}

				// 重複を排除するためにユニークキーを作成
				key := fmt.Sprintf("%s|%s|%s|%.2f", title, cell, genre, constValue)
				resultMap[key] = MainframeChartData{
					Title: title,
					Diff:  cell,
					Genre: genre,
					Const: constValue,
				}
			}
		}
	}

	if skippedEmptyConst > 0 {
		slog.Info("Skipped mainframe chart entries with empty constants", "count", skippedEmptyConst)
	}
	if skippedInvalidConst > 0 {
		slog.Warn("Failed to parse some mainframe constant values; skipped those chart entries", "count", skippedInvalidConst)
	}

	result := make([]MainframeChartData, 0, len(resultMap))
	for _, chart := range resultMap {
		result = append(result, chart)
	}

	return result
}

// isDifficultyShort は文字列が難易度の略称かどうかを判定します
func isDifficultyShort(s string) bool {
	return slices.Contains(chunithmDifficultiesShort, s)
}
