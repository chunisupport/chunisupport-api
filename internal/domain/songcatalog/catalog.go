// Package songcatalog は通常楽曲・WORLD'S END楽曲と譜面を、同じ世代のスナップショットとして扱います。
package songcatalog

import (
	"cmp"
	"iter"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/service"
)

// MissingNotesWorldsendDifficulty はノーツ数不足譜面一覧で WORLD'S END 譜面を表す難易度名です。
const MissingNotesWorldsendDifficulty = "WORLDSEND"

// MissingNotesChart はノーツ数が未設定または0の譜面を、ジャケットIDと難易度の組で表します。
type MissingNotesChart struct {
	JacketImgID string
	Difficulty  string
}

// Catalog はDBの同一時点から読み取った楽曲・譜面と、その世代の更新時刻をまとめた不変のスナップショットです。
// プロセス内で共有するため、構築時と取得時の両方で複製し、利用側の変更が他のリクエストへ伝わらないようにします。
// 楽曲と更新時刻を1つの値として差し替えることで、更新時刻だけが新しい世代へ先行することを防ぎます。
type Catalog struct {
	revision                  uint64
	songs                     []*entity.Song
	songsByDisplayID          map[string]*entity.Song
	worldsendSongs            []*entity.WorldsendSongWithChart
	worldsendSongsByDisplayID map[string]*entity.WorldsendSongWithChart
	updatedAt                 *time.Time
	// overpowerTotal と songMaxOverpowers は OVER POWER 割合の分母です。
	// 楽曲と同じ世代で算出するため、楽曲の差し替えと分母の更新がずれません。
	overpowerTotal     float64
	songMaxOverpowers  map[int]SongMaxOverpower
	missingNotesCharts []MissingNotesChart
}

// SongMaxOverpower は有効な通常楽曲1曲の理論値OVER POWERです。
type SongMaxOverpower struct {
	// All は全譜面のうち最大定数の譜面から求めた値です。
	All float64
	// WithoutUltima はULTIMAを除いた譜面から求めた値で、ULTIMAだけ未解禁の楽曲に使います。
	// ULTIMA以外の譜面がない楽曲は0です（分子にも通常譜面が残らないため分母と整合します）。
	WithoutUltima float64
}

// New は世代番号・通常楽曲・WORLD'S END楽曲・更新時刻からスナップショットを生成します。
// 引数は複製して保持するため、呼び出し側が後から変更しても公開データは変わりません。
// 取得時の並び順を保証するため、構築時に楽曲IDの昇順へ並べ替えます。
func New(revision uint64, songs []*entity.Song, worldsendSongs []*entity.WorldsendSongWithChart, updatedAt *time.Time) *Catalog {
	clonedSongs := cloneSongs(songs, true)
	slices.SortStableFunc(clonedSongs, func(a, b *entity.Song) int {
		return cmp.Compare(a.ID, b.ID)
	})
	clonedWorldsendSongs := cloneWorldsendSongs(worldsendSongs, true)
	slices.SortStableFunc(clonedWorldsendSongs, func(a, b *entity.WorldsendSongWithChart) int {
		return cmp.Compare(a.Song.ID, b.Song.ID)
	})
	songsByDisplayID := make(map[string]*entity.Song, len(clonedSongs))
	for _, song := range clonedSongs {
		if song.DisplayID != "" {
			songsByDisplayID[song.DisplayID] = song
		}
	}
	worldsendSongsByDisplayID := make(map[string]*entity.WorldsendSongWithChart, len(clonedWorldsendSongs))
	for _, ws := range clonedWorldsendSongs {
		if ws.Song.DisplayID != "" {
			worldsendSongsByDisplayID[ws.Song.DisplayID] = ws
		}
	}
	catalog := &Catalog{
		revision:                  revision,
		songs:                     clonedSongs,
		songsByDisplayID:          songsByDisplayID,
		worldsendSongs:            clonedWorldsendSongs,
		worldsendSongsByDisplayID: worldsendSongsByDisplayID,
		updatedAt:                 cloneTime(updatedAt),
		songMaxOverpowers:         make(map[int]SongMaxOverpower, len(clonedSongs)),
		missingNotesCharts:        buildMissingNotesCharts(clonedSongs, clonedWorldsendSongs),
	}
	for _, song := range clonedSongs {
		if !song.IsActive() {
			continue
		}
		var maxConst, maxConstWithoutUltima float64
		for _, chart := range song.Charts {
			constant := chart.Const.Float64()
			maxConst = max(maxConst, constant)
			if chart.DifficultyID != entity.DifficultyIDUltima {
				maxConstWithoutUltima = max(maxConstWithoutUltima, constant)
			}
		}
		maxOverpower := SongMaxOverpower{
			All:           service.CalcSongMaxOP(maxConst),
			WithoutUltima: service.CalcSongMaxOP(maxConstWithoutUltima),
		}
		catalog.songMaxOverpowers[song.ID] = maxOverpower
		catalog.overpowerTotal += maxOverpower.All
	}
	return catalog
}

// OverpowerTotal は有効な通常楽曲すべての理論値OVER POWERの合計を返します。
func (c *Catalog) OverpowerTotal() float64 {
	return c.overpowerTotal
}

