package chunirecimport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
)

const (
	apiBaseURL       = "https://api.chunirec.net/2.0"
	apiRegion        = "jp2"
	requestTimeout   = 30 * time.Second
	responseBodySize = 32 << 20
)

// Client は chunirec API からプレイ記録を取得します。
type Client struct {
	httpClient *http.Client
	baseURL    string
}

// NewClient は chunirec API クライアントを生成します。
func NewClient() *Client {
	return &Client{
		httpClient: &http.Client{
			Timeout: requestTimeout,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		baseURL: apiBaseURL,
	}
}

func newClient(httpClient *http.Client) *Client {
	return &Client{httpClient: httpClient, baseURL: apiBaseURL}
}

func newClientWithBaseURL(httpClient *http.Client, baseURL string) *Client {
	return &Client{httpClient: httpClient, baseURL: baseURL}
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

// Fetch は本人の通常譜面とWORLD'S ENDのプレイ済み記録を取得します。
// chunirecの日時不明値（1970年）は呼び出し元で判定できるよう、そのまま返します。
func (c *Client) Fetch(ctx context.Context, token string) ([]entity.ChunirecDateRecord, error) {
	if strings.TrimSpace(token) == "" {
		return nil, entity.ErrChunirecDateToken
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
	for _, record := range standard {
		if !record.IsPlayed {
			continue
		}
		converted, convertErr := convertRecord(record, music)
		if convertErr != nil {
			return nil, convertErr
		}
		records = append(records, converted)
	}
	for _, record := range worldsend {
		if !record.IsPlayed {
			continue
		}
		converted, convertErr := convertRecord(record, music)
		if convertErr != nil {
			return nil, convertErr
		}
		records = append(records, converted)
	}
	return records, nil
}

func (c *Client) getMusic(ctx context.Context, token string) (map[string]musicResponse, error) {
	var rows []musicResponse
	if err := c.getJSON(ctx, token, "music/showall.json", &rows); err != nil {
		return nil, err
	}
	music := make(map[string]musicResponse, len(rows))
	for _, row := range rows {
		music[row.Meta.ID] = row
	}
	return music, nil
}

func (c *Client) getRecords(ctx context.Context, token, method string) ([]recordResponse, error) {
	var response recordsResponse
	if err := c.getJSON(ctx, token, "records/"+method+".json", &response); err != nil {
		return nil, err
	}
	return response.Records, nil
}

func (c *Client) getJSON(ctx context.Context, token, path string, output any) error {
	query := url.Values{}
	query.Set("region", apiRegion)
	query.Set("token", token)
	requestURL := c.baseURL + "/" + path + "?" + query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return fmt.Errorf("%w: create request", entity.ErrChunirecDateSource)
	}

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
