package projects

import db "gitdaily/api/internal/platform/postgres/sqlc"

// FromCatalog returns the shared API representation of a project read model.
func FromCatalog(row db.ProjectCatalog) Project { return projectFromRow(row) }
