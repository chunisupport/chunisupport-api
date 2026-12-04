package chartconstantresearch

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSender_Send(t *testing.T) {
	tests := []struct {
		name string
		// Given
		status int
		// Then
		wantErr bool
	}{
		{name: "2xxなら成功", status: http.StatusOK},
		{name: "2xx以外ならエラー", status: http.StatusInternalServerError, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			var gotMethod, gotContentType, gotBody string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotMethod = r.Method
				gotContentType = r.Header.Get("Content-Type")
				body, _ := io.ReadAll(r.Body)
				gotBody = string(body)
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(`{"updated":0}`))
			}))
			t.Cleanup(server.Close)
			sender := newSender(server.URL, server.Client())

			// When
			err := sender.Send(context.Background(), usecase.ChartConstantResearchSubmission{
				PlayerID: "id",
				Best:     []usecase.ChartConstantResearchChart{{Idx: 10, Difficulty: 3, Score: 1000000}},
				New:      []usecase.ChartConstantResearchChart{},
			})

			// Then
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, http.MethodPost, gotMethod)
			assert.Equal(t, "application/json", gotContentType)
			assert.JSONEq(t, `{"playerId":"id","best":[[10,3,1000000]],"new":[]}`, gotBody)
		})
	}
}
