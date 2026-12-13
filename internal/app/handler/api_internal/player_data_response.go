package api_internal

import (
	"net/http"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	dtoroot "github.com/chunisupport/chunisupport-api/internal/dto"
	dto "github.com/chunisupport/chunisupport-api/internal/dto/api_internal"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	playerdataresult "github.com/chunisupport/chunisupport-api/internal/usecase/playerdataresult"
)

// toPlayerDataResponse はUsecaseの結果を公開APIのレスポンスへ変換します。
func toPlayerDataResponse(result *playerdataresult.Result) *dto.PlayerDataResult {
	changes := make([]dto.PlayerDataRecordChange, len(result.Changes))
	for i, change := range result.Changes {
		changes[i] = dto.PlayerDataRecordChange{
			RecordType: change.RecordType, ChangeType: change.ChangeType, Idx: change.Idx,
			Diff: change.Diff, CourseClass: change.CourseClass, Before: toPlayerDataRecordStatePointer(change.Before),
			After: toPlayerDataRecordState(change.After),
		}
	}
	skippedRecords := make([]dto.SkippedRecord, len(result.SkippedRecords))
	for i, skipped := range result.SkippedRecords {
		skippedRecords[i] = dto.SkippedRecord{RecordType: skipped.RecordType, Reason: skipped.Reason, Details: skipped.Details}
	}
	overpowerPercentDiff := toPlayerDataFloat64Diff(result.MetricDiffs.OverpowerPercent)

	return &dto.PlayerDataResult{
		AppVersion: result.AppVersion, ImportedAt: result.ImportedAt,
		Profile: dto.PlayerDataProfile{
			Name: result.Profile.Name, Level: result.Profile.Level,
			Rating: result.Profile.Rating, ClassEmblem: result.Profile.ClassEmblem,
			ClassEmblemBase: result.Profile.ClassEmblemBase, Possession: result.Profile.Possession, LastPlayedAt: result.Profile.LastPlayedAt,
			OverpowerValue: result.Profile.OverpowerValue, OverpowerPercent: result.Profile.OverpowerPercent,
		},
		Summary: dto.PlayerDataSummary{
			Name: result.Summary.Name, Level: result.Summary.Level, Rating: result.Summary.Rating,
			LastPlayedAt: result.Summary.LastPlayedAt, OverpowerValue: result.Summary.OverpowerValue,
			OverpowerPercent: result.Summary.OverpowerPercent,
		},
		MetricDiffs: dto.PlayerDataMetricDiffs{
			Rating:           toPlayerDataFloat64Diff(result.MetricDiffs.Rating),
			OverpowerValue:   toPlayerDataFloat64Diff(result.MetricDiffs.OverpowerValue),
			OverpowerPercent: &overpowerPercentDiff,
		},
		Statistics: toPlayerDataStatistics(result.Statistics), Counts: dto.PlayerDataCounts(result.Counts),
		Changes: changes, SkippedRecords: skippedRecords,
	}
}

// toPlayerDataFloat64Diff はユースケースの小数差分をAPIレスポンスへ変換します。
func toPlayerDataFloat64Diff(diff playerdataresult.Float64Diff) dto.PlayerDataFloat64Diff {
	return dto.PlayerDataFloat64Diff{Before: diff.Before, After: diff.After, Delta: diff.Delta}
}

func toPlayerDataStatistics(statistics playerdataresult.Statistics) dto.PlayerDataStatistics {
	byDifficulty := make(map[string]dto.PlayerDataStatisticsGroup, len(statistics.ByDifficulty))
	for difficulty, group := range statistics.ByDifficulty {
		byDifficulty[difficulty] = toPlayerDataStatisticsGroup(group)
	}
	return dto.PlayerDataStatistics{Overall: toPlayerDataStatisticsGroup(statistics.Overall), ByDifficulty: byDifficulty}
}

