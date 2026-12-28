package datasource

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"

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
		httpClient: newSheetsHTTPClient(),
		outputDir:  outputDir,
		apiKey:     apiKey,
		sheetID:    sheetID,
		baseURL:    baseURL,
	}
}

// Download はGoogleスプレッドシートからデータをダウンロードし、JSONファイルとして保存します
func (d *MainframeDownloader) Download(ctx context.Context) error {
	if err := os.MkdirAll(d.outputDir, 0750); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	slog.Info("Fetching mainframe data from Google Sheets", "sheetID", d.sheetID)

	sheetNames, err := d.sheets().sheetNames(ctx)
	if err != nil {
		return fmt.Errorf("failed to get sheet names: %w", err)
	}

	slog.Info("Retrieved sheet names", "count", len(sheetNames))

	allData, err := d.sheets().batchGet(ctx, sheetNames)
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

// parseSheetData はスプレッドシートのデータを解析してMainframeChartDataのスライスに変換します
func (d *MainframeDownloader) parseSheetData(data *batchGetResponse) []MainframeChartData {
	resultMap := make(map[MainframeChartData]struct{})
	// 定数未入力の空欄はバージョンシートをまたいで定常的に大量発生する。
	// Discordへ転送するWARNにはせず、空欄以外のパース失敗だけを1件にまとめる。
	var skippedEmptyConst int
	var invalidConstCharts []string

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
				// シートには「12.⑨」のような表記が入ることがあるため、互換文字を通常の数字に揃えてから読む。
				constValue, err := strconv.ParseFloat(norm.NFKC.String(constStr), 64)
				if err != nil || math.IsNaN(constValue) || math.IsInf(constValue, 0) {
					invalidConstCharts = append(invalidConstCharts, fmt.Sprintf("%s [%s]: %q", title, cell, constStr))
					continue
				}

				resultMap[MainframeChartData{
					Title: title,
					Diff:  cell,
					Genre: genre,
					Const: constValue,
				}] = struct{}{}
			}
		}
	}

	if skippedEmptyConst > 0 {
		slog.Info("Skipped mainframe chart entries with empty constants", "count", skippedEmptyConst)
	}
	if len(invalidConstCharts) > 0 {
		limit := min(len(invalidConstCharts), info.SongBatchMainframeInvalidConstReportLimit)
		slog.Warn("Failed to parse some mainframe constant values; skipped those chart entries",
			"count", len(invalidConstCharts), "charts", invalidConstCharts[:limit])
	}

	result := make([]MainframeChartData, 0, len(resultMap))
	for chart := range resultMap {
		result = append(result, chart)
	}
	slices.SortFunc(result, func(a, b MainframeChartData) int {
		return cmp.Or(cmp.Compare(a.Title, b.Title), cmp.Compare(a.Diff, b.Diff),
			cmp.Compare(a.Genre, b.Genre), cmp.Compare(a.Const, b.Const))
	})

	return result
}

// isDifficultyShort は文字列が難易度の略称かどうかを判定します
func isDifficultyShort(s string) bool {
	return slices.Contains(chunithmDifficultiesShort, s)
}

func (d *MainframeDownloader) sheets() googleSheetsClient {
	return googleSheetsClient{httpClient: d.httpClient, baseURL: d.baseURL, sheetID: d.sheetID, apiKey: d.apiKey}
}
