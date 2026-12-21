package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/service"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/chartconstant"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/notes"
	"github.com/jmoiron/sqlx"
)

// songRepository は SongRepository の実装です。
type songRepository struct {
	db *sqlx.DB
}

// NewSongRepository は SongRepository の実装を生成します。
func NewSongRepository(db *sqlx.DB) repository.SongRepository {
	return &songRepository{db: db}
}

// songRow はDBから取得する楽曲データの行を表します。
type songRow struct {
	ID             int        `db:"id"`
	DisplayID      string     `db:"display_id"`
	Title          string     `db:"title"`
	WikiPageTitle  *string    `db:"wiki_page_title"`
	Reading        *string    `db:"reading"`
	Artist         string     `db:"artist"`
	GenreID        *int       `db:"genre_id"`
	BPM            *int       `db:"bpm"`
	ReleasedAt     *time.Time `db:"released_at"`
	OfficialIdx    string     `db:"official_idx"`
	Jacket         *string    `db:"jacket"`
	IsWorldsend    bool       `db:"is_worldsend"`
	IsNew          bool       `db:"is_new"`
	NameFolderCode string     `db:"name_folder_code"`
	UnlockRequired bool       `db:"unlock_required"`
	IsDeleted      bool       `db:"is_deleted"`
	UpdatedAt      *time.Time `db:"updated_at"`
}

// chartRow はDBから取得する譜面データの行を表します。
type chartRow struct {
	ID             int        `db:"id"`
	SongID         int        `db:"song_id"`
	DifficultyID   int        `db:"difficulty_id"`
	Const          float64    `db:"const"`
	IsConstUnknown bool       `db:"is_const_unknown"`
	Notes          *int       `db:"notes"`
	NotesDesigner  *string    `db:"notes_designer"`
	UpdatedAt      *time.Time `db:"updated_at"`
}

// FindAllExcludingWorldsend はWORLD'S END以外の全楽曲を取得します。
// includeDeletedがfalseの場合、削除済み楽曲は除外されます。
// N+1問題を回避するため、楽曲と譜面を別々のクエリで取得し、メモリ上で結合します。
func (r *songRepository) FindAllExcludingWorldsend(ctx context.Context, exec repository.Executor, includeDeleted bool) ([]*entity.Song, error) {
	songsQuery := `
		SELECT songs.id, display_id, title, wiki_page_title, reading, artist, genre_id, bpm, released_at, official_idx, jacket, is_worldsend, is_new, unlock_required, is_deleted, updated_at, name_folders.code AS name_folder_code
		FROM songs
		INNER JOIN name_folders ON name_folders.id = songs.name_folder_id
		WHERE is_worldsend = 0`
	if !includeDeleted {
		songsQuery += ` AND is_deleted = 0`
	}
	songsQuery += `
		ORDER BY songs.id
	`
	var songRows []songRow
	if err := exec.SelectContext(ctx, &songRows, songsQuery); err != nil {
		return nil, err
	}

	if len(songRows) == 0 {
		return []*entity.Song{}, nil
	}

	songIDs := make([]int, len(songRows))
	songIDToIndex := make(map[int]int, len(songRows))
	for i, s := range songRows {
		songIDs[i] = s.ID
		songIDToIndex[s.ID] = i
	}

	// 3. 該当する楽曲の譜面を一括取得（N+1問題回避）
	chartsQuery, args, err := sqlx.In(`
		SELECT id, song_id, difficulty_id, const, is_const_unknown, notes, notes_designer, updated_at
		FROM charts
		WHERE song_id IN (?)
		ORDER BY song_id, difficulty_id
	`, songIDs)
	if err != nil {
		return nil, err
	}
	chartsQuery = exec.Rebind(chartsQuery)

	var chartRows []chartRow
	if err := exec.SelectContext(ctx, &chartRows, chartsQuery, args...); err != nil {
		return nil, err
	}

	results := make([]*entity.Song, len(songRows))
	for i, sr := range songRows {
		song := r.toSongEntity(&sr)
		song.Charts = []*entity.Chart{}
		results[i] = song
	}

	for _, cr := range chartRows {
		idx, ok := songIDToIndex[cr.SongID]
		if !ok {
			continue
		}
		chart, err := r.toChartEntity(&cr)
		if err != nil {
			return nil, err
		}
		results[idx].Charts = append(results[idx].Charts, chart)
	}

	for _, song := range results {
		service.ApplyAggregation(song)
	}

	return results, nil
}

