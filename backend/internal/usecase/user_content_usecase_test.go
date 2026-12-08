package usecase_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/tagokoro/tag-judge/backend/internal/apperror"
	"github.com/tagokoro/tag-judge/backend/internal/auth"
	"github.com/tagokoro/tag-judge/backend/internal/domain"
	"github.com/tagokoro/tag-judge/backend/internal/repository"
	"github.com/tagokoro/tag-judge/backend/internal/usecase"
)

// contentProblemRepository records the profile page's problem calls; every
// other ProblemRepository method is left to the nil embedded interface.
type contentProblemRepository struct {
	repository.ProblemRepository
	listParams    *repository.ListProblemsCreatedByParams
	countedHidden *bool
}

func (r *contentProblemRepository) ListCreatedBy(_ context.Context, params repository.ListProblemsCreatedByParams) ([]domain.Problem, error) {
	r.listParams = &params
	return []domain.Problem{}, nil
}

func (r *contentProblemRepository) CountCreatedBy(_ context.Context, _ string, includeHidden bool) (int, error) {
	r.countedHidden = &includeHidden
	if includeHidden {
		return 3, nil
	}
	return 1, nil
}

type contentActivityRepository struct {
	userID         string
	since          time.Time
	includePrivate bool
}

func (r *contentActivityRepository) ListDays(_ context.Context, userID string, since time.Time, includePrivate bool) ([]domain.ActivityDay, error) {
	r.userID, r.since, r.includePrivate = userID, since, includePrivate
	return []domain.ActivityDay{}, nil
}

func TestUserContentActivity(t *testing.T) {
	activity := &contentActivityRepository{}
	use := usecase.NewUserContentUsecase(authorProfiles(), &fakeCategoryRepository{}, &fakeLibraryRepository{}, &contentProblemRepository{}, activity)

	got, err := use.Activity(context.Background(), authorActor(), "seed-author")
	if err != nil {
		t.Fatal(err)
	}
	from, to := domain.ActivityRange(time.Now())
	if !got.From.Equal(from) || !got.To.Equal(to) || !activity.since.Equal(from) || activity.userID != authorUserID || !activity.includePrivate {
		t.Fatalf("owner activity = %+v, repository saw %+v", got, activity)
	}
	if _, err := use.Activity(context.Background(), adminActor(), "seed-author"); err != nil || activity.includePrivate {
		t.Fatalf("visitor err = %v, includePrivate = %v", err, activity.includePrivate)
	}
	if _, err := use.Activity(context.Background(), auth.Actor{}, "nobody"); !errors.Is(err, apperror.ErrNotFound) {
		t.Fatalf("unknown handle err = %v", err)
	}
}

func newContentUsecase() (*usecase.UserContentUsecase, *fakeLibraryRepository, *contentProblemRepository) {
	libraries := &fakeLibraryRepository{ownerLibraries: []domain.Library{{PublicID: libID}}}
	problems := &contentProblemRepository{}
	return usecase.NewUserContentUsecase(authorProfiles(), &fakeCategoryRepository{}, libraries, problems, &contentActivityRepository{}), libraries, problems
}

func TestUserContentCountsWhatTheViewerMaySee(t *testing.T) {
	use, _, _ := newContentUsecase()
	profile := domain.UserProfile{UserID: authorUserID, Handle: "seed-author"}

	owner, err := use.Counts(context.Background(), authorActor(), profile)
	if err != nil || owner != (usecase.UserCounts{Libraries: 2, Problems: 3}) {
		t.Fatalf("owner counts = %+v, %v", owner, err)
	}
	for _, actor := range []auth.Actor{{}, adminActor()} {
		visitor, err := use.Counts(context.Background(), actor, profile)
		if err != nil || visitor != (usecase.UserCounts{Libraries: 1, Problems: 1}) {
			t.Fatalf("counts for %q = %+v, %v", actor.UserID, visitor, err)
		}
	}
}

func TestUserContentListsPrivateOnlyForTheOwner(t *testing.T) {
	use, libraries, problems := newContentUsecase()
	ctx := context.Background()

	if _, err := use.ListLibraries(ctx, authorActor(), "seed-author", "", 0, false, 0); err != nil {
		t.Fatal(err)
	}
	if !libraries.listByOwnerParams.IncludePrivate || libraries.listByOwnerParams.OwnerUserID != authorUserID || libraries.listByOwnerParams.Limit != 20 {
		t.Fatalf("owner library params = %+v", libraries.listByOwnerParams)
	}
	if _, err := use.ListLibraries(ctx, adminActor(), "seed-author", "", 0, false, 0); err != nil {
		t.Fatal(err)
	}
	if libraries.listByOwnerParams.IncludePrivate {
		t.Fatal("a visitor listed private libraries")
	}

	if _, err := use.ListProblems(ctx, authorActor(), "seed-author", 21, true, 20); err != nil {
		t.Fatal(err)
	}
	if !problems.listParams.IncludeHidden || problems.listParams.Limit != 21 || problems.listParams.Offset != 20 {
		t.Fatalf("owner problem params = %+v", problems.listParams)
	}
	if _, err := use.ListProblems(ctx, auth.Actor{}, "seed-author", 0, false, 0); err != nil {
		t.Fatal(err)
	}
	if problems.listParams.IncludeHidden {
		t.Fatal("an anonymous visitor listed hidden problems")
	}
}

func TestUserContentLibrariesInACategory(t *testing.T) {
	tests := []struct {
		name     string
		actor    auth.Actor
		category string
		// wantCategory is the internal id passed on, or "" for an empty list
		// without asking the repository.
		wantCategory string
	}{
		{name: "visible category", actor: auth.Actor{}, category: nsID, wantCategory: nsInternal},
		{name: "owner sees their hidden category", actor: authorActor(), category: otherNsID, wantCategory: otherNsInt},
		{name: "visitor cannot see a hidden category", actor: auth.Actor{}, category: otherNsID},
		{name: "another user's category", actor: authorActor(), category: adminNsID},
		{name: "unknown category", actor: authorActor(), category: "eeeeeeeeeeeeeeeeeeee"},
		{name: "malformed category", actor: authorActor(), category: "../x"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			use, libraries, _ := newContentUsecase()
			got, err := use.ListLibraries(context.Background(), test.actor, "seed-author", test.category, 0, false, 0)
			if err != nil {
				t.Fatalf("ListLibraries returned error: %v", err)
			}
			if test.wantCategory == "" {
				if len(got) != 0 || libraries.listByOwnerParams != nil {
					t.Fatalf("got %d libraries, params = %+v", len(got), libraries.listByOwnerParams)
				}
				return
			}
			if params := libraries.listByOwnerParams; params == nil || params.CategoryID == nil || *params.CategoryID != test.wantCategory {
				t.Fatalf("params = %+v", params)
			}
		})
	}
}

func TestUserContentUnknownHandleAndBadPaging(t *testing.T) {
	use, _, _ := newContentUsecase()
	ctx := context.Background()
	if _, err := use.ListLibraries(ctx, auth.Actor{}, "nobody", "", 0, false, 0); !errors.Is(err, apperror.ErrNotFound) {
		t.Fatalf("libraries err = %v, want not found", err)
	}
	if _, err := use.ListProblems(ctx, auth.Actor{}, "nobody", 0, false, 0); !errors.Is(err, apperror.ErrNotFound) {
		t.Fatalf("problems err = %v, want not found", err)
	}
	_, err := use.ListProblems(ctx, auth.Actor{}, "seed-author", 101, true, 0)
	assertAppError(t, err, apperror.ErrInvalidInput, "INVALID_LIMIT", "limit must be between 1 and 100")
}
