package readme

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"time"

	"gitdaily/api/internal/projects"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var projectIDPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

type Handler struct {
	store    *Repository
	projects ProjectReader
}

type ProjectReader interface {
	GetProject(context.Context, string) (projects.Project, error)
}

func NewHandler(store *Repository, projectStore ProjectReader) *Handler {
	return &Handler{store: store, projects: projectStore}
}

type DetailResponse struct {
	Project projects.Project `json:"project"`
	Readme  *ReadmeDetail    `json:"readme"`
	Summary *SummaryDetail   `json:"summary"`
}
type ReadmeDetail struct {
	Content     string    `json:"content"`
	SourceURL   string    `json:"sourceUrl"`
	CommitSHA   string    `json:"commitSha,omitempty"`
	ContentHash string    `json:"contentHash"`
	FetchedAt   time.Time `json:"fetchedAt"`
}
type SummaryDetail struct {
	Status      string     `json:"status"`
	Text        string     `json:"text,omitempty"`
	GeneratedAt *time.Time `json:"generatedAt,omitempty"`
}

func (h *Handler) Detail(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "owner") + "/" + chi.URLParam(r, "repo")
	if !projectIDPattern.MatchString(projectID) {
		respond(w, http.StatusBadRequest, map[string]string{"error": "无效的项目编号"})
		return
	}
	project, err := h.projects.GetProject(r.Context(), projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		respond(w, http.StatusNotFound, map[string]string{"error": "项目不存在"})
		return
	}
	if err != nil {
		respond(w, http.StatusServiceUnavailable, map[string]string{"error": "项目详情暂时不可用"})
		return
	}
	detail := DetailResponse{Project: project}
	snapshot, err := h.store.queries.GetProjectReadmeDetail(r.Context(), project.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		respond(w, http.StatusServiceUnavailable, map[string]string{"error": "README 暂时不可用"})
		return
	}
	if err == nil {
		detail.Readme = &ReadmeDetail{Content: snapshot.Content, SourceURL: snapshot.SourceUrl, CommitSHA: optional(snapshot.CommitSha), ContentHash: snapshot.ContentHash, FetchedAt: snapshot.FetchedAt.Time}
		if snapshot.SummaryStatus.Valid {
			detail.Summary = &SummaryDetail{Status: snapshot.SummaryStatus.String}
			if snapshot.SummaryStatus.String == "ready" {
				detail.Summary.Text = optional(snapshot.Summary)
				if snapshot.GeneratedAt.Valid {
					detail.Summary.GeneratedAt = &snapshot.GeneratedAt.Time
				}
			}
		}
	}
	respond(w, http.StatusOK, detail)
}

func (h *Handler) Media(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "owner") + "/" + chi.URLParam(r, "repo")
	if !projectIDPattern.MatchString(projectID) {
		respond(w, http.StatusBadRequest, map[string]string{"error": "无效的项目编号"})
		return
	}
	items, err := h.store.ListMedia(r.Context(), projectID)
	if err != nil {
		respond(w, http.StatusServiceUnavailable, map[string]string{"error": "README 媒体暂时不可用"})
		return
	}
	media := make([]MediaItem, 0, len(items))
	for _, item := range items {
		media = append(media, MediaItem{Position: item.Position, Kind: item.Kind, URL: item.Url, AltText: optional(item.AltText), Title: optional(item.Title), Recommended: item.Recommended})
	}
	respond(w, http.StatusOK, MediaResponse{Media: media})
}

type MediaResponse struct {
	Media []MediaItem `json:"media"`
}

type MediaItem struct {
	Position    int32  `json:"position"`
	Kind        string `json:"kind"`
	URL         string `json:"url"`
	AltText     string `json:"altText,omitempty"`
	Title       string `json:"title,omitempty"`
	Recommended bool   `json:"recommended"`
}

func optional(value pgtype.Text) string {
	if !value.Valid {
		return ""
	}
	return value.String
}

func respond(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
