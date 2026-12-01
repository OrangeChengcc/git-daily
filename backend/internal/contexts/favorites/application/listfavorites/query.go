package listfavorites

import (
	"context"

	catalogapi "gitdaily/api/internal/contexts/catalog/contracts"
)

type Store interface {
	List(context.Context, string) ([]string, error)
}

type ProjectReader interface {
	ProjectsByIDs(context.Context, []string) ([]catalogapi.Project, error)
}

type Query struct {
	store    Store
	projects ProjectReader
}

func New(store Store, projects ProjectReader) *Query {
	return &Query{store: store, projects: projects}
}

type ListResult struct {
	ProjectIDs []string
}

type ProjectListResult struct {
	Projects []catalogapi.Project
}

func (q *Query) List(ctx context.Context, userID string) (ListResult, error) {
	ids, err := q.store.List(ctx, userID)
	return ListResult{ProjectIDs: ids}, err
}

// ListProjects reads only this user's saved catalog entries, without a GitHub request.
func (q *Query) ListProjects(ctx context.Context, userID string) (ProjectListResult, error) {
	ids, err := q.store.List(ctx, userID)
	if err != nil {
		return ProjectListResult{}, err
	}
	result := ProjectListResult{Projects: make([]catalogapi.Project, 0, len(ids))}
	if len(ids) == 0 {
		return result, nil
	}
	items, err := q.projects.ProjectsByIDs(ctx, ids)
	if err != nil {
		return ProjectListResult{}, err
	}
	byID := make(map[string]catalogapi.Project, len(items))
	for _, project := range items {
		byID[project.ID] = project
	}
	for _, id := range ids {
		if project, exists := byID[id]; exists {
			result.Projects = append(result.Projects, project)
		}
	}
	return result, nil
}
