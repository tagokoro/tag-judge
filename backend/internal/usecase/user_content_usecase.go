package usecase

import (
	"context"
	"errors"
	"time"

	"github.com/tagokoro/tag-judge/backend/internal/apperror"
	"github.com/tagokoro/tag-judge/backend/internal/auth"
	"github.com/tagokoro/tag-judge/backend/internal/domain"
	"github.com/tagokoro/tag-judge/backend/internal/repository"
)

// UserContentUsecase serves what a profile page shows of a user: their
// libraries and problems, and how many there are. The owner sees everything;
// everyone else sees public ones only.
type UserContentUsecase struct {
	profiles   repository.UserProfileRepository
	categories repository.CategoryRepository
	libraries  repository.LibraryRepository
	problems   repository.ProblemRepository
	activity   repository.ActivityRepository
	now        func() time.Time
}

func NewUserContentUsecase(
	profiles repository.UserProfileRepository,
	categories repository.CategoryRepository,
	libraries repository.LibraryRepository,
	problems repository.ProblemRepository,
	activity repository.ActivityRepository,
) *UserContentUsecase {
	return &UserContentUsecase{
		profiles:   profiles,
		categories: categories,
		libraries:  libraries,
		problems:   problems,
		activity:   activity,
		now:        time.Now,
	}
}

// Activity is the user's heatmap for the past year, counted as the actor
// sees it: the user themself counts everything, everyone else only public
// libraries, problems, and submissions.
func (u *UserContentUsecase) Activity(ctx context.Context, actor auth.Actor, handle string) (*domain.Activity, error) {
	profile, err := u.profiles.FindByHandle(ctx, handle)
	if err != nil {
		return nil, err
	}
	from, to := domain.ActivityRange(u.now())
	days, err := u.activity.ListDays(ctx, profile.UserID, from, isProfileOwner(actor, *profile))
	if err != nil {
		return nil, err
	}
	return &domain.Activity{From: from, To: to, Days: days}, nil
}

// UserCounts are the tab counts of a profile page, as the viewer sees them.
type UserCounts struct {
	Libraries int
	Problems  int
}

// Counts counts what the actor may see of the user.
func (u *UserContentUsecase) Counts(ctx context.Context, actor auth.Actor, profile domain.UserProfile) (UserCounts, error) {
	owner := isProfileOwner(actor, profile)
	libraries, err := u.libraries.CountByOwner(ctx, profile.UserID, owner)
	if err != nil {
		return UserCounts{}, err
	}
	problems, err := u.problems.CountCreatedBy(ctx, profile.UserID, owner)
	if err != nil {
		return UserCounts{}, err
	}
	return UserCounts{Libraries: libraries, Problems: problems}, nil
}

// ListLibraries lists the user's libraries across their categories, newest
// update first. categoryID narrows to one category; one the actor may not
// see, or another user's, gives an empty list rather than an error, so a
// stale filter link never breaks the page.
func (u *UserContentUsecase) ListLibraries(ctx context.Context, actor auth.Actor, handle, categoryID string, limit int, limitProvided bool, offset int) ([]domain.Library, error) {
	profile, err := u.profiles.FindByHandle(ctx, handle)
	if err != nil {
		return nil, err
	}
	limit, offset, err = validatePaging(limit, limitProvided, offset)
	if err != nil {
		return nil, err
	}

	params := repository.ListOwnerLibrariesParams{
		OwnerUserID:    profile.UserID,
		IncludePrivate: isProfileOwner(actor, *profile),
		Limit:          limit,
		Offset:         offset,
	}
	if categoryID != "" {
		category, err := u.visibleCategory(ctx, actor, profile.UserID, categoryID)
		if err != nil || category == nil {
			return []domain.Library{}, err
		}
		params.CategoryID = &category.ID
	}
	return u.libraries.ListByOwner(ctx, params)
}

// ListProblems lists the problems the user created, newest update first.
func (u *UserContentUsecase) ListProblems(ctx context.Context, actor auth.Actor, handle string, limit int, limitProvided bool, offset int) ([]domain.Problem, error) {
	profile, err := u.profiles.FindByHandle(ctx, handle)
	if err != nil {
		return nil, err
	}
	limit, offset, err = validatePaging(limit, limitProvided, offset)
	if err != nil {
		return nil, err
	}
	return u.problems.ListCreatedBy(ctx, repository.ListProblemsCreatedByParams{
		CreatedBy:     profile.UserID,
		IncludeHidden: isProfileOwner(actor, *profile),
		Limit:         limit,
		Offset:        offset,
	})
}

// visibleCategory returns the owner's category when the actor may see it,
// and nil otherwise.
func (u *UserContentUsecase) visibleCategory(ctx context.Context, actor auth.Actor, ownerUserID, categoryID string) (*domain.Category, error) {
	if !domain.ValidPublicID(categoryID) {
		return nil, nil
	}
	category, err := u.categories.FindByPublicID(ctx, categoryID)
	if errors.Is(err, apperror.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if category.OwnerUserID != ownerUserID || !category.VisibleTo(actor.UserID) {
		return nil, nil
	}
	return category, nil
}

func isProfileOwner(actor auth.Actor, profile domain.UserProfile) bool {
	return actor.UserID != "" && actor.UserID == profile.UserID
}
