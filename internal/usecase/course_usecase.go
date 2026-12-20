package usecase

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/displayid"
)

var (
	ErrCourseNotFound     = errors.New("course not found")
	ErrInvalidCourseInput = errors.New("invalid course input")
)

type CreateCourseInput struct{ Idx, Name, Class string }
type UpdateCourseInput struct{ Name, Class string }
type CourseOutput struct {
	DisplayID        string
	Idx, Name, Class string
	IsDeleted        bool
	UpdatedAt        *time.Time
	Tracks           []CourseTrackOutput
}

type CourseTrackOutput struct {
	entity.CourseTrack
	Candidates []entity.CourseChartCandidate
}

type CourseRecordOutput struct {
	DisplayID        string
	Idx, Name, Class string
	IsPlayed         bool
	Score            uint32
	IsClear          bool
	ComboLamp        *string
	UpdatedAt        *time.Time
	TopPercent       *float64
}
type CourseRecordResult struct {
	Records   []*CourseRecordOutput
	UpdatedAt *time.Time
}

type CourseUsecase interface {
	List(ctx context.Context, includeDeleted bool) ([]*CourseOutput, error)
	Get(ctx context.Context, displayID string, includeDeleted bool) (*CourseOutput, error)
	// GetCoursesUpdatedAt はコースマスタの updated_at の最大値を取得します。
	GetCoursesUpdatedAt(ctx context.Context) (*time.Time, error)
	Create(ctx context.Context, input CreateCourseInput) (*CourseOutput, error)
	Update(ctx context.Context, displayID string, input UpdateCourseInput) (*CourseOutput, error)
	ReplaceTracks(ctx context.Context, displayID string, tracks []entity.CourseTrack) error
	Delete(ctx context.Context, displayID string) error
	Restore(ctx context.Context, displayID string) error
	GetUserRecords(ctx context.Context, username string, requester *entity.User) (*CourseRecordResult, error)
	GetUserRecord(ctx context.Context, username string, requester *entity.User, displayID string) (*CourseRecordOutput, error)
}

type courseTransactionManager interface {
	TransactionManager
	ReadOnly(ctx context.Context, f func(tx repository.Executor) error) error
}

type courseUsecase struct {
	db               repository.Executor
	tm               courseTransactionManager
	repo             repository.CourseRepository
	userRepo         repository.UserRepository
	friendshipRepo   repository.FriendshipRepository
	scorePercentiles repository.ScorePercentileProvider
}

// NewCourseUsecase は CourseUsecase を生成します。scorePercentiles が nil のときはコース記録に上位%を付けません。
func NewCourseUsecase(db repository.Executor, tm courseTransactionManager, repo repository.CourseRepository, userRepo repository.UserRepository, friendshipRepo repository.FriendshipRepository, scorePercentiles repository.ScorePercentileProvider) CourseUsecase {
	return &courseUsecase{db: db, tm: tm, repo: repo, userRepo: userRepo, friendshipRepo: friendshipRepo, scorePercentiles: scorePercentiles}
}

