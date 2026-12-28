package repository

import (
	"context"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/displayid"
)

// SongReportSummary は審査画面に表示する報告と、対象の楽曲名・難易度・現在の登録値・報告者のユーザー名です。
type SongReportSummary struct {
	Report    *entity.SongReport
	SongTitle string
	// Difficulty は通常譜面の難易度名です。楽曲の項目と WORLD'S END 譜面の報告では nil です。
	Difficulty *string
	// CurrentValue は現在の登録値です。報告時の登録値と比べ、報告後に値が変わったかを審査者が判断できるようにします。
	CurrentValue *string
	// ReporterUsername は報告者のユーザー名です。システムからの報告では nil です。
	ReporterUsername *string
}

// SongReportRepository は未処理の報告を永続化します。採用・却下した報告は削除します。
type SongReportRepository interface {
	// FindAllSummaries は未処理の報告を、報告日時の古い順（同時刻は id 順）に返します。
	FindAllSummaries(ctx context.Context) ([]*SongReportSummary, error)
	// FindByDisplayIDForUpdate は採用の処理中に同じ報告が却下・採用されないよう、報告の行だけをロックして取得します。
	// 存在しない場合は ErrSongReportNotFound を返します。
	FindByDisplayIDForUpdate(ctx context.Context, exec Executor, displayID displayid.DisplayID) (*entity.SongReport, error)
	// Create は報告を追加します。報告日時はDBの現在時刻です。
	Create(ctx context.Context, report *entity.SongReport) error
	// Delete は報告を削除します。存在しない場合は ErrSongReportNotFound を返します。
	Delete(ctx context.Context, exec Executor, displayID displayid.DisplayID) error
}