// FindLatestUpdatedAt は songs, charts, worldsend_charts の updated_at の最大値を返します。
func (r *songRepository) FindLatestUpdatedAt(ctx context.Context, exec repository.Executor) (*time.Time, error) {
	var updatedAtRaw sql.NullString
	if err := exec.GetContext(ctx, &updatedAtRaw, `
		SELECT MAX(updated_at)
		FROM (
			SELECT MAX(updated_at) AS updated_at FROM songs
			UNION ALL
			SELECT MAX(updated_at) AS updated_at FROM charts
			UNION ALL
			SELECT MAX(updated_at) AS updated_at FROM worldsend_charts
		) latest_updated_at
	`); err != nil {
		return nil, err
	}

	if !updatedAtRaw.Valid || updatedAtRaw.String == "" {
		return nil, nil
	}

	parsedUpdatedAt, err := parseLatestUpdatedAt(updatedAtRaw.String)
	if err != nil {
		return nil, err
	}

	return &parsedUpdatedAt, nil
}

func parseLatestUpdatedAt(value string) (time.Time, error) {
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05 -0700 MST",
		time.DateTime,
		time.DateOnly,
	}

	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed, nil
		}
	}

	return time.Time{}, fmt.Errorf("failed to parse latest updated_at: %s", value)
}

func (r *songRepository) toSongEntity(row *songRow) *entity.Song {
	song := entity.NewSong()
	song.ID = row.ID
	song.DisplayID = row.DisplayID
	song.Title = row.Title
	song.WikiPageTitle = row.WikiPageTitle
	song.Reading = row.Reading
	song.Artist = row.Artist
	song.GenreID = row.GenreID
	song.BPM = row.BPM
	song.ReleasedAt = row.ReleasedAt
	song.OfficialIdx = row.OfficialIdx
	song.Jacket = row.Jacket
	song.IsWorldsend = row.IsWorldsend
	song.IsNew = row.IsNew
	song.NameFolderCode = row.NameFolderCode
	song.UnlockRequired = row.UnlockRequired
	song.IsDeleted = row.IsDeleted
	song.UpdatedAt = row.UpdatedAt
	return song
}

func (r *songRepository) toChartEntity(row *chartRow) (*entity.Chart, error) {
	constVal, err := chartconstant.NewChartConstant(row.Const)
	if err != nil {
		return nil, fmt.Errorf("invalid chart constant for chart %d: %w", row.ID, err)
	}

	var notesVal *notes.Notes
	if row.Notes != nil {
		n, err := notes.NewNotes(*row.Notes)
		if err != nil {
			return nil, fmt.Errorf("invalid notes for chart %d: %w", row.ID, err)
		}
		notesVal = &n
	}

	return &entity.Chart{
		ID:             row.ID,
		SongID:         row.SongID,
		DifficultyID:   row.DifficultyID,
		Const:          constVal,
		IsConstUnknown: row.IsConstUnknown,
		Notes:          notesVal,
		NotesDesigner:  row.NotesDesigner,
		UpdatedAt:      row.UpdatedAt,
	}, nil
}

// FindByDisplayIDs は指定されたDisplayIDのリストに該当する通常楽曲（WORLD'S END除く）を取得します。
// 各楽曲には関連する譜面情報が含まれます。
// N+1問題を回避するため、楽曲と譜面を別々のクエリで取得し、メモリ上で結合します。
func (r *songRepository) FindByDisplayIDs(ctx context.Context, exec repository.Executor, displayIDs []string) ([]*entity.Song, error) {
	return r.findByDisplayIDs(ctx, exec, displayIDs, false)
}

// FindByDisplayIDsForChange は通常楽曲と譜面をまとめてロックして取得します。
func (r *songRepository) FindByDisplayIDsForChange(ctx context.Context, exec repository.Executor, displayIDs []string) ([]*entity.Song, error) {
	return r.findByDisplayIDs(ctx, exec, displayIDs, true)
}

