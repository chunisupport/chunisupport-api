package repository

import (
	"context"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
)

// SongUpdate は通常楽曲と譜面の更新情報を表します。
// UpdateWikiPageTitle が false の場合、Song.WikiPageTitle は無視して既存値を維持します。
// Wiki ページタイトルは楽曲データ収集バッチも書き込むため、読み取った値の書き戻しではなく
// SQL 上で既存値を維持し、並行更新による消失を防ぎます。
// UnlockRequired と IsNew が nil の場合も同じ理由で既存値を維持し、Song.UnlockRequired と Song.IsNew は参照しません。
type SongUpdate struct {
	Song                *entity.Song
	UpdateWikiPageTitle bool
	UnlockRequired      *bool
	IsNew               *bool
	NewChart            *entity.Chart
}

// SongRepository は楽曲に関する永続化を扱うリポジトリです。
// 他のリポジトリと同様に、全メソッドでExecutorを受け取り、
// UseCase層からのトランザクション制御を可能にします。
type SongRepository interface {
	// FindAllExcludingWorldsend はWORLD'S END以外の全楽曲を取得します。
	// includeDeletedがfalseの場合、削除済み楽曲は除外されます。
	// 各楽曲には関連する譜面情報が含まれます。
	FindAllExcludingWorldsend(ctx context.Context, exec Executor, includeDeleted bool) ([]*entity.Song, error)

	// FindByDisplayID は指定されたDisplayIDの通常楽曲（WORLD'S END除く）を取得します。
	// 削除済み楽曲も取得します。
	// 各楽曲には関連する譜面情報が含まれます。
	FindByDisplayID(ctx context.Context, exec Executor, displayID string) (*entity.Song, error)

	// FindByOfficialIdxForChange は指定された公式IDの通常楽曲を変更用に排他的に取得します。
	// 論理削除済みの楽曲も含め、関連する譜面とともに取得します。
	FindByOfficialIdxForChange(ctx context.Context, exec Executor, officialIdx string) (*entity.Song, error)

	// FindByDisplayIDs は指定されたDisplayIDのリストに該当する通常楽曲（WORLD'S END除く）を取得します。
	// 存在しないDisplayIDがある場合でもエラーにはせず、存在する楽曲のみを返します。
	// 各楽曲には関連する譜面情報が含まれます。
	FindByDisplayIDs(ctx context.Context, exec Executor, displayIDs []string) ([]*entity.Song, error)

	// FindByDisplayIDsForChange は指定された複数の通常楽曲と譜面を変更用にロックします。
	FindByDisplayIDsForChange(ctx context.Context, exec Executor, displayIDs []string) ([]*entity.Song, error)

	// FindLatestUpdatedAt は songs, charts, worldsend_charts の updated_at の最大値を返します。
	// 対象データが存在しない場合は nil を返します。
	FindLatestUpdatedAt(ctx context.Context, exec Executor) (*time.Time, error)

	// Save は楽曲集約（楽曲本体と既存譜面）の現在の状態を永続化します。
	// 譜面の追加・削除は行いません。
	// 対象が存在しない場合は ErrSongNotFound を返します。
	Save(ctx context.Context, exec Executor, song *entity.Song) error

	// UpdateSongs は楽曲および譜面情報を一括更新します。
	// NewChart が指定される場合は、呼び出し側でロックした集約に対し検証・追加済みの譜面を永続化します。
	// トランザクション管理はUseCase層（TransactionManager経由）で行います。
	// 存在しない楽曲がある場合は ErrSongNotFound、存在しない譜面がある場合は entity.ErrChartNotFound、
	// display_id が重複している場合は ErrDuplicateDisplayID を返します。
	UpdateSongs(ctx context.Context, exec Executor, updates []*SongUpdate) error

	// UpdateLockedSongs は UpdateSongs と同じ更新を、呼び出し側が FindByDisplayIDsForChange でロック・取得した楽曲を使って行います。
	// 追加譜面の検証のためにロック取得した集約を、更新時に再取得せず共有するために使います。
	UpdateLockedSongs(ctx context.Context, exec Executor, lockedSongs []*entity.Song, updates []*SongUpdate) error

	// DeleteUltimaChart は呼び出し側でロック済みの ULTIMA 譜面を、参照がない場合だけ物理削除します。
	DeleteUltimaChart(ctx context.Context, exec Executor, chartID int) error

	// FindByDisplayIDForChange は指定されたDisplayIDの通常楽曲を変更用に排他的に取得します。
	// 論理削除済みの楽曲も含めて取得します。
	// 各楽曲には関連する譜面情報が含まれます。
	// 対象が存在しない場合は ErrSongNotFound を返します。
	FindByDisplayIDForChange(ctx context.Context, exec Executor, displayID string) (*entity.Song, error)

	// Create は新規楽曲を songs および charts テーブルに追加します。
	// display_id 重複時は ErrDuplicateDisplayID を、official_idx 重複時は ErrDuplicateOfficialIdx を返します。
	Create(ctx context.Context, exec Executor, song *entity.Song) (*entity.Song, error)
}
