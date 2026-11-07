package projects

// DailyResult preserves published membership and order while hydrating current metadata.
type DailyResult struct {
	Date        string
	Today       string
	StartDate   string
	Projects    []Project
	Unavailable bool
}

type DailyCandidate struct {
	ProjectID string
	Stars     int64
}

type DailyGenerationResult struct {
	Date    string
	Count   int
	Created bool
}
