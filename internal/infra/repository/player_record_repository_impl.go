package repository

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/chartconstant"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/master"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/notes"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/score"
	"github.com/jmoiron/sqlx"
)

// playerRecordRepository は PlayerRecordRepository の実装です。
type playerRecordRepository struct {
	db             *sqlx.DB
	masterProvider recordMasterProvider
}

// NewPlayerRecordRepository は PlayerRecordRepository の実装を生成します。
// masterProvider は起動時にプリロードしたマスタで、ランプ・枠・難易度の名称と表示順の解決に使います。
func NewPlayerRecordRepository(db *sqlx.DB, masterProvider recordMasterProvider) repository.PlayerRecordRepository {
	return &playerRecordRepository{db: db, masterProvider: masterProvider}
}

// playerRecordRow はDBからのプレイヤーレコード取得用のJOIN結果をマッピングする構造体です。
type playerRecordRow struct {
	PlayerID            int                         `db:"player_id"`
	ChartID             int                         `db:"chart_id"`
	Score               score.Score                 `db:"score"`
	ClearLampID         int                         `db:"clear_lamp_id"`
	ComboLampID         int                         `db:"combo_lamp_id"`
	FullChainID         int                         `db:"full_chain_id"`
	SlotID              int                         `db:"slot_id"`
	SlotOrder           *int                        `db:"slot_order"`
	UpdatedAt           time.Time                   `db:"updated_at"`
	ChartSongID         int                         `db:"chart_song_id"`
	ChartDifficultyID   int                         `db:"chart_difficulty_id"`
	ChartConst          chartconstant.ChartConstant `db:"chart_const"`
	ChartIsConstUnknown bool                        `db:"chart_is_const_unknown"`
	ChartNotes          *notes.Notes                `db:"chart_notes"`
	SongID              int                         `db:"song_id"`
	SongDisplayID       string                      `db:"song_display_id"`
	SongTitle           string                      `db:"song_title"`
	SongArtist          string                      `db:"song_artist"`
	SongGenreID         *int                        `db:"song_genre_id"`
	SongBPM             *int                        `db:"song_bpm"`
	SongReleasedAt      *time.Time                  `db:"song_released_at"`
	SongOfficialIdx     string                      `db:"song_official_idx"`
	SongJacket          *string                     `db:"song_jacket"`
	SongIsDeleted       bool                        `db:"song_is_deleted"`
}

// playerRecordSelect はレコード取得SQLで共通の取得列と結合です。
// マスタ表はJOINせずIDだけを取得し、名称はプリロード済みマスタから解決します。
// 小さなマスタ表のJOINと名称による絞り込みは、索引を使わない実行計画を選ばせる原因になります。
const playerRecordSelect = `
SELECT
    pr.player_id,
    pr.chart_id,
    pr.score,
    pr.clear_lamp_id,
    pr.combo_lamp_id,
    pr.full_chain_id,
    pr.slot_id,
    pr.slot_order,
    pr.updated_at,
    c.song_id AS chart_song_id,
    c.difficulty_id AS chart_difficulty_id,
    c.const AS chart_const,
    c.is_const_unknown AS chart_is_const_unknown,
    c.notes AS chart_notes,
    s.id AS song_id,
    s.display_id AS song_display_id,
    s.title AS song_title,
    s.artist AS song_artist,
    s.genre_id AS song_genre_id,
    s.bpm AS song_bpm,
    s.released_at AS song_released_at,
    s.official_idx AS song_official_idx,
    s.jacket AS song_jacket,
    s.is_deleted AS song_is_deleted
FROM player_records pr
INNER JOIN charts c ON pr.chart_id = c.id
INNER JOIN songs s ON c.song_id = s.id
`

const playerRecordQuery = playerRecordSelect + `
WHERE pr.player_id = ? AND s.is_deleted = 0
ORDER BY pr.slot_id, pr.slot_order IS NULL, pr.slot_order, pr.updated_at DESC
`

// 難易度の表示順はマスタが持つため、並べ替えは取得後に行います。
const playerRecordBySongQuery = playerRecordSelect + `
WHERE pr.player_id = ? AND s.display_id = ? AND s.is_deleted = 0
`

// slot_id の索引で対象枠だけを読めるよう、枠は名称ではなくIDで絞り込みます。
const playerRecordRatingQuery = playerRecordSelect + `
WHERE pr.player_id = ? AND s.is_deleted = 0
  AND pr.slot_id IN (?)
ORDER BY pr.slot_id, pr.slot_order IS NULL, pr.slot_order, pr.updated_at DESC
`

// ratingSlotNames はレーティング画面に表示する枠です。
var ratingSlotNames = []string{"best", "best_candidate", "new", "new_candidate"}

