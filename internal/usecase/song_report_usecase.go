package usecase

import (
	"context"
	"errors"
	"fmt"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/displayid"
)

// SongReportInput はログイン済みユーザーが送る楽曲・譜面データの報告です。
type SongReportInput struct {
	Field string
	// Difficulty は通常楽曲の譜面の項目で対象譜面を指定する難易度名（大文字）です。
	Difficulty *string
	Value      string
}

// SongReportUsecase は楽曲・譜面データの報告の受け付けと審査を提供します。
type SongReportUsecase interface {
	ReportSong(ctx context.Context, reporterUserID int, songID string, input SongReportInput) (*entity.SongReport, error)
	ReportWorldsendSong(ctx context.Context, reporterUserID int, songID string, input SongReportInput) (*entity.SongReport, error)
	List(ctx context.Context) ([]*repository.SongReportSummary, error)
	// Accept は提案値を楽曲・譜面に反映し、報告を削除します。
	Accept(ctx context.Context, id string) error
	// Reject は楽曲・譜面を変更せずに報告を削除します。
	Reject(ctx context.Context, id string) error
}

type songReportUsecase struct {
	reportRepo      repository.SongReportRepository
	songRepo        repository.SongRepository
	worldsendRepo   repository.WorldsendChartRepository
	masterCache     repository.SongMasterProvider
	tm              TransactionManager
	defaultExecutor repository.Executor
	songCatalog     repository.SongCatalogProvider
}

// NewSongReportUsecase は報告ユースケースを生成します。
// songCatalog は採用で楽曲・譜面を変更した後に、APIの楽曲カタログを同期的に再構築するために使います。
func NewSongReportUsecase(
	reportRepo repository.SongReportRepository,
	songRepo repository.SongRepository,
	worldsendRepo repository.WorldsendChartRepository,
	masterCache repository.SongMasterProvider,
	tm TransactionManager,
	defaultExecutor repository.Executor,
	songCatalog repository.SongCatalogProvider,
) SongReportUsecase {
	return &songReportUsecase{
		reportRepo:      reportRepo,
		songRepo:        songRepo,
		worldsendRepo:   worldsendRepo,
		masterCache:     masterCache,
		tm:              tm,
		defaultExecutor: defaultExecutor,
		songCatalog:     songCatalog,
	}
}

// ReportSong は通常楽曲への報告を受け付けます。報告時点では楽曲・譜面を変更しません。
func (u *songReportUsecase) ReportSong(ctx context.Context, reporterUserID int, songID string, input SongReportInput) (*entity.SongReport, error) {
	song, err := u.songRepo.FindByDisplayID(ctx, u.defaultExecutor, songID)
	if err != nil {
		return nil, err
	}
	// 削除済み楽曲は一般の楽曲詳細に出ないため、報告でも存在しない楽曲として扱います。
	if !song.IsActive() {
		return nil, repository.ErrSongNotFound
	}
	var difficultyID *int
	if input.Difficulty != nil {
		masters := u.masterCache.SongMasters()
		if masters == nil {
			return nil, fmt.Errorf("master cache is not initialized")
		}
		difficulty, ok := masters.Difficulties[*input.Difficulty]
		if !ok {
			return nil, fmt.Errorf("%w: unknown difficulty %q", ErrInvalidSongReportInput, *input.Difficulty)
		}
		difficultyID = &difficulty.ID
	}
	return u.create(ctx, func(id string) (*entity.SongReport, error) {
		return entity.NewSongReportForSong(id, song, input.Field, difficultyID, input.Value, &reporterUserID)
	})
}

// ReportWorldsendSong は WORLD'S END 楽曲への報告を受け付けます。1曲1譜面のため input.Difficulty は使いません。
func (u *songReportUsecase) ReportWorldsendSong(ctx context.Context, reporterUserID int, songID string, input SongReportInput) (*entity.SongReport, error) {
	ws, err := u.worldsendRepo.FindByDisplayID(ctx, u.defaultExecutor, songID)
	if err != nil {
		return nil, err
	}
	if !ws.Song.IsActive() {
		return nil, repository.ErrSongNotFound
	}
	return u.create(ctx, func(id string) (*entity.SongReport, error) {
		return entity.NewSongReportForWorldsend(id, ws, input.Field, input.Value, &reporterUserID)
	})
}

// create はIDを乱数で採番して報告を生成・保存します。
// 存在しない難易度の譜面は 404 で返すため、ErrChartNotFound だけは入力エラーで包みません。
func (u *songReportUsecase) create(ctx context.Context, newReport func(id string) (*entity.SongReport, error)) (*entity.SongReport, error) {
	displayID, err := displayid.Generate()
	if err != nil {
		return nil, err
	}
	report, err := newReport(displayID.String())
	if err != nil {
		if errors.Is(err, entity.ErrChartNotFound) {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %w", ErrInvalidSongReportInput, err)
	}
	if err := u.reportRepo.Create(ctx, report); err != nil {
		return nil, err
	}
	return report, nil
}

// List は未処理の報告を、審査に必要な現在の登録値とともに返します。
func (u *songReportUsecase) List(ctx context.Context) ([]*repository.SongReportSummary, error) {
	return u.reportRepo.FindAllSummaries(ctx)
}

// Accept は報告・楽曲の順にロックし、提案値の反映と報告の削除を1つのトランザクションで行います。
func (u *songReportUsecase) Accept(ctx context.Context, id string) error {
	displayID, err := parseSongReportID(id)
	if err != nil {
		return err
	}
	err = u.tm.Transactional(ctx, func(tx repository.Executor) error {
		report, err := u.reportRepo.FindByDisplayIDForUpdate(ctx, tx, displayID)
		if err != nil {
			return err
		}
		if report.IsWorldsend {
			ws, err := u.worldsendRepo.FindByDisplayIDForChange(ctx, tx, report.SongDisplayID)
			if err != nil {
				return err
			}
			if !ws.Song.IsActive() {
				return repository.ErrSongNotFound
			}
			if err := report.ApplyToWorldsend(ws); err != nil {
				return err
			}
			if err := u.worldsendRepo.UpdateSongs(ctx, tx, []*repository.WorldsendUpdate{{Song: ws.Song, Chart: ws.Chart}}); err != nil {
				return err
			}
		} else {
			song, err := u.songRepo.FindByDisplayIDForChange(ctx, tx, report.SongDisplayID)
			if err != nil {
				return err
			}
			// WORLD'S END の更新は削除済み楽曲に書き込めないため、通常楽曲も削除済みなら採用せず、却下だけを許します。
			if !song.IsActive() {
				return repository.ErrSongNotFound
			}
			if err := report.ApplyToSong(song); err != nil {
				return err
			}
			if err := u.songRepo.Save(ctx, tx, song); err != nil {
				return err
			}
		}
		return u.reportRepo.Delete(ctx, tx, displayID)
	})
	if err != nil {
		return err
	}
	refreshSongCatalog(ctx, u.songCatalog)
	return nil
}

// Reject は報告を削除します。
func (u *songReportUsecase) Reject(ctx context.Context, id string) error {
	displayID, err := parseSongReportID(id)
	if err != nil {
		return err
	}
	return u.reportRepo.Delete(ctx, u.defaultExecutor, displayID)
}

// parseSongReportID は形式の不正なIDを、存在しない報告として扱います。
func parseSongReportID(id string) (displayid.DisplayID, error) {
	displayID, err := displayid.NewDisplayID(id)
	if err != nil {
		return "", fmt.Errorf("%w: %w", repository.ErrSongReportNotFound, err)
	}
	return displayID, nil
}
