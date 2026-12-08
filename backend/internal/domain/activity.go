package domain

import "time"

// ActivityLocation is where an activity's calendar day is counted. The
// zone is fixed so the API needs no time zone database: Japan has no DST.
var ActivityLocation = time.FixedZone("JST", 9*60*60)

// ActivityDay is one calendar day of a user's activity, as their profile's
// heatmap shows it.
type ActivityDay struct {
	// Date is midnight of the day in ActivityLocation.
	Date time.Time
	// Libraries counts the code uploaded to the user's libraries.
	Libraries int
	// Problems counts the problems the user created.
	Problems int
	// ACs counts the problems the user got accepted, each at most once a day.
	ACs int
}

// Activity is a user's heatmap: the days From through To (inclusive) and
// the days among them with any activity, in date order.
type Activity struct {
	From time.Time
	To   time.Time
	Days []ActivityDay
}

// ActivityRange is the span a heatmap covers at now, like GitHub's: a year
// of whole weeks, from the Sunday 52 weeks before this week's Sunday through
// today, so the grid has 53 columns and today in the last one.
func ActivityRange(now time.Time) (from, to time.Time) {
	local := now.In(ActivityLocation)
	to = time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, ActivityLocation)
	thisSunday := to.AddDate(0, 0, -int(to.Weekday()))
	return thisSunday.AddDate(0, 0, -52*7), to
}
