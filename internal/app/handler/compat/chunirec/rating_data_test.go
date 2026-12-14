package chunirec

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/chartconstant"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/master"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/score"
	"github.com/chunisupport/chunisupport-api/internal/infra/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newRatingRecord は定数14.7・MASTER・CLEAR/FULL COMBOの枠レコードを作ります。
func newRatingRecord(t *testing.T, id string, value uint32, updatedAt time.Time) *usecase.PlayerRecordOutput {
	t.Helper()
	recordScore, err := score.NewScore(value)
	require.NoError(t, err)
	constant, err := chartconstant.NewChartConstant(14.7)
	require.NoError(t, err)
	genreID := 1
	return &usecase.PlayerRecordOutput{PlayerRecord: &entity.PlayerRecord{
		Score:           recordScore,
		UpdatedAt:       updatedAt,
		Chart:           &entity.Chart{Const: constant},
		Song:            &entity.Song{DisplayID: id, Title: "楽曲" + id, GenreID: &genreID},
		ClearLamp:       &master.ClearLampType{Name: "CLEAR"},
		ComboLamp:       &master.ComboLampType{Name: "FULL COMBO"},
		ChartDifficulty: &master.ChartDifficulty{Name: "MASTER"},
	}}
}

func ratingRecordJSON(id string, value uint32, rating float64) string {
	return fmt.Sprintf(`{"id":%q,"diff":"MAS","level":14.5,"title":"楽曲%s","const":14.7,"score":%d,"rating":%v,"is_const_unknown":false,"is_clear":true,"is_fullcombo":true,"is_alljustice":false,"is_fullchain":false,"genre":"POPS&ANIME","updated_at":"2026-10-03T12:04:05+0900","is_played":true}`, id, id, value, rating)
}

// nulls は件数に満たない枠を埋める null を、先頭のカンマ付きで返します。
func nulls(count int) string {
	return strings.Repeat(",null", count)
}

func TestChunirecHandler_GetRecordsRatingData(t *testing.T) {
	updatedAt := time.Date(2026, 10, 3, 3, 4, 5, 0, time.UTC)
	tests := []struct {
		name string
		// Given
		ratingView *usecase.UserProfileRatingViewOutput
		// Then
		expected string
	}{
		{
			name: "現行の枠をchunirecの形へ詰め、RECENT枠はnullで形だけ残す",
			ratingView: &usecase.UserProfileRatingViewOutput{
				Player: &usecase.UserPlayerOutput{Player: &entity.Player{BestAverageRating: new(17.1234), NewAverageRating: new(16.5)}},
				Records: &usecase.UserRatingRecordOutput{
					Best: []*usecase.PlayerRecordOutput{newRatingRecord(t, "b1", 1008000, updatedAt)},
					BestCandidate: []*usecase.PlayerRecordOutput{
						newRatingRecord(t, "c1", 1007000, updatedAt),
						// SSSちょうどは best_candidate_sss から除く境界値
						newRatingRecord(t, "c2", 1007500, updatedAt),
					},
					New: []*usecase.PlayerRecordOutput{newRatingRecord(t, "n1", 1007000, updatedAt)},
				},
			},
			expected: `{` +
				`"best":{"value":17.1234,"entries":[` + ratingRecordJSON("b1", 1008000, 16.75) + nulls(29) + `]},` +
				`"recent":{"value":null,"entries":[null` + nulls(9) + `]},` +
				`"best_candidate":{"entries":[` + ratingRecordJSON("c1", 1007000, 16.6) + `,` + ratingRecordJSON("c2", 1007500, 16.7) + `]},` +
				`"best_candidate_sss":{"entries":[` + ratingRecordJSON("c1", 1007000, 16.6) + `]},` +
				`"best_outside":{"entries":[` + ratingRecordJSON("c1", 1007000, 16.6) + `,` + ratingRecordJSON("c2", 1007500, 16.7) + `]},` +
				`"new":{"value":16.5,"entries":[` + ratingRecordJSON("n1", 1007000, 16.6) + nulls(19) + `]},` +
				`"new_candidate":{"entries":[]}` +
				`}`,
		},
		{
			name: "SSSを達成してもBEST枠の下限を超えない候補はbest_candidate_sssに含めない",
			ratingView: &usecase.UserProfileRatingViewOutput{
				Player: &usecase.UserPlayerOutput{Player: &entity.Player{BestAverageRating: new(16.7), NewAverageRating: new(16.5)}},
				Records: &usecase.UserRatingRecordOutput{
					// BEST枠の下限は定数14.7のSSS相当の16.70で、同じ定数の候補はSSSを取っても超えない
					Best:          slices.Repeat([]*usecase.PlayerRecordOutput{newRatingRecord(t, "b1", 1007500, updatedAt)}, 30),
					BestCandidate: []*usecase.PlayerRecordOutput{newRatingRecord(t, "c1", 1007000, updatedAt)},
				},
			},
			expected: `{` +
				`"best":{"value":16.7,"entries":[` + ratingRecordJSON("b1", 1007500, 16.7) + strings.Repeat(","+ratingRecordJSON("b1", 1007500, 16.7), 29) + `]},` +
				`"recent":{"value":null,"entries":[null` + nulls(9) + `]},` +
				`"best_candidate":{"entries":[` + ratingRecordJSON("c1", 1007000, 16.6) + `]},` +
				`"best_candidate_sss":{"entries":[]},` +
				`"best_outside":{"entries":[` + ratingRecordJSON("c1", 1007000, 16.6) + `]},` +
				`"new":{"value":16.5,"entries":[null` + nulls(19) + `]},` +
				`"new_candidate":{"entries":[]}` +
				`}`,
		},
		{
			name:       "プレイヤー未連携では平均値がnullで各枠がnullまたは空になる",
			ratingView: &usecase.UserProfileRatingViewOutput{},
			expected: `{` +
				`"best":{"value":null,"entries":[null` + nulls(29) + `]},` +
				`"recent":{"value":null,"entries":[null` + nulls(9) + `]},` +
				`"best_candidate":{"entries":[]},` +
				`"best_candidate_sss":{"entries":[]},` +
				`"best_outside":{"entries":[]},` +
				`"new":{"value":null,"entries":[null` + nulls(19) + `]},` +
				`"new_candidate":{"entries":[]}` +
				`}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			query := &stubChunirecUserUsecase{ratingView: tt.ratingView}
			cache := &masterdata.Cache{GenreNamesByID: map[int]string{1: "POPS & ANIME"}}
			e := echo.New()
			e.GET("/records/rating_data", newStubChunirecHandler(query, cache, time.FixedZone("Asia/Tokyo", 9*60*60)).GetRecordsRatingData)
			rec := httptest.NewRecorder()

			// When
			e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/records/rating_data?user_name=testuser", nil))

			// Then
			assert.Equal(t, http.StatusOK, rec.Code)
			assert.JSONEq(t, tt.expected, rec.Body.String())
			assert.Equal(t, "testuser", query.username)
		})
	}
}