type playerRecordOPTargetCandidateRow struct {
	ChartID       int                         `db:"chart_id"`
	SongID        int                         `db:"song_id"`
	DifficultyID  int                         `db:"difficulty_id"`
	Score         score.Score                 `db:"score"`
	ComboLampID   int                         `db:"combo_lamp_id"`
	ChartConstant chartconstant.ChartConstant `db:"chart_const"`
}

const playerRecordOPTargetCandidateQuery = `
SELECT
    pr.chart_id,
    c.song_id,
    c.difficulty_id,
    pr.score,
    pr.combo_lamp_id,
    c.const AS chart_const
FROM player_records pr
INNER JOIN charts c ON pr.chart_id = c.id
INNER JOIN songs s ON c.song_id = s.id
WHERE pr.player_id = ? AND s.is_deleted = 0
`

// FindByPlayerID はプレイヤーIDでレコードを検索し、関連する譜面・楽曲・ランプ情報を含むエンティティを返します。
func (r *playerRecordRepository) FindByPlayerID(ctx context.Context, exec repository.Executor, playerID int) ([]*entity.PlayerRecord, error) {
	var rows []playerRecordRow
	if err := exec.SelectContext(ctx, &rows, playerRecordQuery, playerID); err != nil {
		return nil, err
	}

	return buildPlayerRecords(rows, r.masterProvider.PlayerDataMasters())
}

// FindByPlayerIDAndSongDisplayID は指定楽曲に属する通常譜面レコードだけを取得します。
func (r *playerRecordRepository) FindByPlayerIDAndSongDisplayID(ctx context.Context, exec repository.Executor, playerID int, displayID string) ([]*entity.PlayerRecord, error) {
	var rows []playerRecordRow
	if err := exec.SelectContext(ctx, &rows, playerRecordBySongQuery, playerID, displayID); err != nil {
		return nil, err
	}

	// 1楽曲の中で難易度は重複しないため、難易度の表示順だけで並びが決まります。
	sortOrders := r.masterProvider.SongMasters().DifficultySortOrderByID()
	slices.SortFunc(rows, func(a, b playerRecordRow) int {
		return cmp.Compare(sortOrders[a.ChartDifficultyID], sortOrders[b.ChartDifficultyID])
	})
	return buildPlayerRecords(rows, r.masterProvider.PlayerDataMasters())
}

// FindByPlayerIDForRating はレーティング対象のレコードのみを取得します。
func (r *playerRecordRepository) FindByPlayerIDForRating(ctx context.Context, exec repository.Executor, playerID int) ([]*entity.PlayerRecord, error) {
	masters := r.masterProvider.PlayerDataMasters()
	slotIDs := make([]int, 0, len(ratingSlotNames))
	for _, name := range ratingSlotNames {
		slot, ok := masters.Slots[name]
		if !ok {
			return nil, fmt.Errorf("slot master %q is not preloaded", name)
		}
		slotIDs = append(slotIDs, slot.ID)
	}
	query, args, err := sqlx.In(playerRecordRatingQuery, playerID, slotIDs)
	if err != nil {
		return nil, err
	}

	var rows []playerRecordRow
	if err := exec.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, err
	}

	return buildPlayerRecords(rows, masters)
}

// FindOPTargetCandidatesByPlayerID はOVER POWER対象判定用の最小限の列だけを取得します。
func (r *playerRecordRepository) FindOPTargetCandidatesByPlayerID(ctx context.Context, exec repository.Executor, playerID int) ([]repository.PlayerRecordOPTargetCandidate, error) {
	var rows []playerRecordOPTargetCandidateRow
	if err := exec.SelectContext(ctx, &rows, playerRecordOPTargetCandidateQuery, playerID); err != nil {
		return nil, err
	}

	candidates := make([]repository.PlayerRecordOPTargetCandidate, len(rows))
	for i, row := range rows {
		candidates[i] = repository.PlayerRecordOPTargetCandidate{
			ChartID:       row.ChartID,
			SongID:        row.SongID,
			DifficultyID:  row.DifficultyID,
			Score:         row.Score,
			ComboLampID:   row.ComboLampID,
			ChartConstant: row.ChartConstant,
		}
	}
	return candidates, nil
}

