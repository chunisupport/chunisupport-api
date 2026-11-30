package consolidation

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	apirepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/songbatch"
	"github.com/chunisupport/chunisupport-api/internal/info"

	"github.com/chunisupport/chunisupport-api/internal/domain/songbatch/difficulty"
	"github.com/chunisupport/chunisupport-api/internal/domain/songbatch/entity"
	vo "github.com/chunisupport/chunisupport-api/internal/domain/songbatch/valueobject"
	"github.com/chunisupport/chunisupport-api/internal/infra/songbatch/importer"
	"github.com/chunisupport/chunisupport-api/internal/infra/songbatch/models"
	"github.com/chunisupport/chunisupport-api/internal/infra/songbatch/songchart"
	"github.com/chunisupport/chunisupport-api/internal/utils"

	"github.com/jmoiron/sqlx"
)

// diffIDToDomainDifficultyID はDBのdifficultyIDをドメインのdifficulty.IDに変換します
func diffIDToDomainDifficultyID(id int) difficulty.ID {
	return difficulty.ID(id)
}

// OfficialConsolidator は公式データソースの統合を処理します。
type OfficialConsolidator struct {
	db            apirepo.Executor
	workspace     *songchart.SongChartWorkspace
	data          *importer.OfficialData
	difficultyMap map[string]int
	genreIDByKey  map[string]int
}

// NewOfficialConsolidator は新しいOfficialConsolidatorのインスタンスを生成します。
// マスタ取得に失敗したまま続行すると全楽曲がスキップされ欠損したまま成功扱いになるため、エラーを返します。
func NewOfficialConsolidator(ctx context.Context, db apirepo.Executor, difficultyRepo songbatch.DifficultyRepository, genreRepo songbatch.GenreRepository, workspace *songchart.SongChartWorkspace, data *importer.OfficialData) (*OfficialConsolidator, error) {
	difficultyMap, genreMap, err := loadMasterMaps(ctx, difficultyRepo, genreRepo)
	if err != nil {
		return nil, err
	}

	return &OfficialConsolidator{
		db:            db,
		workspace:     workspace,
		data:          data,
		difficultyMap: difficultyMap,
		genreIDByKey:  genreMap,
	}, nil
}

// Consolidate は公式データをワークスペースへ反映します。
func (c *OfficialConsolidator) Consolidate(ctx context.Context) error {
	if c.data == nil || len(*c.data) == 0 {
		slog.Warn("Official data is empty; skipping consolidation")
		return nil
	}

	existingActiveSongs, err := c.loadActiveOfficialSongs(ctx)
	if err != nil {
		return err
	}

	if err := c.detectMassiveIdxChange(ctx, existingActiveSongs); err != nil {
		return err
	}

	songsToUpsert, seenOfficialIdx := c.prepareSongsForUpsert()
	// 公式データが空でないのに有効楽曲が 0 件なら、マスタ不整合などの異常として失敗させる
	if len(songsToUpsert) == 0 {
		return fmt.Errorf("no valid songs to process from official data (input=%d)", len(*c.data))
	}

	if err := c.bulkUpsertSongs(ctx, songsToUpsert); err != nil {
		return err
	}
	slog.Info("Bulk upserted songs", "count", len(songsToUpsert))

	songIDs, err := FetchSongIDsByOfficialIdx(ctx, c.workspace.DB(), seenOfficialIdx)
	if err != nil {
		return err
	}

	chartsToUpsert := c.prepareChartsForUpsert(songIDs)
	if len(chartsToUpsert) > 0 {
		if err := c.bulkUpsertCharts(ctx, chartsToUpsert); err != nil {
			return err
		}
		slog.Info("Bulk upserted charts", "count", len(chartsToUpsert))
	}

	worldsendChartsToUpsert := c.prepareWorldsendChartsForUpsert(songIDs)
	if len(worldsendChartsToUpsert) > 0 {
		if err := c.bulkUpsertWorldsendCharts(ctx, worldsendChartsToUpsert); err != nil {
			return err
		}
		slog.Info("Bulk upserted worldsend_charts", "count", len(worldsendChartsToUpsert))
	}

	slog.Info("Official data consolidation completed", "songs", len(songsToUpsert))
	return nil
}