func (r *songRepository) findByDisplayIDs(ctx context.Context, exec repository.Executor, displayIDs []string, forChange bool) ([]*entity.Song, error) {
	if len(displayIDs) == 0 {
		return []*entity.Song{}, nil
	}

	query, args, err := sqlx.In(`
		SELECT songs.id, display_id, title, wiki_page_title, reading, artist, genre_id, bpm, released_at, official_idx, jacket, is_worldsend, is_new, unlock_required, is_deleted, updated_at, name_folders.code AS name_folder_code
		FROM songs
		INNER JOIN name_folders ON name_folders.id = songs.name_folder_id
		WHERE display_id IN (?)
		  AND is_worldsend = 0
	`, displayIDs)
	if err != nil {
		return nil, err
	}
	if forChange {
		// 譜面の追加・削除と同じく楽曲を先にロックし、譜面の存在確認後の削除を防ぎます。
		query += " ORDER BY songs.display_id FOR UPDATE OF songs"
	}
	query = exec.Rebind(query)

	var songRows []songRow
	if err := exec.SelectContext(ctx, &songRows, query, args...); err != nil {
		return nil, err
	}

	if len(songRows) == 0 {
		return []*entity.Song{}, nil
	}

	songIDs := make([]int, len(songRows))
	songIDToIndex := make(map[int]int, len(songRows))
	for i, s := range songRows {
		songIDs[i] = s.ID
		songIDToIndex[s.ID] = i
	}

	// 3. 該当する楽曲の譜面を一括取得（N+1問題回避）
	chartsQuery, chartArgs, err := sqlx.In(`
		SELECT id, song_id, difficulty_id, const, is_const_unknown, notes, notes_designer, updated_at
		FROM charts
		WHERE song_id IN (?)
		ORDER BY song_id, difficulty_id
	`, songIDs)
	if err != nil {
		return nil, err
	}
	if forChange {
		chartsQuery += " FOR UPDATE"
	}
	chartsQuery = exec.Rebind(chartsQuery)

	var chartRows []chartRow
	if err := exec.SelectContext(ctx, &chartRows, chartsQuery, chartArgs...); err != nil {
		return nil, err
	}

	songs := make([]*entity.Song, len(songRows))
	for i, sr := range songRows {
		song := r.toSongEntity(&sr)
		song.Charts = []*entity.Chart{}
		songs[i] = song
	}

	for _, cr := range chartRows {
		idx, ok := songIDToIndex[cr.SongID]
		if !ok {
			continue
		}
		chart, err := r.toChartEntity(&cr)
		if err != nil {
			return nil, err
		}
		songs[idx].Charts = append(songs[idx].Charts, chart)
	}

	for _, song := range songs {
		service.ApplyAggregation(song)
	}

	return songs, nil
}

// FindByDisplayID は指定されたDisplayIDの通常楽曲（WORLD'S END除く）を取得します。
// 削除済み楽曲も取得します。
func (r *songRepository) FindByDisplayID(ctx context.Context, exec repository.Executor, displayID string) (*entity.Song, error) {
	return r.findByIdentifier(ctx, exec, "display_id", displayID)
}

// FindByOfficialIdxForChange は指定された公式IDの通常楽曲を変更用にロックして取得します。
func (r *songRepository) FindByOfficialIdxForChange(ctx context.Context, exec repository.Executor, officialIdx string) (*entity.Song, error) {
	return r.findByIdentifierForUpdate(ctx, exec, "official_idx", officialIdx)
}

// FindByDisplayIDForChange は指定されたDisplayIDの通常楽曲を変更用にロックして取得します。
func (r *songRepository) FindByDisplayIDForChange(ctx context.Context, exec repository.Executor, displayID string) (*entity.Song, error) {
	return r.findByIdentifierForUpdate(ctx, exec, "display_id", displayID)
}

// findByIdentifierForUpdate は許可済みの識別カラムで通常楽曲集約をロックして取得します。
func (r *songRepository) findByIdentifierForUpdate(ctx context.Context, exec repository.Executor, column, value string) (*entity.Song, error) {
	if column != "display_id" && column != "official_idx" {
		return nil, fmt.Errorf("unsupported song identifier column: %s", column)
	}

	songQuery := fmt.Sprintf(`
		SELECT songs.id, display_id, title, wiki_page_title, reading, artist, genre_id, bpm, released_at, official_idx, jacket, is_worldsend, is_new, unlock_required, is_deleted, updated_at, name_folders.code AS name_folder_code
		FROM songs
		INNER JOIN name_folders ON name_folders.id = songs.name_folder_id
		WHERE %s = ? AND is_worldsend = 0
		FOR UPDATE OF songs
	`, column)
	var songRow songRow
	if err := exec.GetContext(ctx, &songRow, songQuery, value); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, repository.ErrSongNotFound
		}
		return nil, err
	}

	song := r.toSongEntity(&songRow)

	chartsQuery := `
		SELECT id, song_id, difficulty_id, const, is_const_unknown, notes, notes_designer, updated_at
		FROM charts
		WHERE song_id = ?
		ORDER BY difficulty_id
		FOR UPDATE
	`
	var chartRows []chartRow
	if err := exec.SelectContext(ctx, &chartRows, chartsQuery, songRow.ID); err != nil {
		return nil, err
	}

	charts := make([]*entity.Chart, len(chartRows))
	for i, cr := range chartRows {
		chart, err := r.toChartEntity(&cr)
		if err != nil {
			return nil, err
		}
		charts[i] = chart
	}

	song.Charts = charts
	service.ApplyAggregation(song)

	return song, nil
}

