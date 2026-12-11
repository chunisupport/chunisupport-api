package chunirec

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/chartconstant"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/username/usernametest"
	"github.com/chunisupport/chunisupport-api/internal/infra/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/testutil"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stubChunirecUserUsecase はchunirec互換APIが使う2つのユースケースを1つで差し替えます。
// 未使用の UserUsecase のメソッドは埋め込んだnilインターフェースに委ねます。
type stubChunirecUserUsecase struct {
	usecase.UserUsecase
	profile    *repository.ChunirecProfile
	records    []*usecase.ChunirecRecordOutput
	ratingView *usecase.UserProfileRatingViewOutput
	err        error
	username   string
	requester  *entity.User
}

func (s *stubChunirecUserUsecase) GetUserProfileRatingView(_ context.Context, username string, requester *entity.User) (*usecase.UserProfileRatingViewOutput, error) {
	s.username, s.requester = username, requester
	if s.err != nil {
		return nil, s.err
	}
	if s.ratingView == nil {
		return &usecase.UserProfileRatingViewOutput{}, nil
	}
	return s.ratingView, nil
}

func (s *stubChunirecUserUsecase) GetProfile(_ context.Context, username string, requester *entity.User) (*repository.ChunirecProfile, error) {
	s.username, s.requester = username, requester
	return s.profile, s.err
}
func (s *stubChunirecUserUsecase) GetRecords(_ context.Context, username string, requester *entity.User) ([]*usecase.ChunirecRecordOutput, error) {
	s.username, s.requester = username, requester
	return s.records, s.err
}

var (
	_ usecase.ChunirecUsecase = (*stubChunirecUserUsecase)(nil)
	_ usecase.UserUsecase     = (*stubChunirecUserUsecase)(nil)
)

// newStubChunirecHandler は同じスタブを両方のユースケースに渡したハンドラを返します。
func newStubChunirecHandler(query *stubChunirecUserUsecase, masterCache *masterdata.Cache, location *time.Location) *ChunirecHandler {
	return NewChunirecHandler(nil, query, query, masterCache, location)
}

func TestChunirecHandler_GetUserShow_プレイヤー未連携ではHTTP200とnullを返す(t *testing.T) {
	// Given
	e := echo.New()
	handler := newStubChunirecHandler(&stubChunirecUserUsecase{}, nil, time.UTC)
	e.GET("/compat/chunirec/2.0/users/show", handler.GetUserShow)
	req := httptest.NewRequest(http.MethodGet, "/compat/chunirec/2.0/users/show?user_name=testuser", nil)
	rec := httptest.NewRecorder()

	// When
	e.ServeHTTP(rec, req)

	// Then
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `null`, rec.Body.String())
}

func TestChunirecHandler_互換レスポンス契約(t *testing.T) {
	constant, err := chartconstant.NewChartConstant(10.7)
	require.NoError(t, err)
	now := time.Date(2026, 10, 3, 3, 4, 5, 0, time.UTC)
	query := &stubChunirecUserUsecase{
		profile: &repository.ChunirecProfile{Name: "プレイヤー", Level: 100, Rating: new(17.23), Title: new("称号"), TitleRarity: new("platina"), UpdatedAt: now},
		records: []*usecase.ChunirecRecordOutput{{ChunirecRecord: &repository.ChunirecRecord{ID: "6a88218b1a936bd3", Title: "楽曲", Difficulty: "ULTIMA", Genre: "POPS & ANIME", Const: constant, Score: 0, ClearLamp: new("FAILED"), ComboLamp: new("ALL JUSTICE"), FullChain: new("FULL CHAIN GOLD"), UpdatedAt: now}, Rating: 0}},
	}
	tests := []struct{ path, expected string }{
		{"records/profile", `{"user_id":0,"player_name":"プレイヤー","title":"称号","title_rarity":"platinum","level":100,"rating":17.23,"rating_max":17.23,"classemblem":null,"classemblem_base":null,"is_joined_team":null,"updated_at":"2026-10-03T12:04:05+09:00"}`},
		{"users/show", `{"user_id":0,"user_name":"testuser","lang":null,"is_protected":null,"user_description":null,"default_region":null,"player_name":"プレイヤー","title":"称号","title_rarity":"platinum","level":100,"rating":"17.23","rating_max":"17.23","classemblem":null,"classemblem_base":null,"is_joined_team":null,"updated_at":"2026-10-03T12:04:05+09:00"}`},
		{"records/showall", `{"records":[{"id":"6a88218b1a936bd3","diff":"ULT","level":10.5,"title":"楽曲","const":10.7,"score":0,"rating":0,"is_const_unknown":false,"is_clear":false,"is_fullcombo":true,"is_alljustice":true,"is_fullchain":true,"genre":"POPS&ANIME","updated_at":"2026-10-03T12:04:05+0900","is_played":true}]}`},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			e := echo.New()
			h := newStubChunirecHandler(query, nil, time.FixedZone("Asia/Tokyo", 9*60*60))
			e.GET("/users/show", h.GetUserShow)
			e.GET("/records/profile", h.GetRecordsProfile)
			e.GET("/records/showall", h.GetRecordsShowAll)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/"+tt.path+"?user_name=testuser", nil))
			assert.Equal(t, http.StatusOK, rec.Code)
			assert.JSONEq(t, tt.expected, rec.Body.String())
			assert.Equal(t, "testuser", query.username)
		})
	}
}