func (c *OfficialConsolidator) prepareSongsForUpsert() ([]*models.SongModelForUpsert, map[string]struct{}) {
	var songsToUpsert []*models.SongModelForUpsert
	seenOfficialIdx := make(map[string]struct{})

	for _, officialSong := range *c.data {
		officialID := strings.TrimSpace(officialSong.ID)
		if officialID == "" {
			slog.Warn("Skipping official song without official_idx", "title", officialSong.Title, "artist", officialSong.Artist)
			continue
		}

		genreID := LookupGenreID(c.genreIDByKey, officialSong.Catname)
		if genreID == 0 {
			slog.Warn("Skipping official song with unknown genre", "title", officialSong.Title, "catname", officialSong.Catname)
			continue
		}

		song, err := NewSongFromOfficial(&officialSong, genreID)
		if err != nil {
			slog.Warn("Skipping invalid official song", "title", officialSong.Title, "error", err)
			continue
		}

		songModel := models.FromSongEntityForUpsert(song)
		songModel.Reading = stringPtrIfNotEmpty(officialSong.Reading)
		songModel.IsNew = utils.BoolToInt(strings.TrimSpace(officialSong.Newflag) == "1")
		songsToUpsert = append(songsToUpsert, songModel)
		seenOfficialIdx[officialID] = struct{}{}
	}
	return songsToUpsert, seenOfficialIdx
}

func (c *OfficialConsolidator) bulkUpsertSongs(ctx context.Context, songs []*models.SongModelForUpsert) error {
	query := `
INSERT INTO songs (
	display_id, title, reading, artist, genre_id, official_idx, jacket, is_worldsend, is_new, is_deleted
) VALUES (
	:display_id, :title, :reading, :artist, :genre_id, :official_idx, :jacket, :is_worldsend, :is_new, 0
)
ON CONFLICT(official_idx) DO UPDATE SET
	display_id = excluded.display_id,
	title = excluded.title,
	reading = excluded.reading,
	artist = excluded.artist,
	genre_id = excluded.genre_id,
	jacket = excluded.jacket,
	is_worldsend = excluded.is_worldsend,
	is_new = excluded.is_new
`
	for chunk := range slices.Chunk(songs, info.SongBatchBulkInsertChunkSize) {
		if _, err := sqlx.NamedExecContext(ctx, c.workspace.DB(), query, chunk); err != nil {
			return fmt.Errorf("failed to bulk upsert songs: %w", err)
		}
	}
	return nil
}

// detectMassiveIdxChange は official_idx の大規模変更を検知します。
// 既存楽曲の多くが official_idx でマッチしない場合、エラーを返します。
func (c *OfficialConsolidator) detectMassiveIdxChange(ctx context.Context, existingActiveSongs map[string]int) error {
	var existingSongs []struct {
		ID          int    `db:"id"`
		Title       string `db:"title"`
		Artist      string `db:"artist"`
		OfficialIdx string `db:"official_idx"`
		IsWorldsEnd int    `db:"is_worldsend"`
	}

	if len(existingActiveSongs) < 10 {
		slog.Debug("Skipping idx change detection due to small dataset", "existing_count", len(existingActiveSongs))
		return nil
	}

	idxList := make([]string, 0, len(existingActiveSongs))
	for idx := range existingActiveSongs {
		idxList = append(idxList, idx)
	}

	query, args, err := sqlx.In(`SELECT id, title, artist, official_idx, is_worldsend FROM songs WHERE official_idx IN (?) AND is_deleted = 0`, idxList)
	if err != nil {
		return fmt.Errorf("failed to build query for idx change detection: %w", err)
	}

	if err := c.db.SelectContext(ctx, &existingSongs, c.db.Rebind(query), args...); err != nil {
		return fmt.Errorf("failed to load existing songs for idx change detection: %w", err)
	}

	newOfficialIdxSet := make(map[string]struct{}, len(*c.data))
	newSongsByTitleArtist := make(map[string]string, len(*c.data))

	for _, song := range *c.data {
		officialID := strings.TrimSpace(song.ID)
		if officialID == "" {
			continue
		}
		title := strings.TrimSpace(song.Title)
		artist := strings.TrimSpace(song.Artist)

		isWorldsEnd := strings.TrimSpace(song.WeKanji) != "" || strings.TrimSpace(song.WeStar) != ""
		isWEInt := utils.BoolToInt(isWorldsEnd)

		newOfficialIdxSet[officialID] = struct{}{}
		key := fmt.Sprintf("%s|||%s|||%d", title, artist, isWEInt)
		newSongsByTitleArtist[key] = officialID
	}

	var missingByIdx int
	var matchByTitleArtist int
	var suspiciousChanges []string

	for _, existing := range existingSongs {
		if _, found := newOfficialIdxSet[existing.OfficialIdx]; found {
			continue
		}

		missingByIdx++

		key := fmt.Sprintf("%s|||%s|||%d", existing.Title, existing.Artist, existing.IsWorldsEnd)
		if newIdx, found := newSongsByTitleArtist[key]; found {
			matchByTitleArtist++
			suspiciousChanges = append(suspiciousChanges,
				fmt.Sprintf("  - '%s' by '%s': %s → %s",
					existing.Title, existing.Artist, existing.OfficialIdx, newIdx))
		}
	}

	const absoluteThreshold = 10
	const percentageThreshold = 0.2

	changedPercentage := float64(matchByTitleArtist) / float64(len(existingSongs))

	if matchByTitleArtist >= absoluteThreshold || changedPercentage >= percentageThreshold {
		slog.Error("Massive official_idx change detected",
			"existing_songs", len(existingSongs),
			"missing_by_idx", missingByIdx,
			"match_by_title_artist", matchByTitleArtist,
			"changed_percentage", fmt.Sprintf("%.1f%%", changedPercentage*100))

		if len(suspiciousChanges) > 0 {
			displayCount := min(len(suspiciousChanges), 20)
			slog.Error("Detected official_idx changes (showing first 20):")
			for i := range displayCount {
				slog.Error(suspiciousChanges[i])
			}
			if len(suspiciousChanges) > 20 {
				slog.Error(fmt.Sprintf("  ... and %d more", len(suspiciousChanges)-20))
			}
		}

		return fmt.Errorf(
			"massive official_idx change detected: %d songs (%.1f%%) would have their official_idx changed. "+
				"This requires manual intervention. Please review the changes and run a special migration process if needed",
			matchByTitleArtist, changedPercentage*100)
	}

	if matchByTitleArtist > 0 {
		slog.Warn("Detected minor official_idx changes",
			"count", matchByTitleArtist,
			"percentage", fmt.Sprintf("%.1f%%", changedPercentage*100))
		for _, change := range suspiciousChanges {
			slog.Warn(change)
		}
	}

	return nil
}