// findByIdentifier は許可済みの識別カラムで通常楽曲集約を取得します。
func (r *songRepository) findByIdentifier(ctx context.Context, exec repository.Executor, column, value string) (*entity.Song, error) {
	if column != "display_id" && column != "official_idx" {
		return nil, fmt.Errorf("unsupported song identifier column: %s", column)
	}

	songQuery := fmt.Sprintf(`
		SELECT songs.id, display_id, title, wiki_page_title, reading, artist, genre_id, bpm, released_at, official_idx, jacket, is_worldsend, is_new, unlock_required, is_deleted, updated_at, name_folders.code AS name_folder_code
		FROM songs
		INNER JOIN name_folders ON name_folders.id = songs.name_folder_id
		WHERE %s = ? AND is_worldsend = 0
	`, column)
	var songRow songRow
	if err := exec.GetContext(ctx, &songRow, songQuery, value); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, repository.ErrSongNotFound
		}
		return nil, err
	}

	song := r.toSongEntity(&songRow)

	chartsQuery := `
		SELECT id, song_id, difficulty_id, const, is_const_unknown, notes, notes_designer, updated_at
		FROM charts
		WHERE song_id = ?
		ORDER BY difficulty_id
	`
	var chartRows []chartRow
	if err := exec.SelectContext(ctx, &chartRows, chartsQuery, songRow.ID); err != nil {
		return nil, err
	}

	charts := make([]*entity.Chart, len(chartRows))
	for i, cr := range chartRows {
		chart, err := r.toChartEntity(&cr)
		if err != nil {
			return nil, err
		}
		charts[i] = chart
	}

	song.Charts = charts

	service.ApplyAggregation(song)

	return song, nil
}

// Save は楽曲集約（楽曲本体と既存譜面）の現在の状態を永続化します。
// 譜面の追加・削除は行いません。
// 対象が存在しない場合は ErrSongNotFound を返します。
func (r *songRepository) Save(ctx context.Context, exec repository.Executor, song *entity.Song) error {
	nameFolderCode := service.ResolveNameFolderCode(song.Title, song.Reading)
	query := `
		UPDATE songs
		SET display_id = ?, title = ?, wiki_page_title = ?, reading = ?, name_folder_id = (SELECT id FROM name_folders WHERE code = ?), artist = ?, genre_id = ?, bpm = ?, released_at = ?, official_idx = ?, jacket = ?, is_worldsend = ?, is_new = ?, unlock_required = ?, is_deleted = ?
		WHERE id = ?
	`
	result, err := exec.ExecContext(
		ctx,
		query,
		song.DisplayID,
		song.Title,
		song.WikiPageTitle,
		song.Reading,
		nameFolderCode,
		song.Artist,
		song.GenreID,
		song.BPM,
		song.ReleasedAt,
		song.OfficialIdx,
		song.Jacket,
		song.IsWorldsend,
		song.IsNew,
		song.UnlockRequired,
		song.IsDeleted,
		song.ID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		var exists bool
		if err := exec.GetContext(ctx, &exists, `SELECT EXISTS(SELECT 1 FROM songs WHERE id = ?)`, song.ID); err != nil {
			return err
		}
		if !exists {
			return repository.ErrSongNotFound
		}
	}
	song.NameFolderCode = nameFolderCode

	if err := r.bulkUpdateCharts(ctx, exec, []*entity.Song{song}, map[string]int{
		song.DisplayID: song.ID,
	}); err != nil {
		return err
	}
	return TouchSongCatalogRevision(ctx, exec)
}

// UpdateSongs は楽曲および譜面情報を一括更新します。
// トランザクション管理はUseCase層（TransactionManager経由）で行います。
// PERF-008対策: N+1問題を解消するため、一括更新クエリを使用します。
func (r *songRepository) UpdateSongs(ctx context.Context, exec repository.Executor, updates []*repository.SongUpdate) error {
	if len(updates) == 0 {
		return nil
	}
	songs, displayIDs, err := songUpdateTargets(updates)
	if err != nil {
		return err
	}
	existingSongs, err := r.FindByDisplayIDsForChange(ctx, exec, displayIDs)
	if err != nil {
		return fmt.Errorf("failed to find songs by display IDs: %w", err)
	}
	return r.updateLockedSongs(ctx, exec, updates, songs, displayIDs, existingSongs)
}

