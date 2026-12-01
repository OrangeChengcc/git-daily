package domain

type DailyCandidate struct {
	ProjectID string
	Stars     int64
}

// MinDailyStars is the lowest Star count eligible for daily recommendations;
// candidates below it are rejected even if a data source returns them.
const MinDailyStars = 1000

func (c DailyCandidate) Eligible() bool { return c.Stars >= MinDailyStars }
