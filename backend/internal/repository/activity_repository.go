package repository

import (
	"context"
	"time"

	"github.com/tagokoro/tag-judge/backend/internal/domain"
)

// ActivityRepository counts a user's activity per calendar day for their
// profile heatmap.
type ActivityRepository interface {
	// ListDays returns the days since `since` with any activity, in date
	// order. includePrivate counts private libraries, problems, and
	// submissions too, for the user themself.
	ListDays(ctx context.Context, userID string, since time.Time, includePrivate bool) ([]domain.ActivityDay, error)
}