func TestChunirecHandler_対象ユーザーと互換エラー(t *testing.T) {
	tests := []struct {
		name          string
		err           error
		authenticated bool
		status        int
	}{
		{name: "トークン所有者", authenticated: true, status: 200},
		{name: "未認証", status: 403},
		{name: "非公開", err: usecase.ErrUserPrivate, authenticated: true, status: 404},
		{name: "不存在", err: usecase.ErrUserNotFound, authenticated: true, status: 404},
		{name: "切断", err: context.Canceled, authenticated: true, status: 499},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, endpoint := range []struct {
				path    string
				handler func(*ChunirecHandler, *echo.Context) error
			}{
				{"/users/show", (*ChunirecHandler).GetUserShow},
				{"/records/profile", (*ChunirecHandler).GetRecordsProfile},
				{"/records/showall", (*ChunirecHandler).GetRecordsShowAll},
				{"/records/rating_data", (*ChunirecHandler).GetRecordsRatingData},
			} {
				e := echo.New()
				query := &stubChunirecUserUsecase{err: tt.err}
				h := newStubChunirecHandler(query, nil, time.UTC)
				path := endpoint.path
				fn := func(c *echo.Context) error { return endpoint.handler(h, c) }
				c := e.NewContext(httptest.NewRequest(http.MethodGet, path, nil), httptest.NewRecorder())
				requester := &entity.User{ID: 1, Username: usernametest.New(t, "tester")}
				if tt.authenticated {
					c.Set("userEntity", requester)
				}
				require.NoError(t, ChunirecErrorHandlerMiddleware()(fn)(c))
				response, _ := echo.UnwrapResponse(c.Response())
				assert.Equal(t, tt.status, response.Status)
				if tt.authenticated {
					assert.Equal(t, "tester", query.username)
					assert.Same(t, requester, query.requester)
				}
			}
		})
	}
}

func TestChunirecHandler_公開ユーザーのみのトークンでは閲覧者を渡さない(t *testing.T) {
	for _, endpoint := range []struct {
		path    string
		handler func(*ChunirecHandler, *echo.Context) error
	}{
		{"/records/profile", (*ChunirecHandler).GetRecordsProfile},
		{"/records/showall", (*ChunirecHandler).GetRecordsShowAll},
		{"/records/rating_data", (*ChunirecHandler).GetRecordsRatingData},
	} {
		t.Run(endpoint.path, func(t *testing.T) {
			// Given: user_name を省略し、トークン所有者自身を対象にする
			query := &stubChunirecUserUsecase{}
			h := newStubChunirecHandler(query, nil, time.UTC)
			c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, endpoint.path, nil), httptest.NewRecorder())
			c.Set("userEntity", &entity.User{ID: 1, Username: usernametest.New(t, "tester")})
			c.Set("apiToken", &entity.APIToken{PublicOnly: true})

			// When
			require.NoError(t, endpoint.handler(h, c))

			// Then: 本人として閲覧判定させないため、閲覧者は未認証と同じ nil になる
			assert.Equal(t, "tester", query.username)
			assert.Nil(t, query.requester)
		})
	}
}

