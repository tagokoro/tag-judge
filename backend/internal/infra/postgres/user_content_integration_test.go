package postgres_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/tagokoro/tag-judge/backend/internal/infra/postgres"
	"github.com/tagokoro/tag-judge/backend/internal/repository"
)

// TestUserContentPostgres pins the profile page queries: one owner's
// libraries across categories and their problems, private ones only when
// asked, newest update first, with matching counts.
func TestUserContentPostgres(t *testing.T) {
	databaseURL := os.Getenv("SUBMISSION_DETAILS_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set SUBMISSION_DETAILS_TEST_DATABASE_URL to run the PostgreSQL integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db := submissionDetailsTestDatabase(t, ctx, databaseURL)

	const (
		alice = "00000000-0000-4000-8000-0000000000a1"
		bob   = "00000000-0000-4000-8000-0000000000b2"
	)
	if _, err := db.Exec(ctx, `
INSERT INTO users (id, provider, provider_user_id, name, email)
VALUES ('`+alice+`', 'test', 'alice', 'Alice', 'alice@example.test'),
       ('`+bob+`', 'test', 'bob', 'Bob', 'bob@example.test');
INSERT INTO user_profiles (user_id, handle) VALUES ('`+alice+`', 'alice'), ('`+bob+`', 'bob');
INSERT INTO categories (id, owner_user_id, name)
VALUES ('11111111-1111-4111-8111-111111111111', '`+alice+`', 'Graph'),
       ('22222222-2222-4222-8222-222222222222', '`+alice+`', 'Math'),
       ('33333333-3333-4333-8333-333333333333', '`+bob+`', 'Bob');
INSERT INTO libraries (category_id, name, visibility, updated_at)
VALUES ('11111111-1111-4111-8111-111111111111', 'Old graph', 'public', now() - interval '3 days'),
       ('22222222-2222-4222-8222-222222222222', 'New math', 'public', now() - interval '1 day'),
       ('22222222-2222-4222-8222-222222222222', 'Secret', 'private', now()),
       ('33333333-3333-4333-8333-333333333333', 'Bob lib', 'public', now());
INSERT INTO problems (id, title, statement, time_limit_ms, memory_limit_kb, visibility, created_by, updated_at)
VALUES (1, 'Recently edited', 's', 1000, 262144, 'public', '`+alice+`', now()),
       (2, 'Untouched', 's', 1000, 262144, 'public', '`+alice+`', now() - interval '2 days'),
       (3, 'Draft', 's', 1000, 262144, 'private', '`+alice+`', now() - interval '1 day'),
       (4, 'For a group', 's', 1000, 262144, 'group', '`+alice+`', now() - interval '1 day'),
       (5, 'Bob problem', 's', 1000, 262144, 'public', '`+bob+`', now());
SELECT setval('problems_id_seq', 5);
`); err != nil {
		t.Fatalf("seed: %v", err)
	}

	libraries := postgres.NewLibraryRepository(db)
	listLibraries := func(includePrivate bool, categoryID *string) []string {
		t.Helper()
		rows, err := libraries.ListByOwner(ctx, repository.ListOwnerLibrariesParams{
			OwnerUserID: alice, CategoryID: categoryID, IncludePrivate: includePrivate, Limit: 20,
		})
		if err != nil {
			t.Fatalf("ListByOwner: %v", err)
		}
		names := make([]string, 0, len(rows))
		for _, row := range rows {
			if row.OwnerHandle != "alice" {
				t.Fatalf("library %q has owner %q", row.Name, row.OwnerHandle)
			}
			names = append(names, row.Name)
		}
		return names
	}
	assertNames(t, "owner libraries", listLibraries(true, nil), "Secret", "New math", "Old graph")
	assertNames(t, "public libraries", listLibraries(false, nil), "New math", "Old graph")
	math := "22222222-2222-4222-8222-222222222222"
	assertNames(t, "public libraries in Math", listLibraries(false, &math), "New math")

	problems := postgres.NewProblemRepository(db)
	listProblems := func(includeHidden bool) []string {
		t.Helper()
		rows, err := problems.ListCreatedBy(ctx, repository.ListProblemsCreatedByParams{CreatedBy: alice, IncludeHidden: includeHidden, Limit: 20})
		if err != nil {
			t.Fatalf("ListCreatedBy: %v", err)
		}
		titles := make([]string, 0, len(rows))
		for _, row := range rows {
			titles = append(titles, row.Title)
		}
		return titles
	}
	// Ties on updated_at fall back to the newer id.
	assertNames(t, "owner problems", listProblems(true), "Recently edited", "For a group", "Draft", "Untouched")
	assertNames(t, "public problems", listProblems(false), "Recently edited", "Untouched")

	for _, test := range []struct {
		includeHidden          bool
		libraries, wantProblem int
	}{{true, 3, 4}, {false, 2, 2}} {
		gotLibraries, err := libraries.CountByOwner(ctx, alice, test.includeHidden)
		if err != nil || gotLibraries != test.libraries {
			t.Fatalf("CountByOwner(%v) = %d, %v; want %d", test.includeHidden, gotLibraries, err, test.libraries)
		}
		gotProblems, err := problems.CountCreatedBy(ctx, alice, test.includeHidden)
		if err != nil || gotProblems != test.wantProblem {
			t.Fatalf("CountCreatedBy(%v) = %d, %v; want %d", test.includeHidden, gotProblems, err, test.wantProblem)
		}
	}
}

func assertNames(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s = %v, want %v", what, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%s = %v, want %v", what, got, want)
		}
	}
}
