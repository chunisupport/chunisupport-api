package repository

import (
	"errors"
	"fmt"
	"strings"

	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/go-sql-driver/mysql"
)

const mysqlDuplicateEntryErrorNumber uint16 = 1062
const mysqlCannotDeleteOrUpdateParentRowErrorNumber uint16 = 1451

func wrapFirebaseUIDDuplicateError(err error) error {
	if !isMySQLDuplicateEntryForKey(err, "uk_users_firebase_uid") && !isMySQLDuplicateEntryForKey(err, "firebase_uid") {
		return err
	}

	return fmt.Errorf("%w: %w", domainrepo.ErrFirebaseUIDAlreadyLinked, err)
}

func wrapUsernameDuplicateError(err error) error {
	if !isMySQLDuplicateEntryForKey(err, "username") {
		return err
	}

	return fmt.Errorf("%w: %w", domainrepo.ErrDuplicateUsername, err)
}

func wrapOfficialIdxDuplicateError(err error) error {
	if !isMySQLDuplicateEntryForKey(err, "official_idx") && !isMySQLDuplicateEntryForKey(err, "uq_courses_official_idx") {
		return err
	}

	return fmt.Errorf("%w: %w", domainrepo.ErrDuplicateOfficialIdx, err)
}

func wrapHonorDuplicateError(err error) error {
	if !isMySQLDuplicateEntryForKey(err, "unique_honor_name_type") &&
		!isMySQLDuplicateEntryForKey(err, "unique_honor_image_url") {
		return err
	}

	return fmt.Errorf("%w: %w", domainrepo.ErrHonorConflict, err)
}

func wrapHonorReferencedError(err error) error {
	mysqlErr, ok := errors.AsType[*mysql.MySQLError](err)
	if !ok || mysqlErr.Number != mysqlCannotDeleteOrUpdateParentRowErrorNumber {
		return err
	}

	return fmt.Errorf("%w: %w", domainrepo.ErrHonorConflict, err)
}

func wrapGoalGroupDuplicateError(err error) error {
	if !isMySQLDuplicateEntryForKey(err, "uq_goal_groups_user_name") {
		return err
	}
	return fmt.Errorf("%w: %w", domainrepo.ErrGoalGroupConflict, err)
}

func wrapAPITokenDuplicateError(err error) error {
	if !isMySQLDuplicateEntryForKey(err, "uq_api_tokens_user_name") {
		return err
	}
	return fmt.Errorf("%w: %w", domainrepo.ErrAPITokenConflict, err)
}

func isMySQLDuplicateEntryForKey(err error, key string) bool {
	mysqlErr, ok := errors.AsType[*mysql.MySQLError](err)
	if !ok || mysqlErr.Number != mysqlDuplicateEntryErrorNumber {
		return false
	}

	const keyMarker = " for key '"
	start := strings.LastIndex(mysqlErr.Message, keyMarker)
	if start == -1 {
		return false
	}
	indexName, ok := strings.CutSuffix(mysqlErr.Message[start+len(keyMarker):], "'")
	if !ok {
		return false
	}
	return indexName[strings.LastIndexByte(indexName, '.')+1:] == key
}