func (c *OfficialConsolidator) prepareChartsForUpsert(songIDs map[string]int) []*models.ChartModelForUpsert {
	var chartsToUpsert []*models.ChartModelForUpsert

	levelByDifficultyKey := map[string]func(s *importer.OfficialSong) string{
		"BASIC":    func(s *importer.OfficialSong) string { return s.LevBas },
		"ADVANCED": func(s *importer.OfficialSong) string { return s.LevAdv },
		"EXPERT":   func(s *importer.OfficialSong) string { return s.LevExp },
		"MASTER":   func(s *importer.OfficialSong) string { return s.LevMas },
		"ULTIMA":   func(s *importer.OfficialSong) string { return s.LevUlt },
	}

	for _, song := range *c.data {
		officialID := strings.TrimSpace(song.ID)
		songID, ok := songIDs[officialID]
		if !ok {
			continue
		}

		if DetermineIsWorldsEnd(&song) {
			continue
		}

		for diffName, getLevel := range levelByDifficultyKey {
			levelStr := strings.TrimSpace(getLevel(&song))
			if levelStr == "" {
				continue
			}

			diffID := c.difficultyMap[diffName]
			if diffID == 0 {
				slog.Warn("Unknown difficulty in workspace; skipping official chart", "difficulty", diffName, "song", song.Title)
				continue
			}

			level, err := vo.ParseLevel(levelStr)
			if err != nil {
				slog.Warn("Failed to parse official level", "level", levelStr, "difficulty", diffName, "error", err)
				continue
			}

			chart := entity.NewChart(songID, diffIDToDomainDifficultyID(diffID), level, level.IsConstUnknown())
			chartsToUpsert = append(chartsToUpsert, models.FromChartEntityForUpsert(chart))
		}
	}
	return chartsToUpsert
}

func (c *OfficialConsolidator) bulkUpsertCharts(ctx context.Context, charts []*models.ChartModelForUpsert) error {
	query := `
INSERT INTO charts (song_id, difficulty_id, const, is_const_unknown)
VALUES (:song_id, :difficulty_id, :const, :is_const_unknown)
ON CONFLICT(song_id, difficulty_id) DO UPDATE SET
	const = excluded.const,
	is_const_unknown = excluded.is_const_unknown
`
	for chunk := range slices.Chunk(charts, info.SongBatchBulkInsertChunkSize) {
		if _, err := sqlx.NamedExecContext(ctx, c.workspace.DB(), query, chunk); err != nil {
			return fmt.Errorf("failed to bulk upsert charts: %w", err)
		}
	}
	return nil
}

