package search

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	db "gitdaily/api/internal/platform/postgres/sqlc"
	"gitdaily/api/internal/projects"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"sort"
	"strings"
	"time"
)

type Service struct {
	pool  *pgxpool.Pool
	q     *db.Queries
	embed Embedder
	cache *redis.Client
	slots chan struct{}
}

func NewService(pool *pgxpool.Pool, embed Embedder, cache *redis.Client) *Service {
	return &Service{pool, db.New(pool), embed, cache, make(chan struct{}, 4)}
}

type Hit struct {
	projects.Project
	Score     float64 `json:"score"`
	MatchType string  `json:"matchType"`
}
type Response struct {
	Query           string `json:"query"`
	Projects        []Hit  `json:"projects"`
	Mode            string `json:"mode"`
	Degraded        bool   `json:"degraded"`
	IndexedProjects int64  `json:"indexedProjects"`
}

func (s *Service) queryVector(ctx context.Context, query string) ([]float32, error) {
	key := fmt.Sprintf("gitdaily:search:query:v1:%x", sha256.Sum256([]byte(s.embed.Model()+":"+Pipeline+":"+query)))
	if s.cache != nil {
		cacheCtx, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
		data, err := s.cache.Get(cacheCtx, key).Bytes()
		cancel()
		if err == nil {
			var v []float32
			if json.Unmarshal(data, &v) == nil && validVector(v) {
				return v, nil
			}
		}
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		return nil, fmt.Errorf("search embedding capacity reached")
	}
	vectors, err := s.embed.Embed(ctx, []string{"Instruct: Given a request, retrieve open-source projects that satisfy the user's requirements.\nQuery: " + query})
	if err != nil {
		return nil, err
	}
	if s.cache != nil {
		data, _ := json.Marshal(vectors[0])
		cacheCtx, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
		_ = s.cache.Set(cacheCtx, key, data, 24*time.Hour).Err()
		cancel()
	}
	return vectors[0], nil
}

type ranked struct {
	id                string
	score             float64
	keyword, semantic bool
}

func fuse(keywords []db.SearchKeywordCandidatesRow, vectors []db.SearchVectorCandidatesRow) []ranked {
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
func (s *Service) Search(ctx context.Context, query string) (Response, error) {
	result := Response{Query: query, Projects: []Hit{}, Mode: "keyword", Degraded: true}
	keywords, err := s.q.SearchKeywordCandidates(ctx, query)
	if err != nil {
		return result, err
	}
	count, err := s.q.CountCurrentSearchDocuments(ctx, db.CountCurrentSearchDocumentsParams{EmbeddingModel: textValue(s.embed.Model()), PipelineVersion: Pipeline})
	if err != nil {
		return result, err
	}
	result.IndexedProjects = count
	var vectors []db.SearchVectorCandidatesRow
	if count > 0 {
		embedCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
		v, embedErr := s.queryVector(embedCtx, query)
		cancel()
		if embedErr == nil {
			vectors, err = s.q.SearchVectorCandidates(ctx, db.SearchVectorCandidatesParams{Embedding: vectorText(v), Model: textValue(s.embed.Model()), Pipeline: Pipeline})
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
	rows, err := s.q.ListSearchResultProjects(ctx, ids)
	if err != nil {
		return result, err
	}
	byID := map[string]db.ProjectCatalog{}
	for _, p := range rows {
		byID[p.ID] = p
	}
	for _, r := range ranked {
		row, ok := byID[r.id]
		if !ok {
			continue
		}
		p := projects.FromCatalog(row)
		if strings.TrimSpace(p.Description) == "" && p.GitHubDescription != nil {
			p.Description = *p.GitHubDescription
		}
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
