package apierror

import (
	"errors"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/songbatch"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
)

// FromUsecaseError はユースケース層のエラーをAPIErrorに変換します
func FromUsecaseError(err error) *APIError {
	if err == nil {
		return nil
	}

	// プレイヤーデータの独自エラーは usecase がレスポンスの分類を明示したものです。
	// Validation / Conflict は原因エラーを Unwrap で保持しているため、原因側の sentinel が下の switch に先にマッチしないよう最初に判定します。
	// PlayerDataValidationError
	if _, ok := errors.AsType[*usecase.PlayerDataValidationError](err); ok {
		return ErrValidationFailed.WithInternal(err)
	}

	// PlayerDataNotFoundError
	if _, ok := errors.AsType[*usecase.PlayerDataNotFoundError](err); ok {
		return ErrResourceNotFound.WithInternal(err)
	}

	// PlayerDataConflictError
	if _, ok := errors.AsType[*usecase.PlayerDataConflictError](err); ok {
		return ErrConflict.WithInternal(err)
	}

	// セキュリティ上の理由により、詳細なエラーは汎用的なエラーにマッピングされます
	switch {
	case errors.Is(err, entity.ErrPlayerAccountMismatch):
		return ErrPlayerAccountMismatch.WithInternal(err)
	case errors.Is(err, usecase.ErrUsernameChangeConflict):
		return ErrUsernameTaken.WithInternal(err)
	case errors.Is(err, usecase.ErrUsernameChangeForbidden):
		return ErrUsernameForbidden.WithInternal(err)
	case errors.Is(err, usecase.ErrUsernameTaken):
		return ErrRegistrationFailed.WithInternal(err)
	case errors.Is(err, usecase.ErrUsernameForbidden):
		return ErrRegistrationFailed.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidCredentials):
		return ErrInvalidCredentials.WithInternal(err)
	case errors.Is(err, usecase.ErrRecentSignInAuthTimeMissing):
		return ErrRecentSignInRequired.WithInternal(err)
	case errors.Is(err, usecase.ErrRecentSignInRequired):
		return ErrRecentSignInRequired.WithInternal(err)
	case errors.Is(err, usecase.ErrMaintenanceMode):
		return ErrMaintenanceMode.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidMaintenanceComment):
		return ErrBadRequest.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidMaintenanceSchedule):
		return ErrBadRequest.WithInternal(err)
	case errors.Is(err, usecase.ErrMaintenanceAlreadyStarted):
		return ErrConflict.WithInternal(err)
	case errors.Is(err, usecase.ErrNoPendingMaintenanceSchedule):
		return ErrConflict.WithInternal(err)
	case errors.Is(err, usecase.ErrChartConstantResearchUnavailable):
		return ErrConflict.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidIDToken):
		return ErrInvalidToken.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidTurnstileToken):
		return ErrInvalidTurnstileToken.WithInternal(err)
	case errors.Is(err, usecase.ErrFirebaseUIDAlreadyLinked):
		return ErrFirebaseUIDAlreadyLinked.WithInternal(err)
	case errors.Is(err, usecase.ErrFirebaseAccountUnchanged):
		return ErrFirebaseAccountUnchanged.WithInternal(err)
	case errors.Is(err, repository.ErrUserConflict):
		return ErrConflict.WithInternal(err)
	case errors.Is(err, usecase.ErrUserNotFound):
		return ErrUserNotFound.WithInternal(err)
	case errors.Is(err, usecase.ErrUserPrivate):
		return ErrUserNotFound.WithInternal(err) // 403 → 404 でユーザー存在を隠蔽
	case errors.Is(err, usecase.ErrPlayerNotLinked):
		return ErrPlayerNotLinked.WithInternal(err)
	case errors.Is(err, usecase.ErrPlayerMetricHistoryNotFound):
		return ErrPlayerMetricHistoryNotFound.WithInternal(err)
	case errors.Is(err, usecase.ErrDataTransferPlayerNotFound):
		return ErrDataTransferPlayerNotFound.WithInternal(err)
	case errors.Is(err, usecase.ErrDataTransferInvalidFile):
		return ErrDataTransferInvalidFile.WithInternal(err)
	case errors.Is(err, usecase.ErrDataTransferInvalidSignature):
		return ErrDataTransferInvalidSignature.WithInternal(err)
	case errors.Is(err, usecase.ErrDataTransferUnsupportedSchema):
		return ErrDataTransferUnsupportedSchema.WithInternal(err)
	case errors.Is(err, usecase.ErrDataTransferInvalidData):
		return ErrDataTransferInvalidData.WithInternal(err)
	case errors.Is(err, usecase.ErrDataTransferUnresolvedReference):
		return ErrDataTransferUnresolvedReference.WithInternal(err)
	case errors.Is(err, usecase.ErrDataTransferDestinationNotEmpty):
		return ErrDataTransferDestinationNotEmpty.WithInternal(err)
	case errors.Is(err, usecase.ErrDataTransferPayloadTooLarge):
		return ErrPayloadTooLarge.WithInternal(err)

	case errors.Is(err, usecase.ErrOperationFailed):
		return ErrOperationFailed.WithInternal(err)
	case errors.Is(err, usecase.ErrInternalError):
		return ErrInternalError.WithInternal(err)
	case errors.Is(err, usecase.ErrAdminRequired), errors.Is(err, usecase.ErrCannotDeleteSelf):
		return ErrForbidden.WithInternal(err)
	case errors.Is(err, usecase.ErrLastAdminCannotDeleteAccount):
		return ErrLastAdminCannotDeleteAccount.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidAPIToken):
		return ErrInvalidToken.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidAPITokenName):
		return ErrInvalidAPITokenName.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidAPITokenID):
		return ErrInvalidAPITokenID.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidAPITokenPermission):
		return ErrInvalidAPITokenPermission.WithInternal(err)
	case errors.Is(err, usecase.ErrAPITokenWritePermissionDenied):
		return ErrForbidden.WithInternal(err)
	case errors.Is(err, usecase.ErrAPITokenNotFound):
		return ErrAPITokenNotFound.WithInternal(err)
	case errors.Is(err, usecase.ErrAPITokenLimitExceeded):
		return ErrAPITokenLimitExceeded.WithInternal(err)
	case errors.Is(err, usecase.ErrAPITokenNameConflict):
		return ErrAPITokenNameConflict.WithInternal(err)
	case errors.Is(err, repository.ErrSongNotFound):
		return ErrSongNotFound.WithInternal(err)
	case errors.Is(err, entity.ErrChartNotFound):
		return ErrChartNotFound.WithInternal(err)
	case errors.Is(err, entity.ErrChartConstantOutOfLevel):
		return ErrChartConstantOutOfLevel.WithInternal(err)
	case errors.Is(err, entity.ErrUltimaAlreadyExists):
		return ErrUltimaAlreadyExists.WithInternal(err)
	case errors.Is(err, repository.ErrUltimaInUse):
		return ErrUltimaInUse.WithInternal(err)
	case errors.Is(err, repository.ErrDuplicateOfficialIdx):
		return ErrDuplicateOfficialIdx.WithInternal(err)
	case errors.Is(err, usecase.ErrCourseNotFound), errors.Is(err, repository.ErrCourseNotFound):
		return ErrNotFound.WithInternal(err)
	case errors.Is(err, repository.ErrCourseClassNotFound):
		return ErrValidationFailed.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidCourseInput):
		return ErrValidationFailed.WithInternal(err)
	case errors.Is(err, repository.ErrHonorNotFound):
		return ErrNotFound.WithInternal(err)
	case errors.Is(err, repository.ErrHonorConflict):
		return ErrConflict.WithInternal(err)
	case errors.Is(err, repository.ErrAppAnnouncementNotFound):
		return ErrNotFound.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidAppAnnouncementInput):
		return ErrValidationFailed.WithInternal(err)
	case errors.Is(err, repository.ErrVersionNotFound):
		return ErrVersionNotFound.WithInternal(err)
	case errors.Is(err, repository.ErrVersionConflict):
		return ErrVersionNameConflict.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidVersionInput):
		return ErrInvalidVersionInput.WithInternal(err)
	case errors.Is(err, usecase.ErrVersionNotLatest):
		return ErrVersionNotLatest.WithInternal(err)
	case errors.Is(err, usecase.ErrVersionInUse):
		return ErrVersionInUse.WithInternal(err)
	case errors.Is(err, usecase.ErrSongBatchUnavailable):
		return ErrServiceUnavailable.WithInternal(err)
	case errors.Is(err, usecase.ErrSongBatchAlreadyRunning):
		return ErrSongBatchAlreadyRunning.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidSongBatchJobID):
		return ErrInvalidSongBatchJobID.WithInternal(err)
	case errors.Is(err, repository.ErrSongBatchJobNotFound):
		return ErrSongBatchJobNotFound.WithInternal(err)
	case errors.Is(err, songbatch.ErrInvalidRunMode):
		return ErrInvalidSongBatchMode.WithInternal(err)
	case errors.Is(err, repository.ErrSongBatchDatasourceCorrupted):
		// 保存済みの行を復元できないのはDB側の異常のため、原因の検証エラーより優先して500にします。
		return ErrInternalError.WithInternal(err)
	case errors.Is(err, songbatch.ErrInvalidDataSourceType):
		return ErrSongBatchDatasourceNotFound.WithInternal(err)
	case errors.Is(err, entity.ErrSongBatchDatasourceLocationInvalid):
		return ErrInvalidSongBatchDatasourceLocation.WithInternal(err)
	case errors.Is(err, entity.ErrSongBatchDatasourceCannotBeDisabled):
		return ErrSongBatchDatasourceCannotBeDisabled.WithInternal(err)
	case errors.Is(err, usecase.ErrChartStatsBatchUnavailable):
		return ErrServiceUnavailable.WithInternal(err)
	case errors.Is(err, usecase.ErrChartStatsBatchAlreadyRunning):
		return ErrChartStatsBatchAlreadyRunning.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidChartStatsBatchJobID):
		return ErrInvalidChartStatsBatchJobID.WithInternal(err)
	case errors.Is(err, repository.ErrChartStatsBatchJobNotFound):
		return ErrChartStatsBatchJobNotFound.WithInternal(err)
	case errors.Is(err, usecase.ErrPlayerDataBatchUnavailable):
		return ErrServiceUnavailable.WithInternal(err)
	case errors.Is(err, usecase.ErrPlayerDataBatchAlreadyRunning):
		return ErrPlayerDataBatchAlreadyRunning.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidPlayerDataBatchJobID):
		return ErrInvalidPlayerDataBatchJobID.WithInternal(err)
	case errors.Is(err, repository.ErrPlayerDataBatchJobNotFound):
		return ErrPlayerDataBatchJobNotFound.WithInternal(err)
	case errors.Is(err, repository.ErrScoreHistoryTimestampConflict):
		return ErrConflict.WithInternal(err)
	case errors.Is(err, repository.ErrPlayerMetricHistoryTimestampConflict):
		return ErrConflict.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidSongInput):
		return ErrValidationFailed.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidDifficulty):
		return ErrInvalidDifficulty.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidRatingBand):
		return ErrValidationFailed.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidBestSlotRankingCursor):
		return ErrValidationFailed.WithInternal(err)
	case errors.Is(err, usecase.ErrChartNotFound):
		return ErrChartNotFound.WithInternal(err)
	case errors.Is(err, usecase.ErrScoreHistoryNotFound):
		return ErrScoreHistoryNotFound.WithInternal(err)
	case errors.Is(err, usecase.ErrScoreHistoryUnsupportedDifficulty):
		return ErrScoreHistoryUnsupportedDifficulty.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidWorldsendInput):
		return ErrValidationFailed.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidHonorInput):
		return ErrValidationFailed.WithInternal(err)
	case errors.Is(err, usecase.ErrCommentTooLong):
		return ErrCommentTooLong.WithInternal(err)
	case errors.Is(err, usecase.ErrCommentInvalidChar):
		return ErrCommentInvalidChar.WithInternal(err)
	case errors.Is(err, usecase.ErrCommentInappropriate):
		return ErrCommentInappropriate.WithInternal(err)
	case errors.Is(err, usecase.ErrCommentModerationUnavailable):
		return ErrCommentModerationUnavailable.WithInternal(err)
	case errors.Is(err, usecase.ErrUsernameEmpty):
		return ErrUsernameEmpty.WithInternal(err)
	case errors.Is(err, usecase.ErrUsernameTooShort):
		return ErrUsernameTooShort.WithInternal(err)
	case errors.Is(err, usecase.ErrUsernameTooLong):
		return ErrUsernameTooLong.WithInternal(err)
	case errors.Is(err, usecase.ErrUsernameInvalidChar):
		return ErrUsernameInvalidChar.WithInternal(err)
	case errors.Is(err, usecase.ErrGoalNotFound):
		return ErrGoalNotFound.WithInternal(err)
	case errors.Is(err, usecase.ErrGoalLimitExceeded):
		return ErrGoalLimitExceeded.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidGoalInput):
		return ErrInvalidGoalInput.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidGoalTitle):
		return ErrGoalInvalidTitle.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidAchievementType):
		return ErrGoalInvalidAchievementType.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidAchievementParam):
		return ErrGoalInvalidAchievementParams.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidGoalAttributes):
		return ErrGoalInvalidAttributes.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidGoalGaugeStart):
		return ErrGoalInvalidGaugeStart.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidGoalOrder):
		return ErrGoalInvalidOrder.WithInternal(err)
	case errors.Is(err, usecase.ErrGoalGroupNotFound):
		return ErrGoalGroupNotFound.WithInternal(err)
	case errors.Is(err, usecase.ErrGoalGroupLimitExceeded):
		return ErrGoalGroupLimitExceeded.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidGoalGroupName):
		return ErrGoalGroupInvalidName.WithInternal(err)
	case errors.Is(err, usecase.ErrGoalGroupConflict):
		return ErrGoalGroupConflict.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidGoalGroupOrder):
		return ErrGoalGroupInvalidOrder.WithInternal(err)
	case errors.Is(err, usecase.ErrRecordFilterNotFound):
		return ErrRecordFilterNotFound.WithInternal(err)
	case errors.Is(err, usecase.ErrRecordFilterLimitExceeded):
		return ErrRecordFilterLimitExceeded.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidRecordFilterInput):
		return ErrInvalidRecordFilterInput.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidRecordFilterID):
		return ErrInvalidRecordFilterID.WithInternal(err)
	case errors.Is(err, usecase.ErrPlayerFavoriteSongLimitExceeded):
		return ErrFavoriteSongLimitExceeded.WithInternal(err)
	case errors.Is(err, usecase.ErrFriendshipLimitExceeded):
		return ErrFriendshipLimitExceeded.WithInternal(err)
	case errors.Is(err, usecase.ErrFriendshipAlreadyExists):
		return ErrFriendshipConflict.WithInternal(err)
	case errors.Is(err, usecase.ErrFriendRequestNotFound):
		return ErrFriendRequestNotFound.WithInternal(err)
	case errors.Is(err, usecase.ErrFriendNotFound):
		return ErrFriendNotFound.WithInternal(err)
	case errors.Is(err, usecase.ErrFriendScoreComparisonUnavailable):
		return ErrFriendScoreComparisonUnavailable.WithInternal(err)
	case errors.Is(err, usecase.ErrXAccountNotLinked):
		return ErrXAccountNotLinked.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidXCredentials):
		return ErrInvalidXCredentials.WithInternal(err)
	case errors.Is(err, usecase.ErrXAPIUnavailable):
		return ErrXAPIUnavailable.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidFriendRequest):
		return ErrValidationFailedBadRequest.WithInternal(err)
	case errors.Is(err, usecase.ErrInvalidUserListPage):
		return ErrValidationFailed.WithInternal(err)
	}

	return ErrInternalError.WithInternal(err)
}
