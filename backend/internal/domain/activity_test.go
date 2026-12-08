package domain

import (
	"testing"
	"time"
)

func TestActivityRange(t *testing.T) {
	tests := []struct {
		name     string
		now      time.Time
		from, to string
	}{
		// 2026-12-08 is a Tuesday in Japan.
		{"tuesday", time.Date(2026, 12, 8, 3, 0, 0, 0, time.UTC), "2025-12-07", "2026-12-08"},
		// 23:30 UTC on the 7th is already the 8th in Japan.
		{"after midnight in Japan", time.Date(2026, 12, 7, 23, 30, 0, 0, time.UTC), "2025-12-07", "2026-12-08"},
		// On a Sunday the last column holds only today.
		{"sunday", time.Date(2026, 12, 6, 12, 0, 0, 0, ActivityLocation), "2025-12-07", "2026-12-06"},
		// On a Saturday the last column is full.
		{"saturday", time.Date(2026, 12, 12, 12, 0, 0, 0, ActivityLocation), "2025-12-07", "2026-12-12"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			from, to := ActivityRange(test.now)
			if got := from.Format("2006-01-02"); got != test.from {
				t.Fatalf("from = %s, want %s", got, test.from)
			}
			if got := to.Format("2006-01-02"); got != test.to {
				t.Fatalf("to = %s, want %s", got, test.to)
			}
			if from.Weekday() != time.Sunday {
				t.Fatalf("from is a %s, want Sunday", from.Weekday())
			}
			if weeks := int(to.Sub(from).Hours()/24)/7 + 1; weeks != 53 {
				t.Fatalf("range spans %d weeks, want 53", weeks)
			}
		})
	}
}
