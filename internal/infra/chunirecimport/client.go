package chunirecimport

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/info"
)

const (
	apiBaseURL       = "https://api.chunirec.net/2.0"
	apiRegion        = "jp2"
	requestTimeout   = 30 * time.Second
	responseBodySize = 32 << 20
)

// Client は利用者本人の chunirec API トークンでプレイ記録を取得します。
// 相手サーバーへの負荷集中を避けるため、リクエストを直列化して間隔を空け、
// ChuniSupport 全体の自主上限とキャッシュで送信回数を抑えます。
type Client struct {
	httpClient        *http.Client
	baseURL           string
	now               func() time.Time
	sleep             func(ctx context.Context, d time.Duration) error
	requestInterval   time.Duration
	globalMaxRequests int

	// gate は chunirec API へのリクエストを同時1本に直列化するためのセマフォです。
	gate chan struct{}

	mu           sync.Mutex
	music        map[string]musicResponse
	musicExpires time.Time
	// records は全体の自主上限により集計期間あたり最大でも上限の半分程度の件数しか増えないため、件数の上限は設けない。
	// メモリ上に生トークンを保持しないよう、キーにはトークンの SHA-256 ハッシュを使う。
	records       map[[sha256.Size]byte]cachedRecords
	requestTimes  []time.Time
	lastRequestAt time.Time
}

type cachedRecords struct {
	records []entity.ChunirecDateRecord
	expires time.Time
}

// NewClient は chunirec API クライアントを生成します。
func NewClient() *Client {
	return newClientWithBaseURL(&http.Client{
		Timeout: requestTimeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}, apiBaseURL)
}

func newClientWithBaseURL(httpClient *http.Client, baseURL string) *Client {
	return &Client{
		httpClient:        httpClient,
		baseURL:           baseURL,
		now:               time.Now,
		sleep:             sleepWithContext,
		requestInterval:   info.ChunirecAPIRequestInterval,
		globalMaxRequests: info.ChunirecAPIGlobalMaxRequests,
		gate:              make(chan struct{}, 1),
		records:           make(map[[sha256.Size]byte]cachedRecords),
	}
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

type recordsResponse struct {
	Records []recordResponse `json:"records"`
}

type recordResponse struct {
	ID         string `json:"id"`
	Difficulty string `json:"diff"`
	Title      string `json:"title"`
	Attribute  string `json:"attribute"`
	Notes      int    `json:"notes"`
	Score      int    `json:"score"`
	Clear      bool   `json:"is_clear"`
	FullCombo  bool   `json:"is_fullcombo"`
	AllJustice bool   `json:"is_alljustice"`
	FullChain  bool   `json:"is_fullchain"`
	IsPlayed   bool   `json:"is_played"`
	UpdatedAt  string `json:"updated_at"`
}

type musicResponse struct {
	Meta struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	} `json:"meta"`
	Data map[string]struct {
		MaxCombo int `json:"maxcombo"`
	} `json:"data"`
}

// Fetch は指定したトークンの通常譜面とWORLD'S ENDのプレイ済み記録を取得します。
// chunirecの日時不明値（1970年）は呼び出し元で判定できるよう、そのまま返します。
func (c *Client) Fetch(ctx context.Context, token string) ([]entity.ChunirecDateRecord, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, entity.ErrChunirecDateToken
	}
	tokenKey := sha256.Sum256([]byte(token))
	if records, ok := c.cachedRecords(tokenKey); ok {
		return records, nil
	}

	music, err := c.getMusic(ctx, token)
	if err != nil {
		return nil, err
	}
	standard, err := c.getRecords(ctx, token, "showall")
	if err != nil {
		return nil, err
	}
	worldsend, err := c.getRecords(ctx, token, "worldsend")
	if err != nil {
		return nil, err
	}

	records := make([]entity.ChunirecDateRecord, 0, len(standard)+len(worldsend))
	for _, record := range slices.Concat(standard, worldsend) {
		if !record.IsPlayed {
			continue
		}
		converted, convertErr := convertRecord(record, music)
		if convertErr != nil {
			return nil, convertErr
		}
		records = append(records, converted)
	}
	c.storeRecords(tokenKey, records)
	return slices.Clone(records), nil
}

func (c *Client) cachedRecords(tokenKey [sha256.Size]byte) ([]entity.ChunirecDateRecord, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cached, ok := c.records[tokenKey]
	if !ok || !c.now().Before(cached.expires) {
		return nil, false
	}
	return slices.Clone(cached.records), true
}

