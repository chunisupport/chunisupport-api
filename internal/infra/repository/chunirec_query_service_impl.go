package repository

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/chartconstant"
	"github.com/jmoiron/sqlx"
)

var _ domainrepo.ChunirecQueryService = (*ChunirecQueryService)(nil)

type ChunirecQueryService struct {
	db             *sqlx.DB
	masterProvider recordMasterProvider
}

// NewChunirecQueryService は chunirec互換APIの参照サービスを生成します。
// masterProvider は起動時にプリロードしたマスタで、レコードの名称と難易度の表示順の解決に使います。
func NewChunirecQueryService(db *sqlx.DB, masterProvider recordMasterProvider) *ChunirecQueryService {
	return &ChunirecQueryService{db: db, masterProvider: masterProvider}
}

type chunirecProfileRow struct {
	Name              string         `db:"name"`
	Level             int            `db:"level"`
	Rating            *float64       `db:"rating"`
	ClassEmblemID     *int           `db:"class_emblem_id"`
	ClassEmblemBaseID *int           `db:"class_emblem_base_id"`
	Title             sql.NullString `db:"title"`
	TitleRarity       sql.NullString `db:"title_rarity"`
	UpdatedAt         time.Time      `db:"updated_at"`
}

type chunirecRecordRow struct {
	SongID         int                         `db:"song_id"`
	ID             string                      `db:"id"`
	Title          string                      `db:"title"`
	DifficultyID   int                         `db:"difficulty_id"`
	GenreID        int                         `db:"genre_id"`
	Const          chartconstant.ChartConstant `db:"const"`
	IsConstUnknown bool                        `db:"is_const_unknown"`
	Score          uint32                      `db:"score"`
	ClearLampID    int                         `db:"clear_lamp_id"`
	ComboLampID    int                         `db:"combo_lamp_id"`
	FullChainID    int                         `db:"full_chain_id"`
	UpdatedAt      time.Time                   `db:"updated_at"`
}

func (q *ChunirecQueryService) FindProfileByPlayerID(ctx context.Context, playerID int) (*domainrepo.ChunirecProfile, error) {
	const query = `
		SELECT
			p.player_name AS name,
			p.player_level AS level,
			p.calculated_player_rating AS rating,
			p.class_emblem_id AS class_emblem_id,
			p.class_emblem_base_id AS class_emblem_base_id,
			h.name AS title,
			ht.name AS title_rarity,
			p.updated_at AS updated_at
		FROM players p
		LEFT JOIN player_honors ph ON ph.player_id = p.id AND ph.slot = 1
		LEFT JOIN honors h ON h.id = ph.honor_id
		LEFT JOIN honor_types ht ON ht.id = h.honor_type_id
		WHERE p.id = ?
		LIMIT 1
	`

	var row chunirecProfileRow
	if err := q.db.GetContext(ctx, &row, query, playerID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, wrapChunirecQueryError("find profile", err)
	}

	profile := &domainrepo.ChunirecProfile{
		Name:              row.Name,
		Level:             row.Level,
		Rating:            row.Rating,
		ClassEmblemID:     row.ClassEmblemID,
		ClassEmblemBaseID: row.ClassEmblemBaseID,
		UpdatedAt:         row.UpdatedAt,
	}
	if row.Title.Valid && row.TitleRarity.Valid {
		profile.Title = &row.Title.String
		profile.TitleRarity = &row.TitleRarity.String
	}
	return profile, nil
}

func (q *ChunirecQueryService) ListRecordsByPlayerID(ctx context.Context, playerID int) ([]*domainrepo.ChunirecRecord, error) {
	// マスタ表はJOINせずIDだけを取得し、名称と難易度の表示順はプリロード済みマスタから解決します。
	const query = `
		SELECT
			s.id AS song_id,
			s.display_id AS id,
			s.title AS title,
			c.difficulty_id AS difficulty_id,
			s.genre_id AS genre_id,
			c.const AS const,
			c.is_const_unknown AS is_const_unknown,
			pr.score AS score,
			pr.clear_lamp_id AS clear_lamp_id,
			pr.combo_lamp_id AS combo_lamp_id,
			pr.full_chain_id AS full_chain_id,
			pr.updated_at AS updated_at
		FROM player_records pr
		INNER JOIN charts c ON c.id = pr.chart_id
		INNER JOIN songs s ON s.id = c.song_id
		WHERE pr.player_id = ?
		  AND s.is_deleted = 0
		  AND s.is_worldsend = 0
	`

	var rows []chunirecRecordRow
	if err := q.db.SelectContext(ctx, &rows, query, playerID); err != nil {
		return nil, wrapChunirecQueryError("list records", err)
	}

	songMasters := q.masterProvider.SongMasters()
	lampMasters := q.masterProvider.PlayerDataMasters()
	sortOrders := songMasters.DifficultySortOrderByID()
	slices.SortFunc(rows, func(a, b chunirecRecordRow) int {
		return cmp.Or(
			cmp.Compare(a.SongID, b.SongID),
			cmp.Compare(sortOrders[a.DifficultyID], sortOrders[b.DifficultyID]),
		)
	})

	records := make([]*domainrepo.ChunirecRecord, 0, len(rows))
	for _, row := range rows {
		if row.UpdatedAt.IsZero() {
			continue
		}
		difficulty, err := resolveMasterName("difficulties", songMasters.DifficultyNamesByID, row.DifficultyID)
		if err != nil {
			return nil, wrapChunirecQueryError("list records", err)
		}
		records = append(records, &domainrepo.ChunirecRecord{
			ID:         row.ID,
			Title:      row.Title,
			Difficulty: difficulty,
			// ジャンルとランプは任意項目のため、解決できないIDは従来のLEFT JOINと同じく未設定として扱います。
			Genre:          songMasters.GenreNamesByID[row.GenreID],
			Const:          row.Const,
			IsConstUnknown: row.IsConstUnknown,
			Score:          row.Score,
			ClearLamp:      chunirecLamp(lampMasters.ClearLampNamesByID[row.ClearLampID]),
			ComboLamp:      chunirecLamp(lampMasters.ComboLampNamesByID[row.ComboLampID]),
			FullChain:      chunirecLamp(lampMasters.FullChainNamesByID[row.FullChainID]),
			UpdatedAt:      row.UpdatedAt,
		})
	}
	return records, nil
}

// NONEはランプの取得を示さないため、互換レスポンスでは未取得として扱う。
func chunirecLamp(lamp string) *string {
	if lamp == "" || lamp == "NONE" || lamp == "none" {
		return nil
	}
	return &lamp
}

func wrapChunirecQueryError(operation string, err error) error {
	return fmt.Errorf("%w: chunirec %s: %w", domainrepo.ErrRepositoryOperationFailed, operation, err)
}