func toPlayerDataStatisticsGroup(group playerdataresult.StatisticsGroup) dto.PlayerDataStatisticsGroup {
	return dto.PlayerDataStatisticsGroup{
		TotalHighScore: dto.PlayerDataInt64Diff(group.TotalHighScore),
		RecordStatistics: dto.PlayerDataRecordStatisticsDiff{
			AJ: dto.PlayerDataIntDiff(group.RecordStatistics.AJ), FC: dto.PlayerDataIntDiff(group.RecordStatistics.FC),
			CLR: dto.PlayerDataIntDiff(group.RecordStatistics.CLR), FCH: dto.PlayerDataIntDiff(group.RecordStatistics.FCH),
			MAX: dto.PlayerDataIntDiff(group.RecordStatistics.MAX), SSSPlus: dto.PlayerDataIntDiff(group.RecordStatistics.SSSPlus),
			SSS: dto.PlayerDataIntDiff(group.RecordStatistics.SSS), SSPlus: dto.PlayerDataIntDiff(group.RecordStatistics.SSPlus),
			SS: dto.PlayerDataIntDiff(group.RecordStatistics.SS), SPlus: dto.PlayerDataIntDiff(group.RecordStatistics.SPlus),
			S:           dto.PlayerDataIntDiff(group.RecordStatistics.S),
			FCHPlatinum: dto.PlayerDataIntDiff(group.RecordStatistics.FCHPlatinum),
			FCHRainbow:  dto.PlayerDataIntDiff(group.RecordStatistics.FCHRainbow),
			Hard:        dto.PlayerDataIntDiff(group.RecordStatistics.Hard),
			Brave:       dto.PlayerDataIntDiff(group.RecordStatistics.Brave),
			Absolute:    dto.PlayerDataIntDiff(group.RecordStatistics.Absolute),
			Catastrophy: dto.PlayerDataIntDiff(group.RecordStatistics.Catastrophy),
		},
	}
}

func toPlayerDataRecordState(state playerdataresult.RecordState) dto.PlayerDataRecordState {
	return dto.PlayerDataRecordState{Score: state.Score, ClearLamp: state.ClearLamp, ComboLamp: state.ComboLamp, FullChain: state.FullChain, IsClear: state.IsClear}
}

func toPlayerDataRecordStatePointer(state *playerdataresult.RecordState) *dto.PlayerDataRecordState {
	if state == nil {
		return nil
	}
	converted := toPlayerDataRecordState(*state)
	return &converted
}

// toTemporaryPlayerDataConfirmationResponse は本人確認を求める 409 応答を作ります。
// 称号の画像URLは他のプロフィール応答と同じく、ない場合は空文字で返します。
func toTemporaryPlayerDataConfirmationResponse(profile *usecase.TemporaryPlayerDataProfile) *dto.TemporaryPlayerDataConfirmationResponse {
	honors := make([]*dtoroot.HonorDTO, 0, len(profile.Honors))
	for _, honor := range profile.Honors {
		imageURL := ""
		if honor.ImageURL != nil {
			imageURL = *honor.ImageURL
		}
		honors = append(honors, &dtoroot.HonorDTO{Slot: honor.Slot, Name: honor.Name, TypeName: honor.TypeName, ImageURL: imageURL})
	}
	return &dto.TemporaryPlayerDataConfirmationResponse{
		Error: dto.TemporaryPlayerDataConfirmationError{Status: http.StatusConflict, Code: apierror.CodeConfirmationRequired},
		Profile: dto.TemporaryPlayerDataConfirmationProfile{
			Name:             profile.Name,
			Level:            profile.Level,
			Rating:           profile.Rating,
			OverpowerValue:   profile.OverpowerValue,
			OverpowerPercent: profile.OverpowerPercent,
			ClassEmblem:      profile.ClassEmblem,
			ClassEmblemBase:  profile.ClassEmblemBase,
			Possession:       profile.Possession,
			TeamName:         profile.TeamName,
			Honors:           honors,
			LastPlayed:       profile.LastPlayed,
		},
	}
}
