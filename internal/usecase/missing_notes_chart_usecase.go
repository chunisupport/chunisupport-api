package usecase

import (
	"context"
	"errors"

	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
)

// MissingNotesChartOutput はノーツ数が未設定または0の譜面を表します。
type MissingNotesChartOutput struct {
	JacketImgID string
	Difficulty  string
}

// MissingNotesChartUsecase はノーツ数不足譜面の一覧取得ユースケースを提供します。
type MissingNotesChartUsecase interface {
	// List は有効な楽曲のうちノーツ数が未設定または0の譜面一覧を返します。
	List(ctx context.Context) ([]MissingNotesChartOutput, error)
}

type missingNotesChartUsecaseImpl struct {
	songCatalog repository.SongCatalogProvider
}

// NewMissingNotesChartUsecase は MissingNotesChartUsecase を生成します。
func NewMissingNotesChartUsecase(songCatalog repository.SongCatalogProvider) MissingNotesChartUsecase {
	return &missingNotesChartUsecaseImpl{songCatalog: songCatalog}
}

// List は公開中の楽曲カタログからノーツ数不足譜面の一覧を取得して返します。
// 通常はメモリ上のスナップショットを参照するため、DBへ問い合わせません。
func (u *missingNotesChartUsecaseImpl) List(ctx context.Context) ([]MissingNotesChartOutput, error) {
	if u.songCatalog == nil {
		return nil, errors.Join(ErrInternalError, errors.New("song catalog is not configured"))
	}
	catalog, err := u.songCatalog.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	charts := catalog.MissingNotesCharts()
	result := make([]MissingNotesChartOutput, 0, len(charts))
	for _, chart := range charts {
		result = append(result, MissingNotesChartOutput{
			JacketImgID: chart.JacketImgID,
			Difficulty:  chart.Difficulty,
		})
	}
	return result, nil
}
