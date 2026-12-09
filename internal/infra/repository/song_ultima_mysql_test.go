package repository_test

import (
	"context"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/master"
	infrarepo "github.com/chunisupport/chunisupport-api/internal/infra/repository"
	"github.com/chunisupport/chunisupport-api/internal/infra/transaction"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type ultimaSongMasters struct{}

func (ultimaSongMasters) SongMasters() *masterdata.SongMasters {
	return &masterdata.SongMasters{
		Genres: map[string]master.Genre{"テストジャンル": {ID: 1}},
		Difficulties: map[string]master.ChartDifficulty{
			"ULTIMA": {ID: entity.DifficultyIDUltima},
			"EXPERT": {ID: entity.DifficultyIDExpert},
		},
	}
}

func TestUltimaChartMySQL_追加_再取得_編集_参照拒否_削除(t *testing.T) {
	ctx := context.Background()
	db := setupSongLockConcurrencyMySQL(t)
	repo := infrarepo.NewSongRepository(db)
	catalog := infrarepo.NewSongCatalogProvider(db)
	uc := usecase.NewSongUsecaseWithCascadeDelete(repo, ultimaSongMasters{}, transaction.NewTransactionManager(db), db, nil, nil, catalog)
	displayID := songLockDisplayID(1)

	before, err := catalog.Snapshot(ctx)
	require.NoError(t, err)
	update := &usecase.UpdateSongInput{
		DisplayID: displayID,
		Title:     "編集した楽曲",
		Artist:    "作曲者",
		Genre:     new("テストジャンル"),
		Charts: map[string]*usecase.UpdateChartInput{
			"ULTIMA": {Const: 14.5, IsConstUnknown: true, Notes: new(1000), NotesDesigner: new("作譜者")},
		},
	}

	// 明示的に追加しなければ既存 API は未登録譜面を拒否します。
	require.ErrorIs(t, uc.UpdateSongs(ctx, []*usecase.UpdateSongInput{update}), entity.ErrChartNotFound)
	update.CreateUltima = true
	update.Charts["EXPERT"] = &usecase.UpdateChartInput{Const: 13.0}
	require.ErrorIs(t, uc.UpdateSongs(ctx, []*usecase.UpdateSongInput{update}), entity.ErrChartNotFound)
	delete(update.Charts, "EXPERT")

	require.NoError(t, uc.UpdateSongs(ctx, []*usecase.UpdateSongInput{update}))
	added, err := uc.GetSongByDisplayID(ctx, displayID, nil)
	require.NoError(t, err)
	assert.Equal(t, update.Title, added.Title)
	require.Len(t, added.Charts, 2)
	ultima := added.Charts[1]
	assert.Equal(t, entity.DifficultyIDUltima, ultima.DifficultyID)
	assert.Equal(t, 14.5, ultima.Const.Float64())
	assert.True(t, ultima.IsConstUnknown)
	require.NotNil(t, ultima.Notes)
	assert.Equal(t, 1000, int(*ultima.Notes))
	assert.Equal(t, new("作譜者"), ultima.NotesDesigner)

	afterAdd, err := catalog.Snapshot(ctx)
	require.NoError(t, err)
	assert.NotEqual(t, before.Revision(), afterAdd.Revision())
	require.ErrorIs(t, uc.UpdateSongs(ctx, []*usecase.UpdateSongInput{update}), entity.ErrUltimaAlreadyExists)

	update.CreateUltima = false
	update.Charts["ULTIMA"].Const = 14.7
	require.NoError(t, uc.UpdateSongs(ctx, []*usecase.UpdateSongInput{update}))
	edited, err := uc.GetSongByDisplayID(ctx, displayID, nil)
	require.NoError(t, err)
	require.Len(t, edited.Charts, 2)
	assert.Equal(t, ultima.ID, edited.Charts[1].ID)
	assert.Equal(t, 14.7, edited.Charts[1].Const.Float64())

	_, err = db.Exec("INSERT INTO courses (id, display_id, official_idx, name, course_class_id) VALUES (1, 'abcdef0123456789', '100', 'コース', 1)")
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO course_tracks (course_id, track_no, selection_type) VALUES (1, 1, 'FIXED')")
	require.NoError(t, err)

	for _, tt := range []struct {
		name   string
		insert string
		remove string
	}{
		{"スコア", "INSERT INTO player_records (player_id, chart_id, score, slot_id) VALUES (1, ?, 900000, 1)", "DELETE FROM player_records"},
		{"成績履歴", "INSERT INTO player_record_histories (player_id, chart_id, score, clear_lamp_id, combo_lamp_id, full_chain_id, updated_at) VALUES (1, ?, 900000, 1, 1, 1, CURRENT_TIMESTAMP)", "DELETE FROM player_record_histories"},
		{"プレイログ", "INSERT INTO player_play_logs (player_id, play_order, chart_id, difficulty_id, score, clear_lamp_id, combo_lamp_id, full_chain_id, played_at) VALUES (1, 0, ?, 5, 900000, 1, 1, 1, CURRENT_TIMESTAMP)", "DELETE FROM player_play_logs"},
		{"コース参照", "INSERT INTO course_track_charts (course_id, track_no, chart_id) VALUES (1, 1, ?)", "DELETE FROM course_track_charts"},
		{"ULTIMA未解禁", "INSERT INTO player_locked_songs (player_id, song_id, is_ultima) SELECT 1, song_id, TRUE FROM charts WHERE id = ?", "DELETE FROM player_locked_songs"},
	} {
		t.Run(tt.name+"があると削除を拒否する", func(t *testing.T) {
			_, err := db.Exec(tt.insert, ultima.ID)
			require.NoError(t, err)
			t.Cleanup(func() {
				_, err := db.Exec(tt.remove)
				assert.NoError(t, err)
			})
			require.ErrorIs(t, uc.DeleteUltimaChart(ctx, displayID), domainrepo.ErrUltimaInUse)
			song, err := uc.GetSongByDisplayID(ctx, displayID, nil)
			require.NoError(t, err)
			assert.True(t, song.HasDifficultyChart(entity.DifficultyIDUltima))
		})
	}

	beforeDelete, err := catalog.Snapshot(ctx)
	require.NoError(t, err)
	require.NoError(t, uc.DeleteUltimaChart(ctx, displayID))
	deleted, err := uc.GetSongByDisplayID(ctx, displayID, nil)
	require.NoError(t, err)
	require.Len(t, deleted.Charts, 1)
	assert.Equal(t, entity.DifficultyIDMaster, deleted.Charts[0].DifficultyID)
	assert.Equal(t, update.Title, deleted.Title)
	assert.ErrorIs(t, uc.DeleteUltimaChart(ctx, displayID), entity.ErrChartNotFound)
	afterDelete, err := catalog.Snapshot(ctx)
	require.NoError(t, err)
	assert.NotEqual(t, beforeDelete.Revision(), afterDelete.Revision())

	require.NoError(t, uc.DeleteSong(ctx, displayID))
	update.CreateUltima = true
	require.ErrorIs(t, uc.UpdateSongs(ctx, []*usecase.UpdateSongInput{update}), domainrepo.ErrSongNotFound)
}