func TestChunirecHandler_GetMusicShow_公開APIでは削除曲権限を渡さない(t *testing.T) {
	// Given
	const id = "0123456789abcdef"
	var actualRequester *int
	h := NewChunirecHandler(&testutil.MockSongUsecase{
		GetSongByDisplayIDFunc: func(_ context.Context, displayID string, requester *int) (*entity.Song, error) {
			actualRequester = requester
			return &entity.Song{DisplayID: displayID}, nil
		},
	}, nil, nil, &masterdata.Cache{}, time.UTC)
	c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/music/show?id="+id, nil), httptest.NewRecorder())
	c.Set("userEntity", &entity.User{AccountTypeID: 2})

	// When
	err := h.GetMusicShow(c)

	// Then
	require.NoError(t, err)
	assert.Nil(t, actualRequester)
}

func TestChunirecHandler_GetRecordsShowAll_未連携では空配列を返す(t *testing.T) {
	e := echo.New()
	h := newStubChunirecHandler(&stubChunirecUserUsecase{}, nil, time.UTC)
	e.GET("/records/showall", h.GetRecordsShowAll)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/records/showall?user_name=testuser", nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"records":[]}`, rec.Body.String())
}

func TestChunirecHandler_GetRecordsProfile_未連携とレーティング未設定(t *testing.T) {
	tests := []struct {
		name     string
		profile  *repository.ChunirecProfile
		expected string
	}{
		{name: "プレイヤー未連携", expected: `null`},
		{name: "レーティング未設定", profile: &repository.ChunirecProfile{Name: "プレイヤー", UpdatedAt: time.Date(2026, 10, 11, 0, 0, 0, 0, time.UTC)}, expected: `{"user_id":0,"player_name":"プレイヤー","title":null,"title_rarity":null,"level":0,"rating":null,"rating_max":null,"classemblem":null,"classemblem_base":null,"is_joined_team":null,"updated_at":"2026-10-11T00:00:00+00:00"}`},
		{name: "4桁の保存値を2桁で切り捨てる", profile: &repository.ChunirecProfile{Name: "プレイヤー", Rating: new(17.2367), UpdatedAt: time.Date(2026, 10, 11, 0, 0, 0, 0, time.UTC)}, expected: `{"user_id":0,"player_name":"プレイヤー","title":null,"title_rarity":null,"level":0,"rating":17.23,"rating_max":17.23,"classemblem":null,"classemblem_base":null,"is_joined_team":null,"updated_at":"2026-10-11T00:00:00+00:00"}`},
		{name: "浮動小数点誤差でも2桁の値を維持する", profile: &repository.ChunirecProfile{Name: "プレイヤー", Rating: new(16.4), UpdatedAt: time.Date(2026, 10, 11, 0, 0, 0, 0, time.UTC)}, expected: `{"user_id":0,"player_name":"プレイヤー","title":null,"title_rarity":null,"level":0,"rating":16.4,"rating_max":16.4,"classemblem":null,"classemblem_base":null,"is_joined_team":null,"updated_at":"2026-10-11T00:00:00+00:00"}`},
		{name: "レーティング0", profile: &repository.ChunirecProfile{Name: "プレイヤー", Rating: new(0.0), UpdatedAt: time.Date(2026, 10, 11, 0, 0, 0, 0, time.UTC)}, expected: `{"user_id":0,"player_name":"プレイヤー","title":null,"title_rarity":null,"level":0,"rating":0,"rating_max":0,"classemblem":null,"classemblem_base":null,"is_joined_team":null,"updated_at":"2026-10-11T00:00:00+00:00"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			h := newStubChunirecHandler(&stubChunirecUserUsecase{profile: tt.profile}, nil, time.UTC)
			e.GET("/records/profile", h.GetRecordsProfile)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/records/profile?user_name=testuser", nil))
			assert.Equal(t, http.StatusOK, rec.Code)
			assert.JSONEq(t, tt.expected, rec.Body.String())
		})
	}
}