// UpdateLockedSongs は呼び出し側が FindByDisplayIDsForChange でロック・取得した楽曲を使い、再取得せずに一括更新します。
func (r *songRepository) UpdateLockedSongs(ctx context.Context, exec repository.Executor, lockedSongs []*entity.Song, updates []*repository.SongUpdate) error {
	if len(updates) == 0 {
		return nil
	}
	songs, displayIDs, err := songUpdateTargets(updates)
	if err != nil {
		return err
	}
	return r.updateLockedSongs(ctx, exec, updates, songs, displayIDs, lockedSongs)
}

// songUpdateTargets は一括更新の対象楽曲と display_id を入力順に返します。
// 重複display_idは後続のCASE WHEN構築で先出現側が暗黙適用されるため事前に弾きます。
func songUpdateTargets(updates []*repository.SongUpdate) ([]*entity.Song, []string, error) {
	songs := make([]*entity.Song, 0, len(updates))
	for i, update := range updates {
		if update == nil || update.Song == nil {
			return nil, nil, fmt.Errorf("updates[%d].song is nil", i)
		}
		songs = append(songs, update.Song)
	}
	displayIDs, err := collectUniqueDisplayIDs(songs)
	if err != nil {
		return nil, nil, err
	}
	return songs, displayIDs, nil
}

// updateLockedSongs はロック済みの既存楽曲を元に、存在確認と楽曲・譜面の一括更新を行います。
func (r *songRepository) updateLockedSongs(ctx context.Context, exec repository.Executor, updates []*repository.SongUpdate, songs []*entity.Song, displayIDs []string, existingSongs []*entity.Song) error {
	displayIDToSongID := make(map[string]int, len(existingSongs))
	for _, song := range existingSongs {
		displayIDToSongID[song.DisplayID] = song.ID
	}

	for _, displayID := range displayIDs {
		if _, ok := displayIDToSongID[displayID]; !ok {
			return fmt.Errorf("%w: song with display_id '%s' not found", repository.ErrSongNotFound, displayID)
		}
	}

	chartExistsMap := make(map[string]bool)
	for _, song := range existingSongs {
		for _, chart := range song.Charts {
			key := fmt.Sprintf("%d-%d", chart.SongID, chart.DifficultyID)
			chartExistsMap[key] = true
		}
	}

	var chartsToInsert []songChartInsert
	for _, update := range updates {
		song := update.Song
		songID := displayIDToSongID[song.DisplayID]
		if update.NewChart != nil {
			chartsToInsert = append(chartsToInsert, songChartInsert{songID: songID, chart: update.NewChart})
		}
		for _, chart := range song.Charts {
			key := fmt.Sprintf("%d-%d", songID, chart.DifficultyID)
			if !chartExistsMap[key] {
				return fmt.Errorf("%w (song_id=%d, difficulty_id=%d)", entity.ErrChartNotFound, songID, chart.DifficultyID)
			}
		}
	}

	if err := r.bulkUpdateSongs(ctx, exec, updates, displayIDToSongID); err != nil {
		return fmt.Errorf("failed to bulk update songs: %w", err)
	}

	if err := r.bulkUpdateCharts(ctx, exec, songs, displayIDToSongID); err != nil {
		return fmt.Errorf("failed to bulk update charts: %w", err)
	}
	if err := insertSongCharts(ctx, exec, chartsToInsert); err != nil {
		if isMySQLDuplicateEntryForKey(err, "unique_song_difficulty") {
			return fmt.Errorf("%w: %w", entity.ErrUltimaAlreadyExists, err)
		}
		return err
	}

	return TouchSongCatalogRevision(ctx, exec)
}

// keepExistingUpdateExpr は一括更新時に、更新指定のある楽曲だけを書き換える代入式を組み立てます。
// 指定のない楽曲は SQL 上で既存値を維持します。
// 楽曲データ収集バッチによる並行更新を消さないよう、読み取った値の書き戻しは行いません。
func keepExistingUpdateExpr(column string, cases []string) string {
	if len(cases) == 0 {
		return column
	}
	return fmt.Sprintf("CASE %s ELSE %s END", strings.Join(cases, " "), column)
}

