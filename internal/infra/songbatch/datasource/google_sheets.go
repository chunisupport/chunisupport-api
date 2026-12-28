package datasource

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/info"
)

// googleSheetsClient は Google Sheets API v4 から値を読み取ります。
// 複数のダウンローダーで通信・サイズ制限・エラー処理を揃えるため、GET の処理をここに集約します。
type googleSheetsClient struct {
	httpClient *http.Client
	baseURL    string
	sheetID    string
	apiKey     string
}

// newSheetsHTTPClient は Sheets API 用の HTTP クライアントを返します。
// Go の http.Client は別オリジンへのリダイレクトでも独自ヘッダーを送り直すため、API キーを漏らさないよう同じオリジン内のリダイレクトだけを追います。
func newSheetsHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 60 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			origin := via[0].URL
			if req.URL.Scheme != origin.Scheme || req.URL.Host != origin.Host || len(via) >= 10 {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
}

// sheetNames はスプレッドシートのすべてのシート名を取得します。
func (c googleSheetsClient) sheetNames(ctx context.Context) ([]string, error) {
	var resp sheetsResponse
	if err := c.getJSON(ctx, "", url.Values{}, &resp); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(resp.Sheets))
	for _, sheet := range resp.Sheets {
		names = append(names, sheet.Properties.Title)
	}
	return names, nil
}

// batchGet は複数のシートの値を一括取得します。
func (c googleSheetsClient) batchGet(ctx context.Context, sheetNames []string) (*batchGetResponse, error) {
	params := url.Values{}
	for _, name := range sheetNames {
		params.Add("ranges", name)
	}
	var resp batchGetResponse
	if err := c.getJSON(ctx, "/values:batchGet", params, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// getJSON はスプレッドシート配下の path へ API キー付きで GET し、上限付きで読んだ JSON を out へ復元します。
// URL の解析・通信エラーはジョブのエラー文や管理画面 API に残るため、API キーは URL に含めずヘッダーで渡します。
func (c googleSheetsClient) getJSON(ctx context.Context, path string, params url.Values, out any) error {
	reqURL := fmt.Sprintf("%s/%s%s?%s", c.baseURL, c.sheetID, path, params.Encode())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set(info.GoogleAPIKeyHeader, c.apiKey)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return wrapRequestError(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, info.SongBatchDatasourceResponseMaxBytes))
		return httpStatusError{status: resp.StatusCode}
	}

	data, err := readLimitedResponseBody(resp.Body, info.SongBatchDatasourceResponseMaxBytes)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("failed to decode response: %w", err)
	}
	return nil
}
