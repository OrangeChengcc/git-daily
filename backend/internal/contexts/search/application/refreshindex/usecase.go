package refreshindex

import (
	"context"

	"gitdaily/api/internal/contexts/search/application/indexing"
)

type Store interface {
	Sources(context.Context) ([]indexing.Source, error)
	Versions(context.Context) ([]indexing.DocumentVersion, error)
	Enqueue(context.Context, indexing.IndexJob) error
}

type Embedder interface {
	Model() string
}

type UseCase struct {
	store Store
	embed Embedder
}

func New(store Store, embed Embedder) *UseCase {
	return &UseCase{store: store, embed: embed}
}

func (u *UseCase) Execute(ctx context.Context) error {
	sources, err := u.store.Sources(ctx)
	if err != nil {
		return err
	}
	versions, err := u.store.Versions(ctx)
	if err != nil {
		return err
	}
	ready := map[string]bool{}
	for _, v := range versions {
		if v.EmbeddingModel == u.embed.Model() && v.PipelineVersion == indexing.Pipeline {
			ready[v.ProjectID+":"+v.ContentHash] = true
		}
	}
	for _, src := range sources {
		text, hash := indexing.Document(src)
		if ready[src.ID+":"+hash] {
			continue
		}
		if err := u.store.Enqueue(ctx, indexing.IndexJob{ProjectID: src.ID, SearchText: text, ContentHash: hash, EmbeddingModel: u.embed.Model(), PipelineVersion: indexing.Pipeline}); err != nil {
			return err
		}
	}
	return nil
}
