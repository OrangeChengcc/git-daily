package searchprojects

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"sort"
	"time"

	catalogapi "gitdaily/api/internal/contexts/catalog/contracts"
	"gitdaily/api/internal/contexts/search/application/indexing"

	"golang.org/x/sync/singleflight"
)

var ErrCapacity = errors.New("search capacity reached")

type Store interface {
	Keywords(context.Context, string) ([]KeywordCandidate, error)
	CountDocuments(context.Context, string, string) (int64, error)
	Vectors(context.Context, []float32, string, string) ([]VectorCandidate, error)
}

type QueryCache interface {
	Get(context.Context, string) ([]float32, bool)
	Set(context.Context, string, []float32)
}

type Embedder interface {
	Embed(context.Context, []string) ([][]float32, error)
	Model() string
}

// ProjectReader supplies business projects without exposing another module's rows.
type ProjectReader interface {
	ProjectsByIDs(context.Context, []string) ([]catalogapi.Project, error)
}

// EmbeddingBudget bounds paid anonymous query calls across all API instances.
type EmbeddingBudget interface {
	AllowEmbedding(context.Context) (bool, error)
}

type Hit struct {
	catalogapi.Project
	Score     float64
	MatchType string
}

type KeywordCandidate struct {
	ProjectID    string
	KeywordScore float64
}

type VectorCandidate struct {
	ProjectID  string
	Similarity float64
}

type SearchResult struct {
	Query           string
	Projects        []Hit
	Mode            string
	Degraded        bool
	IndexedProjects int64
}

type UseCase struct {
	budget       EmbeddingBudget
	searchSlots  chan struct{}
	store        Store
	projects     ProjectReader
	embed        Embedder
	cache        QueryCache
	slots        chan struct{}
	queryVectors singleflight.Group
	searches     singleflight.Group
}

func New(store Store, embed Embedder, cache QueryCache, projectReader ProjectReader) *UseCase {
	return &UseCase{store: store, projects: projectReader, embed: embed, cache: cache, slots: make(chan struct{}, 4), searchSlots: make(chan struct{}, 16)}
}

func (u *UseCase) UseEmbeddingBudget(budget EmbeddingBudget) { u.budget = budget }

func (u *UseCase) Search(ctx context.Context, query string) (SearchResult, error) {
	call := u.searches.DoChan(query, func() (any, error) {
		sharedCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		return u.searchOnce(sharedCtx, query)
	})
	select {
	case <-ctx.Done():
		return SearchResult{}, ctx.Err()
	case result := <-call:
		if result.Err != nil {
			return SearchResult{}, result.Err
		}
		return result.Val.(SearchResult), nil
	}
}

func (u *UseCase) searchOnce(ctx context.Context, query string) (SearchResult, error) {
	select {
	case u.searchSlots <- struct{}{}:
		defer func() { <-u.searchSlots }()
	default:
		return SearchResult{}, ErrCapacity
	}
	result := SearchResult{Query: query, Projects: []Hit{}, Mode: "keyword", Degraded: true}
	keywords, err := u.store.Keywords(ctx, query)
	if err != nil {
		return result, err
	}
	count, err := u.store.CountDocuments(ctx, u.embed.Model(), indexing.Pipeline)
	if err != nil {
		return result, err
	}
	result.IndexedProjects = count
	var vectors []VectorCandidate
	if count > 0 {
		embedCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
		v, embedErr := u.queryVector(embedCtx, query)
		cancel()
		if embedErr == nil {
			vectors, err = u.store.Vectors(ctx, v, u.embed.Model(), indexing.Pipeline)
			if err != nil {
				return result, err
			}
			result.Mode = "hybrid"
			result.Degraded = false
		}
	}
	ranked := fuse(keywords, vectors)
	if len(ranked) > 20 {
		ranked = ranked[:20]
	}
	if len(ranked) == 0 {
		return result, nil
	}
	ids := make([]string, len(ranked))
	for i, r := range ranked {
		ids[i] = r.id
	}
	rows, err := u.projects.ProjectsByIDs(ctx, ids)
	if err != nil {
		return result, err
	}
	byID := map[string]catalogapi.Project{}
	for _, p := range rows {
		byID[p.ID] = p
	}
	for _, r := range ranked {
		row, ok := byID[r.id]
		if !ok {
			continue
		}
		p := row
		kind := "semantic"
		if r.keyword {
			kind = "keyword"
		}
		if r.keyword && r.semantic {
			kind = "hybrid"
		}
		result.Projects = append(result.Projects, Hit{p, r.score, kind})
	}
	return result, nil
}

func (u *UseCase) queryVector(ctx context.Context, query string) ([]float32, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key := fmt.Sprintf("gitdaily:search:query:v2:%x", sha256.Sum256([]byte(u.embed.Model()+":"+indexing.Pipeline+":"+query)))
	if u.cache != nil {
		if v, ok := u.cache.Get(ctx, key); ok {
			return v, nil
		}
	}
	call := u.queryVectors.DoChan(key, func() (any, error) {
		// One cancelled client must not cancel the other callers sharing this work.
		sharedCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 6*time.Second)
		defer cancel()
		// Another completed request may have filled Redis after the first lookup.
		if u.cache != nil {
			if v, ok := u.cache.Get(sharedCtx, key); ok {
				return v, nil
			}
		}
		select {
		case u.slots <- struct{}{}:
			defer func() { <-u.slots }()
		default:
			return nil, fmt.Errorf("search embedding capacity reached")
		}
		if u.budget != nil {
			allowed, err := u.budget.AllowEmbedding(sharedCtx)
			if err != nil || !allowed {
				return nil, fmt.Errorf("query embedding budget unavailable")
			}
		}
		vectors, err := u.embed.Embed(sharedCtx, []string{"Instruct: Given a request, retrieve open-source projects that satisfy the user's requirements.\nQuery: " + query})
		if err != nil {
			return nil, err
		}
		if len(vectors) != 1 || !indexing.ValidVector(vectors[0]) {
			return nil, fmt.Errorf("invalid query embedding")
		}
		if u.cache != nil {
			u.cache.Set(sharedCtx, key, vectors[0])
		}
		return vectors[0], nil
	})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case result := <-call:
		if result.Err != nil {
			return nil, result.Err
		}
		return result.Val.([]float32), nil
	}
}

type ranked struct {
	id                string
	score             float64
	keyword, semantic bool
}

func fuse(keywords []KeywordCandidate, vectors []VectorCandidate) []ranked {
	merged := map[string]*ranked{}
	get := func(id string) *ranked {
		if merged[id] == nil {
			merged[id] = &ranked{id: id}
		}
		return merged[id]
	}
	for i, k := range keywords {
		r := get(k.ProjectID)
		r.keyword = true
		r.score += 0.6 / float64(60+i+1)
		if k.KeywordScore >= 100 {
			r.score += 1
		}
	}
	for i, v := range vectors {
		r := get(v.ProjectID)
		r.semantic = true
		r.score += 1 / float64(60+i+1)
	}
	out := make([]ranked, 0, len(merged))
	for _, r := range merged {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].score != out[j].score {
			return out[i].score > out[j].score
		}
		return out[i].id < out[j].id
	})
	return out
}
