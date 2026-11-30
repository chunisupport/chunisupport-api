package repository

import (
	"context"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/songcatalog"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/chartconstant"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

// fixedSongCatalogProvider は固定の楽曲カタログを返す SongCatalogProvider です。
type fixedSongCatalogProvider struct {
	catalog *songcatalog.Catalog
}

func (p fixedSongCatalogProvider) Snapshot(context.Context) (*songcatalog.Catalog, error) {
	return p.catalog, nil
}

func (p fixedSongCatalogProvider) Refresh(context.Context) error {
	return nil
}

func TestBestSlotRankingQueryService_List_割合順で楽曲情報を一括結合する(t *testing.T) {
	// Given
	db, err := sqlx.Open("sqlite", ":memory:")
	require.NoError(t, err)
	defer db.Close()

	newSong := func(id int, displayID, title string, chartID int, value float64, isConstUnknown, isDeleted bool) *entity.Song {
		constant, err := chartconstant.NewChartConstant(value)
		require.NoError(t, err)
		return &entity.Song{ID: id, DisplayID: displayID, Title: title, IsDeleted: isDeleted, Charts: []*entity.Chart{
			{ID: chartID, SongID: id, DifficultyID: entity.DifficultyIDMaster, Const: constant, IsConstUnknown: isConstUnknown},
		}}
	}
	// 譜面105はWORLD'S END譜面としてカタログの通常楽曲に含まれない
	catalog := songcatalog.New(1, []*entity.Song{
		newSong(1, "0000000000000001", "楽曲A", 101, 14.8, false, false),
		newSong(2, "0000000000000002", "楽曲B", 102, 14.7, true, false),
		newSong(3, "0000000000000003", "楽曲C", 103, 14.9, false, false),
		newSong(4, "0000000000000004", "削除済み", 104, 15.0, false, true),
	}, nil, nil)
	_, err = db.Exec(`
		CREATE TABLE chart_best_slot_stats_by_rating_band (
			chart_id INTEGER, rating_band_id INTEGER, best_player_count INTEGER,
			eligible_player_count INTEGER, best_player_percentage REAL
		);
		CREATE TABLE chart_stats_by_rating_band (
			chart_id INTEGER, rating_band_id INTEGER, average_score REAL
		);
		INSERT INTO chart_best_slot_stats_by_rating_band VALUES
			(104, 22, 20, 40, 50.0),
			(105, 22, 20, 40, 50.0),
			(101, 22, 10, 40, 25.0),
			(103, 22, 10, 40, 25.0),
			(102, 22, 8, 40, 20.0);
		INSERT INTO chart_stats_by_rating_band VALUES
			(101, 22, 1007500.5),
			(103, 21, 999999.0),
			(102, 22, 1005000.0);
	`)
	require.NoError(t, err)

	service := NewBestSlotRankingQueryService(db, fixedSongCatalogProvider{catalog: catalog})

	// When
	page, err := service.List(context.Background(), 22, nil, 2)

	// Then
	require.NoError(t, err)
	assert.Equal(t, 40, page.EligiblePlayerCount)
	require.Len(t, page.Items, 2)
	assert.Equal(t, "0000000000000001", page.Items[0].SongDisplayID)
	assert.Equal(t, "楽曲A", page.Items[0].SongTitle)
	assert.Equal(t, 1, page.Items[0].Rank)
	require.NotNil(t, page.Items[0].AverageScore)
	assert.Equal(t, 1007500.5, *page.Items[0].AverageScore)
	assert.Equal(t, "0000000000000003", page.Items[1].SongDisplayID)
	assert.Equal(t, 2, page.Items[1].Rank)
	assert.Nil(t, page.Items[1].AverageScore)
	require.NotNil(t, page.NextCursor)
	assert.Equal(t, "0000000000000003", page.NextCursor.SongDisplayID)
	assert.Equal(t, "MASTER", page.NextCursor.Difficulty)

	// When: 次ページ
	next, err := service.List(context.Background(), 22, page.NextCursor, 2)

	// Then
	require.NoError(t, err)
	require.Len(t, next.Items, 1)
	assert.Equal(t, "0000000000000002", next.Items[0].SongDisplayID)
	assert.Nil(t, next.NextCursor)
	var _ domainrepo.BestSlotRankingQueryService = service
}
