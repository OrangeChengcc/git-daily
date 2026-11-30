package application

import (
	"errors"

	catalogapi "gitdaily/api/internal/contexts/catalog/contracts"
)

type Owner = catalogapi.Owner

// Result is the published daily recommendation hydrated with current Catalog data.
type DailyResult struct {
	Date        string
	Today       string
	StartDate   string
	Projects    []catalogapi.Project
	Unavailable bool
}

type DailyGenerationResult struct {
	Date    string
	Count   int
	Created bool
}
type Project = catalogapi.Project

var ErrInvalidDailyDate = errors.New("invalid daily recommendation date")
