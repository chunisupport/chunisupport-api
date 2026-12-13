package chunirecimport

import (
	"context"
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

// Client は運営者の chunirec API トークンで、公開ユーザーのプレイ記録を取得します。
// リクエスト上限（120回/15分）を全利用者で共有するため、楽曲一覧と取得済みの記録を使い回し、
// 上限に達した後はリセット時刻まで呼び出しません。
type Client struct {
	httpClient *http.Client
	baseURL    string
	token      string
	now        func() time.Time

	mu           sync.Mutex
	music        map[string]musicResponse
	musicExpires time.Time
	// records は上限により15分あたり高々60ユーザー分しか増えないため、件数の上限は設けない。
	records      map[string]cachedRecords
	blockedUntil time.Time
}

type cachedRecords struct {
	records []entity.ChunirecDateRecord
	expires time.Time
}

// statusError は呼び出し先ごとに意味が変わる応答ステータスを保持します。
type statusError struct {
	status int
}

func (e statusError) Error() string {
	return fmt.Sprintf("%v: HTTP status %d", entity.ErrChunirecDateSource, e.status)
}

func (statusError) Unwrap() error { return entity.ErrChunirecDateSource }

// NewClient は chunirec API クライアントを生成します。token が空の場合、取得は常に利用不可になります。
func NewClient(token string) *Client {
	return newClientWithBaseURL(&http.Client{
		Timeout: requestTimeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}, apiBaseURL, token)
}

func newClientWithBaseURL(httpClient *http.Client, baseURL, token string) *Client {
	return &Client{
		httpClient: httpClient,
		baseURL:    baseURL,
		token:      token,
		now:        time.Now,
		records:    make(map[string]cachedRecords),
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

// Fetch は指定したユーザーの通常譜面とWORLD'S ENDのプレイ済み記録を取得します。
// chunirecの日時不明値（1970年）は呼び出し元で判定できるよう、そのまま返します。
func (c *Client) Fetch(ctx context.Context, userName string) ([]entity.ChunirecDateRecord, error) {
	if c.token == "" {
		return nil, entity.ErrChunirecDateUnavailable
	}
	if records, ok := c.cachedRecords(userName); ok {
		return records, nil
	}

	music, err := c.getMusic(ctx)
	if err != nil {
		return nil, err
	}
	standard, err := c.getRecords(ctx, userName, "showall")
	if err != nil {
		return nil, err
	}
	worldsend, err := c.getRecords(ctx, userName, "worldsend")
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
	c.storeRecords(userName, records)
	return slices.Clone(records), nil
}

func (c *Client) cachedRecords(userName string) ([]entity.ChunirecDateRecord, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cached, ok := c.records[userName]
	if !ok || !c.now().Before(cached.expires) {
		return nil, false
	}
	return slices.Clone(cached.records), true
}

func (c *Client) storeRecords(userName string, records []entity.ChunirecDateRecord) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	maps.DeleteFunc(c.records, func(_ string, cached cachedRecords) bool {
		return !now.Before(cached.expires)
	})
	c.records[userName] = cachedRecords{records: records, expires: now.Add(info.ChunirecDateRecordsCacheTTL)}
}

func (c *Client) getMusic(ctx context.Context) (map[string]musicResponse, error) {
	c.mu.Lock()
	if c.music != nil && c.now().Before(c.musicExpires) {
		music := c.music
		c.mu.Unlock()
		return music, nil
	}
	c.mu.Unlock()

	var rows []musicResponse
	if err := c.getJSON(ctx, "music/showall.json", nil, &rows); err != nil {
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

func (c *Client) getRecords(ctx context.Context, userName, method string) ([]recordResponse, error) {
	var response recordsResponse
	err := c.getJSON(ctx, "records/"+method+".json", url.Values{"user_name": {userName}}, &response)
	var status statusError
	if errors.As(err, &status) {
		switch status.status {
		// shortcut: 楽曲一覧をキャッシュから返した後に運営者トークンが無効になると、その403も非公開扱いになる。誤案内が問題になれば応答本文で判別する。
		case http.StatusForbidden:
			return nil, entity.ErrChunirecDateUserProtected
		case http.StatusNotFound:
			return nil, entity.ErrChunirecDateUserNotFound
		}
	}
	if err != nil {
		return nil, err
	}
	return response.Records, nil
}

func (c *Client) getJSON(ctx context.Context, path string, params url.Values, output any) error {
	c.mu.Lock()
	blockedUntil := c.blockedUntil
	c.mu.Unlock()
	if c.now().Before(blockedUntil) {
		return &entity.ChunirecDateRateLimitError{RetryAt: blockedUntil}
	}

	query := url.Values{}
	maps.Copy(query, params)
	query.Set("region", apiRegion)
	query.Set("token", c.token)
	requestURL := c.baseURL + "/" + path + "?" + query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return fmt.Errorf("%w: create request", entity.ErrChunirecDateSource)
	}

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

	if response.StatusCode == http.StatusTooManyRequests {
		return c.block(response.Header.Get("X-Rate-Limit-Reset"))
	}
	if response.StatusCode != http.StatusOK {
		return statusError{status: response.StatusCode}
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

// block は上限超過を受けて、リセット時刻（Unix秒）まで以後の呼び出しを止めます。
func (c *Client) block(reset string) error {
	now := c.now()
	retryAt := now.Add(info.ChunirecAPIRateLimitWindow)
	if seconds, err := strconv.ParseInt(reset, 10, 64); err == nil && seconds > 0 {
		// 時計のずれで過去や遠い未来を指しても、止めすぎず連打もしないよう集計期間の範囲に収める。
		wait := time.Unix(seconds, 0).Sub(now)
		retryAt = now.Add(min(max(wait, time.Second), info.ChunirecAPIRateLimitWindow))
	}
	c.mu.Lock()
	c.blockedUntil = retryAt
	c.mu.Unlock()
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
