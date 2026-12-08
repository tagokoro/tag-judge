package postgres_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/tagokoro/tag-judge/backend/internal/domain"
	"github.com/tagokoro/tag-judge/backend/internal/infra/postgres"
)

// TestActivityPostgres pins the heatmap counts: code uploads, created
// problems, and problems solved per Tokyo day, private ones only for the
// owner, nothing before `since`, and nothing of other users.
func TestActivityPostgres(t *testing.T) {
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
	// Times are UTC. 2026-12-01T15:30Z is already 12-02 in Tokyo.
	if _, err := db.Exec(ctx, `
INSERT INTO users (id, provider, provider_user_id, name, email)
VALUES ('`+alice+`', 'test', 'alice', 'Alice', 'alice@example.test'),
       ('`+bob+`', 'test', 'bob', 'Bob', 'bob@example.test');
INSERT INTO user_profiles (user_id, handle) VALUES ('`+alice+`', 'alice'), ('`+bob+`', 'bob');
INSERT INTO categories (id, owner_user_id, name)
VALUES ('11111111-1111-4111-8111-111111111111', '`+alice+`', 'Graph');
INSERT INTO libraries (id, category_id, name, visibility)
VALUES ('22222222-2222-4222-8222-222222222222', '11111111-1111-4111-8111-111111111111', 'Public', 'public'),
       ('33333333-3333-4333-8333-333333333333', '11111111-1111-4111-8111-111111111111', 'Secret', 'private');
INSERT INTO library_versions (library_id, version_number, source_code, content_sha256, byte_size, created_by, created_at)
VALUES ('22222222-2222-4222-8222-222222222222', 1, 'a', encode(sha256('a'), 'hex'), 1, '`+alice+`', '2026-12-01T01:00:00Z'),
       ('22222222-2222-4222-8222-222222222222', 2, 'b', encode(sha256('b'), 'hex'), 1, '`+alice+`', '2026-12-01T02:00:00Z'),
       ('33333333-3333-4333-8333-333333333333', 1, 'c', encode(sha256('c'), 'hex'), 1, '`+alice+`', '2026-12-01T03:00:00Z'),
       ('22222222-2222-4222-8222-222222222222', 3, 'd', encode(sha256('d'), 'hex'), 1, '`+alice+`', '2025-01-01T00:00:00Z');
INSERT INTO problems (id, title, statement, time_limit_ms, memory_limit_kb, visibility, created_by, created_at)
VALUES (1, 'Public', 's', 1000, 262144, 'public', '`+alice+`', '2026-12-01T15:30:00Z'),
       (2, 'Draft', 's', 1000, 262144, 'private', '`+alice+`', '2026-12-01T15:30:00Z'),
       (3, 'Bob', 's', 1000, 262144, 'public', '`+bob+`', '2026-12-01T01:00:00Z');
SELECT setval('problems_id_seq', 3);
INSERT INTO submissions (user_id, problem_id, language, source_code_key, test_cases_key, status, score, is_public, created_at)
VALUES ('`+alice+`', 3, 'python', 'k', 't', 'ac', 1, true, '2026-12-03T01:00:00Z'),
       ('`+alice+`', 3, 'python', 'k', 't', 'ac', 1, true, '2026-12-03T02:00:00Z'),
       ('`+alice+`', 1, 'python', 'k', 't', 'ac', 1, true, '2026-12-03T03:00:00Z'),
       ('`+alice+`', 2, 'python', 'k', 't', 'ac', 1, false, '2026-12-03T04:00:00Z'),
       ('`+alice+`', 1, 'python', 'k', 't', 'wa', 0, true, '2026-12-04T01:00:00Z'),
       ('`+bob+`', 3, 'python', 'k', 't', 'ac', 1, true, '2026-12-03T01:00:00Z');
`); err != nil {
		t.Fatalf("seed: %v", err)
	}

	repo := postgres.NewActivityRepository(db)
	since := time.Date(2025, 12, 7, 0, 0, 0, 0, domain.ActivityLocation)
	list := func(includePrivate bool) string {
		t.Helper()
		days, err := repo.ListDays(ctx, alice, since, includePrivate)
		if err != nil {
			t.Fatalf("ListDays: %v", err)
		}
		out := ""
		for _, day := range days {
			if day.Date.Location() != domain.ActivityLocation || day.Date.Hour() != 0 {
				t.Fatalf("day %v is not midnight in Japan", day.Date)
			}
			out += fmt.Sprintf("%s L%d P%d A%d; ", day.Date.Format(time.DateOnly), day.Libraries, day.Problems, day.ACs)
		}
		return out
	}

	// Two public uploads (one before `since` is dropped), a problem made at
	// 00:30 Tokyo time on the 2nd, and two problems solved on the 3rd (the
	// repeat AC on problem 3, the WA, and Bob's AC do not count).
	if got, want := list(false), "2026-12-01 L2 P0 A0; 2026-12-02 L0 P1 A0; 2026-12-03 L0 P0 A2; "; got != want {
		t.Fatalf("public activity = %q, want %q", got, want)
	}
	// The owner also counts the private library, problem, and submission.
	if got, want := list(true), "2026-12-01 L3 P0 A0; 2026-12-02 L0 P2 A0; 2026-12-03 L0 P0 A3; "; got != want {
		t.Fatalf("owner activity = %q, want %q", got, want)
	}
}
