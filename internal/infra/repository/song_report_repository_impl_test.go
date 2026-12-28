package repository

import (
	"context"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/displayid"
	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSongReportRepositoryMySQL_報告の追加から削除まで(t *testing.T) {
	// Given: 通常譜面（MASTER, ノーツ数2017）と WORLD'S END 譜面（ノーツ数未登録・譜面製作者あり）
	db := mysqltest.NewDatabase(t, "")
	ctx := context.Background()
	seedUsers(t, db, 1)
	seedCharts(t, db, 10)
	seedWorldsendCharts(t, db, 20)
	_, err := db.Exec(`UPDATE charts SET notes = 2017 WHERE id = 10`)
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE worldsend_charts SET notes_designer = '作者' WHERE id = 20`)
	require.NoError(t, err)
	repo := NewSongReportRepository(db)
	reporter := 1
	reports := []*entity.SongReport{}
	for _, args := range []struct {
		id, field, value   string
		chartID, wsChartID *int
		reporter           *int
	}{
		{id: "00000000000000a1", field: "notes", value: "2018", chartID: new(10), reporter: &reporter},
		{id: "00000000000000a2", field: "title", value: "新しい楽曲名", reporter: &reporter},
		{id: "00000000000000a3", field: "notes_designer", value: "新しい作者", wsChartID: new(20)},
	} {
		report, err := entity.RestoreSongReport(args.id, 10, args.chartID, args.wsChartID, args.field, new("報告時の値"), args.value, args.reporter)
		require.NoError(t, err)
		if args.wsChartID != nil {
			report.SongID = 20
		}
		reports = append(reports, report)
	}

	// When
	for _, report := range reports {
		require.NoError(t, repo.Create(ctx, report))
	}
	summaries, err := repo.FindAllSummaries(ctx)

	// Then: 項目に対応する現在の登録値と報告者のユーザー名、通常譜面だけ難易度名を返す
	require.NoError(t, err)
	require.Len(t, summaries, 3)
	byID := map[string]*domainrepo.SongReportSummary{}
	for _, summary := range summaries {
		byID[summary.Report.DisplayID.String()] = summary
	}
	assert.Equal(t, new("2017"), byID["00000000000000a1"].CurrentValue)
	assert.Equal(t, new("MASTER"), byID["00000000000000a1"].Difficulty)
	assert.Equal(t, &reporter, byID["00000000000000a1"].Report.ReporterUserID)
	assert.Equal(t, new("user1"), byID["00000000000000a1"].ReporterUsername)
	assert.Equal(t, new("楽曲10"), byID["00000000000000a2"].CurrentValue)
	assert.Nil(t, byID["00000000000000a2"].Difficulty)
	assert.Equal(t, new("作者"), byID["00000000000000a3"].CurrentValue)
	assert.Nil(t, byID["00000000000000a3"].Difficulty)
	assert.True(t, byID["00000000000000a3"].Report.IsWorldsend)
	assert.Nil(t, byID["00000000000000a3"].Report.ReporterUserID)
	assert.Nil(t, byID["00000000000000a3"].ReporterUsername)
	assert.Equal(t, "楽曲20", byID["00000000000000a3"].SongTitle)

	// When / Then: ロックして取得すると、採用に使う楽曲の表示用IDを復元する
	target := displayid.DisplayID("00000000000000a1")
	locked, err := repo.FindByDisplayIDForUpdate(ctx, db, target)
	require.NoError(t, err)
	assert.Equal(t, "000000000000000a", locked.SongDisplayID)
	assert.Equal(t, new(10), locked.ChartID)
	assert.Equal(t, new("報告時の値"), locked.ReportedValue)

	// When / Then: 削除後は存在しない報告として扱う
	require.NoError(t, repo.Delete(ctx, db, target))
	assert.ErrorIs(t, repo.Delete(ctx, db, target), domainrepo.ErrSongReportNotFound)
	_, err = repo.FindByDisplayIDForUpdate(ctx, db, target)
	assert.ErrorIs(t, err, domainrepo.ErrSongReportNotFound)
}