func (c *OfficialConsolidator) prepareWorldsendChartsForUpsert(songIDs map[string]int) []*models.WorldsEndChartModelForUpsert {
	var chartsToUpsert []*models.WorldsEndChartModelForUpsert

	for _, song := range *c.data {
		officialID := strings.TrimSpace(song.ID)
		songID, ok := songIDs[officialID]
		if !ok {
			continue
		}

		if !DetermineIsWorldsEnd(&song) {
			continue
		}

		weStar, err := vo.ParseWeStarFromOfficial(song.WeStar)
		if err != nil {
			slog.Warn("Failed to parse we_star", "we_star", song.WeStar, "song", song.Title, "error", err)
		}

		weKanji := vo.NewWeKanji(song.WeKanji)
		if !weKanji.IsEmpty() && len([]rune(song.WeKanji)) > 1 {
			slog.Warn("we_kanji longer than 1 character, truncating", "we_kanji", song.WeKanji, "song", song.Title)
		}

		weChart := entity.NewWorldsEndChart(songID, weStar, weKanji)
		chartsToUpsert = append(chartsToUpsert, models.FromWorldsEndChartEntityForUpsert(weChart))
	}

	return chartsToUpsert
}

func (c *OfficialConsolidator) bulkUpsertWorldsendCharts(ctx context.Context, charts []*models.WorldsEndChartModelForUpsert) error {
	query := `
INSERT INTO worldsend_charts (song_id, level_star, attribute)
VALUES (:song_id, :level_star, :attribute)
ON CONFLICT(song_id) DO UPDATE SET
	level_star = excluded.level_star,
	attribute = excluded.attribute
`
	for chunk := range slices.Chunk(charts, info.SongBatchBulkInsertChunkSize) {
		if _, err := sqlx.NamedExecContext(ctx, c.workspace.DB(), query, chunk); err != nil {
			return fmt.Errorf("failed to bulk upsert worldsend charts: %w", err)
		}
	}
	return nil
}

func stringPtrIfNotEmpty(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return new(trimmed)
}

func (c *OfficialConsolidator) loadActiveOfficialSongs(ctx context.Context) (map[string]int, error) {
	type songRecord struct {
		ID          int    `db:"id"`
		OfficialIdx string `db:"official_idx"`
	}

	var rows []songRecord
	// MySQL から既存曲データを読み込む(workspace ではなく本番データを対象にする)
	query := `SELECT id, official_idx FROM songs WHERE is_deleted = 0 AND official_idx IS NOT NULL`

	if err := c.db.SelectContext(ctx, &rows, query); err != nil {
		return nil, fmt.Errorf("failed to load active MySQL songs: %w", err)
	}

	result := make(map[string]int, len(rows))
	for _, row := range rows {
		key := strings.TrimSpace(row.OfficialIdx)
		if key == "" {
			continue
		}
		result[key] = row.ID
	}

	return result, nil
}

func loadDifficultyMap(ctx context.Context, repo songbatch.DifficultyRepository) (map[string]int, error) {
	difficulties, err := repo.FindAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to query difficulties: %w", err)
	}

	result := make(map[string]int)
	for _, d := range difficulties {
		result[strings.ToUpper(d.Name)] = d.ID
	}

	return result, nil
}

// loadMasterMaps は難易度とジャンルのマスタを読み込みます。
func loadMasterMaps(ctx context.Context, difficultyRepo songbatch.DifficultyRepository, genreRepo songbatch.GenreRepository) (map[string]int, map[string]int, error) {
	difficultyMap, err := loadDifficultyMap(ctx, difficultyRepo)
	if err != nil {
		return nil, nil, err
	}
	genreMap, err := loadGenreMap(ctx, genreRepo)
	if err != nil {
		return nil, nil, err
	}
	return difficultyMap, genreMap, nil
}

func loadGenreMap(ctx context.Context, repo songbatch.GenreRepository) (map[string]int, error) {
	genres, err := repo.FindAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to query genres: %w", err)
	}

	result := make(map[string]int)
	for _, g := range genres {
		result[strings.ToUpper(g.Name)] = g.ID
	}

	return result, nil
}