func (c *Client) storeRecords(tokenKey [sha256.Size]byte, records []entity.ChunirecDateRecord) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	maps.DeleteFunc(c.records, func(_ [sha256.Size]byte, cached cachedRecords) bool {
		return !now.Before(cached.expires)
	})
	c.records[tokenKey] = cachedRecords{records: records, expires: now.Add(info.ChunirecDateRecordsCacheTTL)}
}

func (c *Client) acquireGate(ctx context.Context) error {
	select {
	case c.gate <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *Client) releaseGate() {
	<-c.gate
}

func (c *Client) getMusic(ctx context.Context, token string) (map[string]musicResponse, error) {
	c.mu.Lock()
	if c.music != nil && c.now().Before(c.musicExpires) {
		music := c.music
		c.mu.Unlock()
		return music, nil
	}
	c.mu.Unlock()

	if err := c.acquireGate(ctx); err != nil {
		return nil, err
	}
	defer c.releaseGate()

	// 先行リクエストが楽曲一覧をキャッシュし終えた場合は再取得しない。
	c.mu.Lock()
	if c.music != nil && c.now().Before(c.musicExpires) {
		music := c.music
		c.mu.Unlock()
		return music, nil
	}
	c.mu.Unlock()

	var rows []musicResponse
	if err := c.getJSONLocked(ctx, "music/showall.json", token, &rows); err != nil {
		return nil, err
	}
	music := make(map[string]musicResponse, len(rows))
	for _, row := range rows {
		music[row.Meta.ID] = row
	}

	c.mu.Lock()
	c.music = music
	c.musicExpires = c.now().Add(info.ChunirecDateMusicCacheTTL)
	c.mu.Unlock()
	return music, nil
}

func (c *Client) getRecords(ctx context.Context, token, method string) ([]recordResponse, error) {
	var response recordsResponse
	if err := c.getJSON(ctx, "records/"+method+".json", token, &response); err != nil {
		return nil, err
	}
	return response.Records, nil
}

func (c *Client) getJSON(ctx context.Context, path, token string, output any) error {
	if err := c.acquireGate(ctx); err != nil {
		return err
	}
	defer c.releaseGate()
	return c.getJSONLocked(ctx, path, token, output)
}

func (c *Client) getJSONLocked(ctx context.Context, path, token string, output any) error {
	wait, retryAt := c.checkQuotaAndInterval()
	if !retryAt.IsZero() {
		return &entity.ChunirecDateRateLimitError{RetryAt: retryAt}
	}
	if wait > 0 {
		if err := c.sleep(ctx, wait); err != nil {
			return err
		}
	}
	if retryAt := c.reserveQuota(); !retryAt.IsZero() {
		return &entity.ChunirecDateRateLimitError{RetryAt: retryAt}
	}

	query := url.Values{
		"region": {apiRegion},
		"token":  {token},
	}
	requestURL := c.baseURL + "/" + path + "?" + query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return fmt.Errorf("%w: create request", entity.ErrChunirecDateSource)
	}
	request.Header.Set("User-Agent", info.ChunirecAPIUserAgent)

	// 応答完了時刻を基準に間隔を空け、相手サーバーの応答が遅いときも連続送信を避ける。
	defer c.markRequestDone()

	// 失敗時の *url.Error はトークン入りのURLを含むため、原因エラーを保持せず種類だけを返す。
	response, err := c.httpClient.Do(request)
	if err != nil {
		if contextErr := ctx.Err(); contextErr != nil {
			return contextErr
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return fmt.Errorf("%w: request timeout", entity.ErrChunirecDateSource)
		}
		return fmt.Errorf("%w: request failed", entity.ErrChunirecDateSource)
	}
	defer response.Body.Close()

	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		return entity.ErrChunirecDateToken
	}
	if response.StatusCode == http.StatusTooManyRequests {
		return c.rateLimitError(response.Header.Get("X-Rate-Limit-Reset"))
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: HTTP status %d", entity.ErrChunirecDateSource, response.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, responseBodySize+1))
	if err != nil {
		if contextErr := ctx.Err(); contextErr != nil {
			return contextErr
		}
		return fmt.Errorf("%w: read response", entity.ErrChunirecDateSource)
	}
	if len(body) > responseBodySize {
		return fmt.Errorf("%w: response too large", entity.ErrChunirecDateSource)
	}
	if err := json.Unmarshal(body, output); err != nil {
		return fmt.Errorf("%w: decode response", entity.ErrChunirecDateSource)
	}
	return nil
}