// bulkUpdateSongs は楽曲情報をCASE式で一括更新します。
func (r *songRepository) bulkUpdateSongs(ctx context.Context, exec repository.Executor, updates []*repository.SongUpdate, displayIDToSongID map[string]int) error {
	rows := make([]songRowUpdate, 0, len(updates))
	for _, update := range updates {
		rows = append(rows, songRowUpdate{
			songID:              displayIDToSongID[update.Song.DisplayID],
			song:                update.Song,
			updateWikiPageTitle: update.UpdateWikiPageTitle,
			unlockRequired:      update.UnlockRequired,
			isNew:               update.IsNew,
		})
	}
	_, err := bulkUpdateSongRows(ctx, exec, rows, false)
	return err
}

// songRowUpdate は songs テーブル1行分の一括更新の入力です。
// 通常楽曲と WORLD'S END 楽曲は同じ songs テーブルの同じ列を更新するため、この形にそろえて1つの更新処理を使います。
type songRowUpdate struct {
	songID              int
	song                *entity.Song
	updateWikiPageTitle bool
	unlockRequired      *bool
	// isNew が nil の楽曲は is_new の既存値を維持します。
	isNew *bool
}

// bulkUpdateSongRows は楽曲情報をCASE式で一括更新し、更新対象として一致した行数を返します。
// isWorldsend で対象を通常楽曲か WORLD'S END 楽曲に限定し、種別の異なる行を書き換えないようにします。
func bulkUpdateSongRows(ctx context.Context, exec repository.Executor, rows []songRowUpdate, isWorldsend bool) (int64, error) {
	if len(rows) == 0 {
		return 0, nil
	}

	songIDs := make([]int, 0, len(rows))
	for _, row := range rows {
		songIDs = append(songIDs, row.songID)
	}

	// 注意: SQLの引数順序はCASE式の出現順（title→wiki_page_title→reading→artist→genre→...→IN句→is_worldsend）であるため、
	// 各フィールドの引数を別々に蓄積し、最後に正しい順序で結合する必要がある
	var titleCases, wikiPageTitleCases, readingCases, nameFolderCases, artistCases, genreCases, bpmCases, releasedCases, jacketCases, isNewCases, unlockRequiredCases []string
	var titleArgs, wikiPageTitleArgs, readingArgs, nameFolderArgs, artistArgs, genreArgs, bpmArgs, releasedArgs, jacketArgs, isNewArgs, unlockRequiredArgs []any

	for _, row := range rows {
		song := row.song
		songID := row.songID

		titleCases = append(titleCases, "WHEN id = ? THEN ?")
		titleArgs = append(titleArgs, songID, song.Title)

		if row.updateWikiPageTitle {
			wikiPageTitleCases = append(wikiPageTitleCases, "WHEN id = ? THEN ?")
			wikiPageTitleArgs = append(wikiPageTitleArgs, songID, song.WikiPageTitle)
		}

		readingCases = append(readingCases, "WHEN id = ? THEN ?")
		readingArgs = append(readingArgs, songID, song.Reading)

		nameFolderCode := service.ResolveNameFolderCode(song.Title, song.Reading)
		song.NameFolderCode = nameFolderCode
		nameFolderCases = append(nameFolderCases, "WHEN id = ? THEN (SELECT id FROM name_folders WHERE code = ?)")
		nameFolderArgs = append(nameFolderArgs, songID, nameFolderCode)

		artistCases = append(artistCases, "WHEN id = ? THEN ?")
		artistArgs = append(artistArgs, songID, song.Artist)

		genreCases = append(genreCases, "WHEN id = ? THEN ?")
		genreArgs = append(genreArgs, songID, song.GenreID)

		bpmCases = append(bpmCases, "WHEN id = ? THEN ?")
		bpmArgs = append(bpmArgs, songID, song.BPM)

		releasedCases = append(releasedCases, "WHEN id = ? THEN ?")
		releasedArgs = append(releasedArgs, songID, song.ReleasedAt)

		jacketCases = append(jacketCases, "WHEN id = ? THEN ?")
		jacketArgs = append(jacketArgs, songID, song.Jacket)

		if row.isNew != nil {
			isNewCases = append(isNewCases, "WHEN id = ? THEN ?")
			isNewArgs = append(isNewArgs, songID, *row.isNew)
		}

		if row.unlockRequired != nil {
			unlockRequiredCases = append(unlockRequiredCases, "WHEN id = ? THEN ?")
			unlockRequiredArgs = append(unlockRequiredArgs, songID, *row.unlockRequired)
		}
	}

	args := make([]any, 0)
	args = append(args, titleArgs...)
	args = append(args, wikiPageTitleArgs...)
	args = append(args, readingArgs...)
	args = append(args, nameFolderArgs...)
	args = append(args, artistArgs...)
	args = append(args, genreArgs...)
	args = append(args, bpmArgs...)
	args = append(args, releasedArgs...)
	args = append(args, jacketArgs...)
	args = append(args, isNewArgs...)
	args = append(args, unlockRequiredArgs...)

	// IN句だけを sqlx.In で展開する。CASE式の引数には nil の *time.Time が含まれ、
	// sqlx.In は database/sql と異なり nil ポインタの driver.Valuer を Value() して panic するため、
	// クエリ全体は渡さない。
	inClause, inArgs, err := sqlx.In(`IN (?)`, songIDs)
	if err != nil {
		return 0, err
	}
	args = append(args, inArgs...)
	args = append(args, isWorldsend)

	query := fmt.Sprintf(`
		UPDATE songs SET
			title = CASE %s END,
			wiki_page_title = %s,
			reading = CASE %s END,
			name_folder_id = CASE %s ELSE name_folder_id END,
			artist = CASE %s END,
			genre_id = CASE %s END,
			bpm = CASE %s END,
			released_at = CASE %s END,
			jacket = CASE %s END,
			is_new = %s,
			unlock_required = %s
		WHERE id %s
		  AND is_worldsend = ?
	`,
		strings.Join(titleCases, " "),
		keepExistingUpdateExpr("wiki_page_title", wikiPageTitleCases),
		strings.Join(readingCases, " "),
		strings.Join(nameFolderCases, " "),
		strings.Join(artistCases, " "),
		strings.Join(genreCases, " "),
		strings.Join(bpmCases, " "),
		strings.Join(releasedCases, " "),
		strings.Join(jacketCases, " "),
		keepExistingUpdateExpr("is_new", isNewCases),
		keepExistingUpdateExpr("unlock_required", unlockRequiredCases),
		inClause,
	)

	result, err := exec.ExecContext(ctx, exec.Rebind(query), args...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// bulkUpdateCharts は譜面情報をCASE式で一括更新します。
func (r *songRepository) bulkUpdateCharts(ctx context.Context, exec repository.Executor, songs []*entity.Song, displayIDToSongID map[string]int) error {
	// chartUpdate は一括更新に必要な譜面の値を保持します。
	type chartUpdate struct {
		SongID         int
		DifficultyID   int
		Const          float64
		IsConstUnknown bool
		Notes          *int
		NotesDesigner  *string
	}

	var updates []chartUpdate
	for _, song := range songs {
		songID := displayIDToSongID[song.DisplayID]
		for _, chart := range song.Charts {
			var notesPtr *int
			if chart.Notes != nil {
				n := int(*chart.Notes)
				notesPtr = &n
			}
			updates = append(updates, chartUpdate{
				SongID:         songID,
				DifficultyID:   chart.DifficultyID,
				Const:          chart.Const.Float64(),
				IsConstUnknown: chart.IsConstUnknown,
				Notes:          notesPtr,
				NotesDesigner:  chart.NotesDesigner,
			})
		}
	}

	if len(updates) == 0 {
		return nil
	}

	// 注意: SQLの引数順序はCASE式の出現順（const→is_const_unknown→notes→WHERE）であるため、
	// 各フィールドの引数を別々に蓄積し、最後に正しい順序で結合する必要がある
	var constCases, unknownCases, notesCases, notesDesignerCases []string
	var constArgs, unknownArgs, notesArgs, notesDesignerArgs, whereArgs []any

	for _, u := range updates {
		constCases = append(constCases, "WHEN song_id = ? AND difficulty_id = ? THEN ?")
		constArgs = append(constArgs, u.SongID, u.DifficultyID, u.Const)

		unknownCases = append(unknownCases, "WHEN song_id = ? AND difficulty_id = ? THEN ?")
		unknownArgs = append(unknownArgs, u.SongID, u.DifficultyID, u.IsConstUnknown)

		notesCases = append(notesCases, "WHEN song_id = ? AND difficulty_id = ? THEN ?")
		notesArgs = append(notesArgs, u.SongID, u.DifficultyID, u.Notes)

		notesDesignerCases = append(notesDesignerCases, "WHEN song_id = ? AND difficulty_id = ? THEN ?")
		notesDesignerArgs = append(notesDesignerArgs, u.SongID, u.DifficultyID, u.NotesDesigner)
	}

	var wherePairs []string
	for _, u := range updates {
		wherePairs = append(wherePairs, "(song_id = ? AND difficulty_id = ?)")
		whereArgs = append(whereArgs, u.SongID, u.DifficultyID)
	}

	args := make([]any, 0)
	args = append(args, constArgs...)
	args = append(args, unknownArgs...)
	args = append(args, notesArgs...)
	args = append(args, notesDesignerArgs...)
	args = append(args, whereArgs...)

	query := fmt.Sprintf(`
		UPDATE charts SET
			const = CASE %s END,
			is_const_unknown = CASE %s END,
			notes = CASE %s END,
			notes_designer = CASE %s END
		WHERE (%s)
		  AND song_id IN (SELECT id FROM songs WHERE is_worldsend = 0)
	`,
		strings.Join(constCases, " "),
		strings.Join(unknownCases, " "),
		strings.Join(notesCases, " "),
		strings.Join(notesDesignerCases, " "),
		strings.Join(wherePairs, " OR "),
	)

	_, err := exec.ExecContext(ctx, query, args...)
	return err
}

// Create は新規楽曲を songs および charts テーブルに追加します。
// display_id は呼び出し元（usecase）で生成済みのものを使用します。
// official_idx 重複時は ErrDuplicateOfficialIdx を返します。
func (r *songRepository) Create(ctx context.Context, exec repository.Executor, song *entity.Song) (*entity.Song, error) {
	nameFolderCode := service.ResolveNameFolderCode(song.Title, song.Reading)
	songResult, err := exec.ExecContext(ctx, `
		INSERT INTO songs (display_id, title, wiki_page_title, reading, name_folder_id, artist, genre_id, bpm, released_at, official_idx, jacket, is_worldsend, is_new, unlock_required, is_deleted)
		VALUES (?, ?, ?, ?, (SELECT id FROM name_folders WHERE code = ?), ?, ?, ?, ?, ?, ?, 0, ?, ?, 0)
	`,
		song.DisplayID,
		song.Title,
		song.WikiPageTitle,
		song.Reading,
		nameFolderCode,
		song.Artist,
		song.GenreID,
		song.BPM,
		song.ReleasedAt,
		song.OfficialIdx,
		song.Jacket,
		song.IsNew,
		song.UnlockRequired,
	)
	if err != nil {
		if wrapped := wrapOfficialIdxDuplicateError(err); wrapped != err {
			return nil, wrapped
		}
		return nil, err
	}
	song.NameFolderCode = nameFolderCode

	songID, err := songResult.LastInsertId()
	if err != nil {
		return nil, err
	}

	chartsToInsert := make([]songChartInsert, 0, len(song.Charts))
	for _, chart := range song.Charts {
		chartsToInsert = append(chartsToInsert, songChartInsert{songID: int(songID), chart: chart})
	}
	if err := insertSongCharts(ctx, exec, chartsToInsert); err != nil {
		return nil, err
	}

	if err := TouchSongCatalogRevision(ctx, exec); err != nil {
		return nil, err
	}

	// DB側で付与される更新日時を返却エンティティに反映するため再取得します。
	return r.FindByDisplayID(ctx, exec, song.DisplayID)
}

type songChartInsert struct {
	songID int
	chart  *entity.Chart
}

// insertSongCharts は通常楽曲の新規譜面を一括登録します。
func insertSongCharts(ctx context.Context, exec repository.Executor, rows []songChartInsert) error {
	if len(rows) == 0 {
		return nil
	}
	values := make([]string, 0, len(rows))
	args := make([]any, 0, len(rows)*6)
	for _, row := range rows {
		chart := row.chart
		constVal, err := chart.Const.Value()
		if err != nil {
			return fmt.Errorf("failed to get chart const value: %w", err)
		}
		var notesVal *int
		if chart.Notes != nil {
			n := int(*chart.Notes)
			notesVal = &n
		}
		values = append(values, "(?, ?, ?, ?, ?, ?)")
		args = append(args, row.songID, chart.DifficultyID, constVal, chart.IsConstUnknown, notesVal, chart.NotesDesigner)
	}

	query := "INSERT INTO charts (song_id, difficulty_id, const, is_const_unknown, notes, notes_designer) VALUES " + strings.Join(values, ", ")
	_, err := exec.ExecContext(ctx, query, args...)
	return err
}
