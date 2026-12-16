package api_internal

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubMissingNotesChartUsecase struct {
	charts []usecase.MissingNotesChartOutput
	err    error
}

func (s *stubMissingNotesChartUsecase) List(ctx context.Context) ([]usecase.MissingNotesChartOutput, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.charts, nil
}

func TestMissingNotesChartHandler_List(t *testing.T) {
	t.Run("ノーツ数不足譜面の一覧をno-storeヘッダー付きで返す", func(t *testing.T) {
		// Given
		e := echo.New()
		h := NewMissingNotesChartHandler(&stubMissingNotesChartUsecase{
			charts: []usecase.MissingNotesChartOutput{
				{JacketImgID: "abc123", Difficulty: "MASTER"},
				{JacketImgID: "we999", Difficulty: "WORLDSEND"},
			},
		})
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/internal/player-data/missing-notes-charts", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		// When
		err := h.List(c)

		// Then
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "no-store", rec.Header().Get(echo.HeaderCacheControl))

		var body struct {
			Charts []struct {
				JacketImgID string `json:"jacket_img_id"`
				Difficulty  string `json:"difficulty"`
			} `json:"charts"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		require.Len(t, body.Charts, 2)
		assert.Equal(t, "abc123", body.Charts[0].JacketImgID)
		assert.Equal(t, "MASTER", body.Charts[0].Difficulty)
		assert.Equal(t, "we999", body.Charts[1].JacketImgID)
		assert.Equal(t, "WORLDSEND", body.Charts[1].Difficulty)
	})

	t.Run("対象が0件でもchartsを空配列として返す", func(t *testing.T) {
		// Given
		e := echo.New()
		h := NewMissingNotesChartHandler(&stubMissingNotesChartUsecase{charts: nil})
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/internal/player-data/missing-notes-charts", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		// When
		err := h.List(c)

		// Then
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"charts":[]}`, rec.Body.String())
	})

	t.Run("ユースケースのエラーをAPIErrorに変換して原因エラーを保持する", func(t *testing.T) {
		// Given
		e := echo.New()
		h := NewMissingNotesChartHandler(&stubMissingNotesChartUsecase{err: context.Canceled})
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/internal/player-data/missing-notes-charts", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		// When
		err := h.List(c)

		// Then
		var apiErr *apierror.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.True(t, errors.Is(err, context.Canceled))
	})
}