// checkQuotaAndInterval は現在の流量上限と次の送信までに待つべき間隔を返します。
func (c *Client) checkQuotaAndInterval() (time.Duration, time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	if retryAt := c.rateLimitRetryAtLocked(now); !retryAt.IsZero() {
		return 0, retryAt
	}
	if c.requestInterval <= 0 || c.lastRequestAt.IsZero() {
		return 0, time.Time{}
	}
	nextAllowed := c.lastRequestAt.Add(c.requestInterval)
	if now.Before(nextAllowed) {
		return nextAllowed.Sub(now), time.Time{}
	}
	return 0, time.Time{}
}

// reserveQuota は集計期間内の送信枠を確認し、空きがあれば現在時刻を記録します。
func (c *Client) reserveQuota() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	if retryAt := c.rateLimitRetryAtLocked(now); !retryAt.IsZero() {
		return retryAt
	}
	c.requestTimes = append(c.requestTimes, now)
	return time.Time{}
}

func (c *Client) rateLimitRetryAtLocked(now time.Time) time.Time {
	cutoff := now.Add(-info.ChunirecAPIRateLimitWindow)
	validFrom := 0
	for validFrom < len(c.requestTimes) && !c.requestTimes[validFrom].After(cutoff) {
		validFrom++
	}
	if validFrom > 0 {
		c.requestTimes = append(c.requestTimes[:0], c.requestTimes[validFrom:]...)
	}
	if c.globalMaxRequests > 0 && len(c.requestTimes) >= c.globalMaxRequests {
		return c.requestTimes[0].Add(info.ChunirecAPIRateLimitWindow)
	}
	return time.Time{}
}

func (c *Client) markRequestDone() {
	c.mu.Lock()
	c.lastRequestAt = c.now()
	c.mu.Unlock()
}

// rateLimitError は chunirec の上限超過応答を、リセット時刻（Unix秒）を再試行時刻とするエラーに変換します。
// ChuniSupport 全体の送信量は直列化と自主上限で抑えているため、429 を受けても以後の呼び出しは止めず、
// 受けたリクエストにだけ返します（1人のトークンの上限超過で他の利用者を巻き込まないため）。
func (c *Client) rateLimitError(reset string) error {
	now := c.now()
	retryAt := now.Add(info.ChunirecAPIRateLimitWindow)
	if seconds, err := strconv.ParseInt(reset, 10, 64); err == nil && seconds > 0 {
		// 時計のずれで過去や遠い未来を指しても、待たせすぎず即時の再試行も促さないよう集計期間の範囲に収める。
		wait := time.Unix(seconds, 0).Sub(now)
		retryAt = now.Add(min(max(wait, time.Second), info.ChunirecAPIRateLimitWindow))
	}
	return &entity.ChunirecDateRateLimitError{RetryAt: retryAt}
}

func convertRecord(record recordResponse, music map[string]musicResponse) (entity.ChunirecDateRecord, error) {
	updatedAt, err := time.Parse("2006-01-02T15:04:05-0700", record.UpdatedAt)
	if err != nil {
		return entity.ChunirecDateRecord{}, fmt.Errorf("%w: parse record timestamp", entity.ErrChunirecDateSource)
	}

	difficulty := difficultyName(record.Difficulty)
	title := record.Title
	attribute := record.Attribute
	if difficulty == "WORLD'S END" {
		title, attribute = splitWorldsendTitle(title, attribute)
	}
	notes := record.Notes
	if notes == 0 {
		if song, ok := music[record.ID]; ok {
			notes = song.Data[record.Difficulty].MaxCombo
		}
	}
	return entity.ChunirecDateRecord{
		Title:      title,
		Difficulty: difficulty,
		Attribute:  attribute,
		Notes:      notes,
		Score:      record.Score,
		Clear:      record.Clear,
		FullCombo:  record.FullCombo,
		AllJustice: record.AllJustice,
		FullChain:  record.FullChain,
		UpdatedAt:  updatedAt,
	}, nil
}

func difficultyName(value string) string {
	switch strings.ToUpper(value) {
	case "BAS":
		return "BASIC"
	case "ADV":
		return "ADVANCED"
	case "EXP":
		return "EXPERT"
	case "MAS":
		return "MASTER"
	case "ULT":
		return "ULTIMA"
	case "WE":
		return "WORLD'S END"
	default:
		return strings.ToUpper(value)
	}
}

func splitWorldsendTitle(title, attribute string) (string, string) {
	if start := strings.LastIndex(title, "【"); start >= 0 && strings.HasSuffix(title, "】") {
		rawTitle := title
		title = rawTitle[:start]
		attribute = rawTitle[start+len("【") : len(rawTitle)-len("】")]
	}
	if title == "Random" && strings.HasPrefix(attribute, "分") {
		return title, "分"
	}
	return title, attribute
}
