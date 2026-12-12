package usecase

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/songbatch"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type songBatchDatasourceRepositoryStub struct {
	found   []*entity.SongBatchDatasource
	findErr error
	saveErr error
	saved   []entity.SongBatchDatasource
}

func (r *songBatchDatasourceRepositoryStub) FindAll(context.Context) ([]*entity.SongBatchDatasource, error) {
	return r.found, r.findErr
}

func (r *songBatchDatasourceRepositoryStub) FindByType(_ context.Context, sourceType songbatch.DataSourceType) (*entity.SongBatchDatasource, error) {
	if r.findErr != nil {
		return nil, r.findErr
	}
	for _, ds := range r.found {
		if ds.Type == sourceType {
			copied := *ds
			return &copied, nil
		}
	}
	return nil, repository.ErrSongBatchDatasourceNotFound
}

func (r *songBatchDatasourceRepositoryStub) Save(_ context.Context, datasource *entity.SongBatchDatasource) error {
	r.saved = append(r.saved, *datasource)
	return r.saveErr
}

func TestSongBatchDatasourceUsecase_Update(t *testing.T) {
	before := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	now := time.Date(2026, 12, 7, 1, 2, 3, 456789123, time.FixedZone("JST", 9*60*60))
	nowUTC := now.UTC().Truncate(time.Microsecond)
	findErr := errors.New("find failed")
	corruptedErr := fmt.Errorf("%w: mainframe: %w", repository.ErrSongBatchDatasourceCorrupted, entity.ErrSongBatchDatasourceLocationInvalid)
	saveErr := errors.New("save failed")
	tests := []struct {
		name string
		// Given
		findErr error
		saveErr error
		// When
		sourceType songbatch.DataSourceType
		enabled    bool
		location   string
		// Then
		want      *entity.SongBatchDatasource
		wantErr   error
		wantSaves int
	}{
		{
			name: "取得先を変えて止めると保存する", sourceType: songbatch.DataSourceMainframe, enabled: false, location: "new-sheet",
			want:      &entity.SongBatchDatasource{Type: songbatch.DataSourceMainframe, Enabled: false, Location: "new-sheet", UpdatedByUserID: new(10), UpdatedAt: nowUTC},
			wantSaves: 1,
		},
		{
			name: "内容が同じなら保存しない", sourceType: songbatch.DataSourceMainframe, enabled: true, location: "old-sheet",
			want: &entity.SongBatchDatasource{Type: songbatch.DataSourceMainframe, Enabled: true, Location: "old-sheet", UpdatedAt: before},
		},
		{
			name: "未設定の取得先を空のまま保存しようとするとエラー", sourceType: songbatch.DataSourceOfficial, enabled: true, location: "",
			wantErr: entity.ErrSongBatchDatasourceLocationInvalid,
		},
		{
			name: "不正な取得先は保存しない", sourceType: songbatch.DataSourceMainframe, enabled: true, location: "a/b",
			wantErr: entity.ErrSongBatchDatasourceLocationInvalid,
		},
		{
			name: "設定の行がないデータソースはエラー", sourceType: songbatch.DataSourceOtogeDb, enabled: true, location: "https://example.com/a.json",
			wantErr: repository.ErrSongBatchDatasourceNotFound,
		},
		{
			name: "保存済みの行が壊れていても正しい値で上書きできる", findErr: corruptedErr, sourceType: songbatch.DataSourceMainframe, enabled: true, location: "new-sheet",
			want:      &entity.SongBatchDatasource{Type: songbatch.DataSourceMainframe, Enabled: true, Location: "new-sheet", UpdatedByUserID: new(10), UpdatedAt: nowUTC},
			wantSaves: 1,
		},
		{
			name: "保存済みの行が壊れていても取得先を未設定のまま止められる", findErr: corruptedErr, sourceType: songbatch.DataSourceMainframe, enabled: false, location: "",
			want:      &entity.SongBatchDatasource{Type: songbatch.DataSourceMainframe, Enabled: false, UpdatedByUserID: new(10), UpdatedAt: nowUTC},
			wantSaves: 1,
		},
		{
			name: "保存済みの行が壊れていても不正な値では上書きしない", findErr: corruptedErr, sourceType: songbatch.DataSourceMainframe, enabled: true, location: "a/b",
			wantErr: entity.ErrSongBatchDatasourceLocationInvalid,
		},
		{name: "読み込みに失敗したらエラーを返す", findErr: findErr, sourceType: songbatch.DataSourceMainframe, enabled: true, location: "new-sheet", wantErr: findErr},
		{name: "保存に失敗したらエラーを返す", saveErr: saveErr, sourceType: songbatch.DataSourceMainframe, enabled: true, location: "new-sheet", wantErr: saveErr, wantSaves: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := &songBatchDatasourceRepositoryStub{
				found: []*entity.SongBatchDatasource{
					{Type: songbatch.DataSourceOfficial, Enabled: true, UpdatedAt: before},
					{Type: songbatch.DataSourceMainframe, Enabled: true, Location: "old-sheet", UpdatedAt: before},
				},
				findErr: tt.findErr,
				saveErr: tt.saveErr,
			}
			uc := &SongBatchDatasourceUsecase{repo: repo, clock: fixedClock{now: now}, logger: slog.New(slog.NewTextHandler(io.Discard, nil))}

			// When
			got, err := uc.Update(context.Background(), 10, tt.sourceType, tt.enabled, tt.location)

			// Then
			require.Len(t, repo.saved, tt.wantSaves)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
