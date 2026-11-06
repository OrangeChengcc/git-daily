package favorites

// mutateRequest is decoded only at the HTTP boundary.
type mutateRequest struct {
	ProjectID string `json:"projectId"`
}
