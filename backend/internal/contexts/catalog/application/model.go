package application

import (
	catalogapi "gitdaily/api/internal/contexts/catalog/contracts"
)

type Owner = catalogapi.Owner
type Project = catalogapi.Project
type ProjectRecord = catalogapi.ProjectRecord

var ErrNotFound = catalogapi.ErrNotFound