// GetLastScoreUpdate はプレイヤーのスコア最終更新日時を取得します。
func (r *playerRecordRepository) GetLastScoreUpdate(ctx context.Context, exec repository.Executor, playerID int) (*time.Time, error) {
	const query = `
SELECT MAX(last_update) AS last_update FROM (
    SELECT (
        SELECT updated_at
        FROM player_records
        WHERE player_id = ?
        ORDER BY updated_at DESC
        LIMIT 1
    ) AS last_update
    UNION ALL
    SELECT (
        SELECT updated_at
        FROM player_worldsend_records
        WHERE player_id = ?
        ORDER BY updated_at DESC
        LIMIT 1
    ) AS last_update
	UNION ALL
	SELECT (
		SELECT updated_at
		FROM player_course_records
		WHERE player_id = ?
		ORDER BY updated_at DESC
		LIMIT 1
	) AS last_update
) AS combined
`

	var rawLastUpdate any
	if err := exec.GetContext(ctx, &rawLastUpdate, query, playerID, playerID, playerID); err != nil {
		return nil, err
	}

	return parseLastScoreUpdate(rawLastUpdate)
}

func parseLastScoreUpdate(rawLastUpdate any) (*time.Time, error) {
	switch value := rawLastUpdate.(type) {
	case nil:
		return nil, nil
	case time.Time:
		return &value, nil
	case []byte:
		return parseLastScoreUpdateString(string(value))
	case string:
		return parseLastScoreUpdateString(value)
	default:
		return nil, fmt.Errorf("unsupported last score update type: %T", rawLastUpdate)
	}
}

func parseLastScoreUpdateString(value string) (*time.Time, error) {
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05 -0700 MST",
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05-07:00",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
	}

	for _, layout := range layouts {
		parsed, err := time.Parse(layout, value)
		if err == nil {
			return &parsed, nil
		}
	}

	return nil, fmt.Errorf("unsupported last score update format: %q", value)
}

func buildPlayerRecords(rows []playerRecordRow, masters *masterdata.PlayerDataMasters) ([]*entity.PlayerRecord, error) {
	records := make([]*entity.PlayerRecord, 0, len(rows))
	for _, row := range rows {
		clearLampName, err := resolveMasterName("clear_lamp_types", masters.ClearLampNamesByID, row.ClearLampID)
		if err != nil {
			return nil, err
		}
		comboLampName, err := resolveMasterName("combo_lamp_types", masters.ComboLampNamesByID, row.ComboLampID)
		if err != nil {
			return nil, err
		}
		fullChainName, err := resolveMasterName("full_chain_types", masters.FullChainNamesByID, row.FullChainID)
		if err != nil {
			return nil, err
		}
		slotName, err := resolveMasterName("slots", masters.SlotNamesByID, row.SlotID)
		if err != nil {
			return nil, err
		}
		difficultyName, err := resolveMasterName("difficulties", masters.DifficultyNamesByID, row.ChartDifficultyID)
		if err != nil {
			return nil, err
		}

		record := &entity.PlayerRecord{
			PlayerID:    row.PlayerID,
			ChartID:     row.ChartID,
			Score:       row.Score,
			ClearLampID: row.ClearLampID,
			ComboLampID: row.ComboLampID,
			FullChainID: row.FullChainID,
			SlotID:      row.SlotID,
			SlotOrder:   row.SlotOrder,
			UpdatedAt:   row.UpdatedAt,
			Chart: &entity.Chart{
				ID:             row.ChartID,
				SongID:         row.ChartSongID,
				DifficultyID:   row.ChartDifficultyID,
				Const:          row.ChartConst,
				IsConstUnknown: row.ChartIsConstUnknown,
				Notes:          row.ChartNotes,
			},
			// PlayerRecord内のSongは楽曲メタデータの参照であり、完全な集約ではない。
			// 個別の譜面情報はPlayerRecord.Chartで保持するため、Chartsは空スライスで初期化する。
			Song: &entity.Song{
				ID:          row.SongID,
				DisplayID:   row.SongDisplayID,
				Title:       row.SongTitle,
				Artist:      row.SongArtist,
				GenreID:     row.SongGenreID,
				BPM:         row.SongBPM,
				ReleasedAt:  row.SongReleasedAt,
				OfficialIdx: row.SongOfficialIdx,
				Jacket:      row.SongJacket,
				Charts:      []*entity.Chart{},
				IsDeleted:   row.SongIsDeleted,
			},
			ClearLamp: &master.ClearLampType{
				ID:   row.ClearLampID,
				Name: clearLampName,
			},
			ComboLamp: &master.ComboLampType{
				ID:   row.ComboLampID,
				Name: comboLampName,
			},
			FullChain: &master.FullChainType{
				ID:   row.FullChainID,
				Name: fullChainName,
			},
			Slot: &master.Slot{
				ID:   row.SlotID,
				Name: slotName,
			},
			ChartDifficulty: &master.ChartDifficulty{
				ID:   row.ChartDifficultyID,
				Name: difficultyName,
			},
		}

		records = append(records, record)
	}

	return records, nil
}