func (u *courseUsecase) List(ctx context.Context, includeDeleted bool) ([]*CourseOutput, error) {
	var result []*CourseOutput
	err := u.tm.ReadOnly(ctx, func(tx repository.Executor) error {
		courses, err := u.repo.FindAll(ctx, tx, includeDeleted)
		if err != nil {
			return err
		}
		ids := make([]int, 0, len(courses))
		for _, course := range courses {
			ids = append(ids, course.ID)
		}
		tracks, err := u.repo.FindTracks(ctx, tx, ids, includeDeleted)
		if err != nil {
			return err
		}
		result = make([]*CourseOutput, 0, len(courses))
		for _, course := range courses {
			output := toCourseOutput(course, includeDeleted)
			output.Tracks = toCourseTrackOutputs(tracks[course.ID], nil, false)
			result = append(result, output)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// GetCoursesUpdatedAt はコースマスタの updated_at の最大値を取得します。
func (u *courseUsecase) GetCoursesUpdatedAt(ctx context.Context) (*time.Time, error) {
	return u.repo.FindLatestUpdatedAt(ctx, u.db)
}

func (u *courseUsecase) Get(ctx context.Context, displayID string, includeDeleted bool) (*CourseOutput, error) {
	var output *CourseOutput
	err := u.tm.ReadOnly(ctx, func(tx repository.Executor) error {
		course, err := u.repo.FindByDisplayID(ctx, tx, displayID, includeDeleted)
		if errors.Is(err, repository.ErrCourseNotFound) {
			return ErrCourseNotFound
		}
		if err != nil {
			return err
		}
		tracks, err := u.repo.FindTracks(ctx, tx, []int{course.ID}, includeDeleted)
		if err != nil {
			return err
		}
		// 公開用に削除曲を除外すると空の固定トラックが残り得るため、保存用の検証を通さず表示します。
		courseTracks := tracks[course.ID]
		var candidates map[int][]entity.CourseChartCandidate
		if len(courseTracks) > 0 {
			candidates, err = u.repo.FindTrackCandidates(ctx, tx, course.ID, courseTracks)
			if err != nil {
				return err
			}
		}
		output = toCourseOutput(course, includeDeleted)
		output.Tracks = toCourseTrackOutputs(courseTracks, candidates, true)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return output, nil
}
func (u *courseUsecase) Create(ctx context.Context, input CreateCourseInput) (*CourseOutput, error) {
	idx := strings.TrimSpace(input.Idx)
	name := strings.TrimSpace(input.Name)
	if idx == "" || name == "" {
		return nil, ErrInvalidCourseInput
	}
	// 重複が分かっているコースでは AUTO_INCREMENT を消費しないよう先に確認します。
	if _, err := u.repo.FindByOfficialIdx(ctx, u.db, idx, true); err == nil {
		return nil, repository.ErrDuplicateOfficialIdx
	} else if !errors.Is(err, repository.ErrCourseNotFound) {
		return nil, err
	}
	class, err := u.repo.FindClassByName(ctx, u.db, normalizeCourseClass(input.Class))
	if err != nil {
		return nil, err
	}
	displayIDValue, err := generateDisplayID()
	if err != nil {
		return nil, err
	}
	displayID, err := displayid.NewDisplayID(displayIDValue)
	if err != nil {
		return nil, errors.Join(ErrInvalidCourseInput, err)
	}
	course := &entity.Course{DisplayID: displayID, OfficialIdx: idx, Name: name, CourseClassID: class.ID, CourseClass: class}
	if err := course.Validate(); err != nil {
		return nil, errors.Join(ErrInvalidCourseInput, err)
	}
	if err := u.repo.Create(ctx, u.db, course); err != nil {
		return nil, err
	}
	created, err := u.repo.FindByOfficialIdx(ctx, u.db, idx, true)
	if err != nil {
		return nil, err
	}
	return toCourseOutput(created, true), nil
}
func (u *courseUsecase) Update(ctx context.Context, displayID string, input UpdateCourseInput) (*CourseOutput, error) {
	if strings.TrimSpace(input.Name) == "" {
		return nil, ErrInvalidCourseInput
	}
	var output *CourseOutput
	err := u.tm.Transactional(ctx, func(tx repository.Executor) error {
		course, err := u.repo.FindByDisplayIDForUpdate(ctx, tx, displayID)
		if errors.Is(err, repository.ErrCourseNotFound) {
			return ErrCourseNotFound
		}
		if err != nil {
			return err
		}
		class, err := u.repo.FindClassByName(ctx, tx, normalizeCourseClass(input.Class))
		if err != nil {
			return err
		}
		course.Name = strings.TrimSpace(input.Name)
		course.CourseClassID = class.ID
		course.CourseClass = class
		if err := course.Validate(); err != nil {
			return errors.Join(ErrInvalidCourseInput, err)
		}
		if err := u.repo.Save(ctx, tx, course); err != nil {
			return err
		}
		updated, err := u.repo.FindByOfficialIdx(ctx, tx, course.OfficialIdx, true)
		if err != nil {
			return err
		}
		output = toCourseOutput(updated, true)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return output, nil
}

func (u *courseUsecase) Delete(ctx context.Context, displayID string) error {
	return u.setDeleted(ctx, displayID, true)
}
func (u *courseUsecase) Restore(ctx context.Context, displayID string) error {
	return u.setDeleted(ctx, displayID, false)
}
func (u *courseUsecase) setDeleted(ctx context.Context, displayID string, deleted bool) error {
	return u.tm.Transactional(ctx, func(tx repository.Executor) error {
		course, err := u.repo.FindByDisplayIDForUpdate(ctx, tx, displayID)
		if errors.Is(err, repository.ErrCourseNotFound) {
			return ErrCourseNotFound
		}
		if err != nil {
			return err
		}
		if deleted {
			course.Delete()
		} else {
			course.Restore()
		}
		return u.repo.Save(ctx, tx, course)
	})
}

// GetUserRecords はユーザーのコースレコード一覧を返す。
// meta.updated_at 相当の UpdatedAt は、コースマスタの最大更新日時と
// 対象プレイヤーのコースレコード最大更新日時のうち新しい方とする。
// 一覧レスポンスが名称・クラス・未プレイ補完などマスタ情報にも依存するため。
func (u *courseUsecase) GetUserRecords(ctx context.Context, username string, requester *entity.User) (*CourseRecordResult, error) {
	user, err := getAccessibleUser(ctx, u.db, u.userRepo, u.friendshipRepo, username, requester)
	if err != nil {
		return nil, err
	}

	// マスタ最大更新はプレイヤー連携有無に依存しない。
	masterUpdatedAt, err := u.repo.FindLatestUpdatedAt(ctx, u.db)
	if err != nil {
		return nil, err
	}

	if user.PlayerID == nil {
		return &CourseRecordResult{Records: []*CourseRecordOutput{}, UpdatedAt: masterUpdatedAt}, nil
	}

	records, err := u.repo.FindRecordsByPlayerID(ctx, u.db, *user.PlayerID, false)
	if err != nil {
		return nil, err
	}
	percentiles := loadScorePercentiles(ctx, u.scorePercentiles)
	result := &CourseRecordResult{Records: make([]*CourseRecordOutput, 0, len(records))}
	var recordUpdatedAt *time.Time
	for _, record := range records {
		item := toCourseRecordOutputWithTopPercent(record, percentiles)
		result.Records = append(result.Records, item)
		if item.UpdatedAt != nil && (recordUpdatedAt == nil || item.UpdatedAt.After(*recordUpdatedAt)) {
			recordUpdatedAt = item.UpdatedAt
		}
	}
	result.UpdatedAt = newerTimePtr(masterUpdatedAt, recordUpdatedAt)
	return result, nil
}

// newerTimePtr は2つの時刻ポインタのうち新しい方を返す。
// 片方のみ存在する場合はその値、どちらも無い場合は nil。
func newerTimePtr(a, b *time.Time) *time.Time {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	if b.After(*a) {
		return b
	}
	return a
}

func (u *courseUsecase) GetUserRecord(ctx context.Context, username string, requester *entity.User, displayID string) (*CourseRecordOutput, error) {
	user, err := getAccessibleUser(ctx, u.db, u.userRepo, u.friendshipRepo, username, requester)
	if err != nil {
		return nil, err
	}
	id, err := displayid.NewDisplayID(displayID)
	if err != nil {
		return nil, ErrCourseNotFound
	}
	// 未連携でも有効なコースを未プレイとして返すため、どの players.id とも一致しない0でLEFT JOINさせる。
	playerID := 0
	if user.PlayerID != nil {
		playerID = *user.PlayerID
	}
	record, err := u.repo.FindRecordByPlayerIDAndDisplayID(ctx, u.db, playerID, id.String())
	if errors.Is(err, repository.ErrCourseNotFound) {
		return nil, ErrCourseNotFound
	}
	if err != nil {
		return nil, err
	}
	return toCourseRecordOutputWithTopPercent(record, loadScorePercentiles(ctx, u.scorePercentiles)), nil
}

func toCourseOutput(course *entity.Course, editor bool) *CourseOutput {
	if course == nil {
		return nil
	}
	class := ""
	if course.CourseClass != nil {
		class = course.CourseClass.Name
	}
	result := &CourseOutput{DisplayID: course.DisplayID.String(), Idx: course.OfficialIdx, Name: course.Name, Class: class}
	if editor {
		result.IsDeleted = course.IsDeleted
		result.UpdatedAt = &course.UpdatedAt
	}
	return result
}

func toCourseRecordOutput(record *entity.PlayerCourseRecord) *CourseRecordOutput {
	if record == nil || record.Course == nil {
		return nil
	}
	class := ""
	if record.Course.CourseClass != nil {
		class = record.Course.CourseClass.Name
	}
	played := !record.UpdatedAt.IsZero()
	var updated *time.Time
	if played {
		value := record.UpdatedAt
		updated = &value
	}
	var lamp *string
	if record.ComboLamp != nil && !strings.EqualFold(record.ComboLamp.Name, "none") {
		value := record.ComboLamp.Name
		lamp = &value
	}
	return &CourseRecordOutput{DisplayID: record.Course.DisplayID.String(), Idx: record.Course.OfficialIdx, Name: record.Course.Name, Class: class, IsPlayed: played, Score: record.Score.Uint32(), IsClear: record.IsClear, ComboLamp: lamp, UpdatedAt: updated}
}
func normalizeCourseClass(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "6" {
		return "inf"
	}
	return value
}
