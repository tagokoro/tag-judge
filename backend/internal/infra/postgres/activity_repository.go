package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tagokoro/tag-judge/backend/internal/domain"
	"github.com/tagokoro/tag-judge/backend/internal/infra/postgres/sqlc"
)

type ActivityRepository struct {
	queries *sqlc.Queries
}

func NewActivityRepository(db *pgxpool.Pool) *ActivityRepository {
	return &ActivityRepository{queries: sqlc.New(db)}
}

func (r *ActivityRepository) ListDays(ctx context.Context, userID string, since time.Time, includePrivate bool) ([]domain.ActivityDay, error) {
	rows, err := r.queries.ListUserActivityDays(ctx, sqlc.ListUserActivityDaysParams{
		UserID:         userID,
		Since:          pgtype.Timestamptz{Time: since, Valid: true},
		IncludePrivate: includePrivate,
	})
	if err != nil {
		return nil, err
	}
	days := make([]domain.ActivityDay, 0, len(rows))
	for _, row := range rows {
		// The query returns the Tokyo calendar date; pin it to that zone.
		date := row.Day.Time
		days = append(days, domain.ActivityDay{
			Date:      time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, domain.ActivityLocation),
			Libraries: int(row.Libraries),
			Problems:  int(row.Problems),
			ACs:       int(row.Acs),
		})
	}
	return days, nil
}
