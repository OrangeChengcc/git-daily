package statistics

// recordVisitRequest is decoded only at the HTTP boundary.
type recordVisitRequest struct {
	VisitID string `json:"visitId"`
}