// SongMaxOverpowers は有効な通常楽曲ごとの理論値OVER POWERを列挙します。
// 不変の内部データを複製せずに読み取らせるため、マップではなくイテレータで返します。
func (c *Catalog) SongMaxOverpowers() iter.Seq2[int, SongMaxOverpower] {
	return maps.All(c.songMaxOverpowers)
}

// Revision はスナップショットを構築したときのDB上の変更世代を返します。
func (c *Catalog) Revision() uint64 {
	return c.revision
}

// UpdatedAt はこの世代の楽曲・譜面の更新時刻の最大値を返します。対象データがない場合は nil です。
func (c *Catalog) UpdatedAt() *time.Time {
	return cloneTime(c.updatedAt)
}

// Songs は通常楽曲を譜面付きで複製して返します。並び順は楽曲IDの昇順です。
// includeDeleted が false の場合、削除済み楽曲は除外します。
func (c *Catalog) Songs(includeDeleted bool) []*entity.Song {
	return cloneSongs(c.songs, includeDeleted)
}

// WorldsendSongs は WORLD'S END 楽曲を譜面付きで複製して返します。並び順は楽曲IDの昇順です。
// includeDeleted が false の場合、削除済み楽曲は除外します。
func (c *Catalog) WorldsendSongs(includeDeleted bool) []*entity.WorldsendSongWithChart {
	return cloneWorldsendSongs(c.worldsendSongs, includeDeleted)
}

// SongByDisplayID は表示用IDに一致する通常楽曲を譜面付きで複製して返します。
// includeDeleted が false の場合、削除済み楽曲は除外します。
func (c *Catalog) SongByDisplayID(displayID string, includeDeleted bool) (*entity.Song, bool) {
	song, ok := c.songsByDisplayID[displayID]
	if !ok || (!includeDeleted && !song.IsActive()) {
		return nil, false
	}
	return song.Clone(), true
}

// WorldsendSongByDisplayID は表示用IDに一致する WORLD'S END 楽曲を譜面付きで複製して返します。
// includeDeleted が false の場合、削除済み楽曲は除外します。
func (c *Catalog) WorldsendSongByDisplayID(displayID string, includeDeleted bool) (*entity.WorldsendSongWithChart, bool) {
	song, ok := c.worldsendSongsByDisplayID[displayID]
	if !ok || (!includeDeleted && !song.Song.IsActive()) {
		return nil, false
	}
	return song.Clone(), true
}

// MissingNotesCharts は有効な楽曲のうちノーツ数が未設定または0の譜面一覧を複製して返します。
// ジャケットIDを持たない楽曲は照合できないため除外します。
func (c *Catalog) MissingNotesCharts() []MissingNotesChart {
	if len(c.missingNotesCharts) == 0 {
		return []MissingNotesChart{}
	}
	return slices.Clone(c.missingNotesCharts)
}

func buildMissingNotesCharts(songs []*entity.Song, worldsendSongs []*entity.WorldsendSongWithChart) []MissingNotesChart {
	result := make([]MissingNotesChart, 0)
	for _, song := range songs {
		if song == nil || !song.IsActive() || song.Jacket == nil {
			continue
		}
		jacketID := strings.TrimSpace(*song.Jacket)
		if jacketID == "" {
			continue
		}
		charts := slices.Clone(song.Charts)
		slices.SortStableFunc(charts, func(a, b *entity.Chart) int {
			if a == nil && b == nil {
				return 0
			}
			if a == nil {
				return 1
			}
			if b == nil {
				return -1
			}
			return cmp.Compare(a.DifficultyID, b.DifficultyID)
		})
		for _, chart := range charts {
			if chart == nil {
				continue
			}
			if chart.Notes != nil && int(*chart.Notes) > 0 {
				continue
			}
			difficulty, ok := service.DifficultyNameByID(chart.DifficultyID)
			if !ok {
				continue
			}
			result = append(result, MissingNotesChart{
				JacketImgID: jacketID,
				Difficulty:  difficulty,
			})
		}
	}
	for _, ws := range worldsendSongs {
		if ws == nil || ws.Song == nil || !ws.Song.IsActive() || ws.Song.Jacket == nil || ws.Chart == nil {
			continue
		}
		jacketID := strings.TrimSpace(*ws.Song.Jacket)
		if jacketID == "" {
			continue
		}
		if ws.Chart.Notes != nil && int(*ws.Chart.Notes) > 0 {
			continue
		}
		result = append(result, MissingNotesChart{
			JacketImgID: jacketID,
			Difficulty:  MissingNotesWorldsendDifficulty,
		})
	}
	return result
}

func cloneSongs(songs []*entity.Song, includeDeleted bool) []*entity.Song {
	result := make([]*entity.Song, 0, len(songs))
	for _, song := range songs {
		if !includeDeleted && !song.IsActive() {
			continue
		}
		result = append(result, song.Clone())
	}
	return result
}

func cloneWorldsendSongs(songs []*entity.WorldsendSongWithChart, includeDeleted bool) []*entity.WorldsendSongWithChart {
	result := make([]*entity.WorldsendSongWithChart, 0, len(songs))
	for _, song := range songs {
		if !includeDeleted && !song.Song.IsActive() {
			continue
		}
		result = append(result, song.Clone())
	}
	return result
}

func cloneTime(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	return new(*t)
}
