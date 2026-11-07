package projects

import (
	"encoding/json"
	"github.com/gin-gonic/gin"
	"log/slog"
	"net/http"
	"time"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func (h *Handler) List(c *gin.Context) {
	w, r := c.Writer, c.Request
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	result, err := h.service.List(r.Context())
	if err != nil {
		slog.Error("list projects failed", "error", err)
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(ErrorResponse{Error: "项目数据暂时不可用"})
		return
	}
	_ = json.NewEncoder(w).Encode(newListResponse(result))
}

type ListResponse struct {
	Projects    []ProjectResponse `json:"projects"`
	Unavailable bool              `json:"unavailable"`
}

func newListResponse(result ListResult) ListResponse {
	var items []ProjectResponse
	if result.Projects != nil {
		items = make([]ProjectResponse, len(result.Projects))
		for i, project := range result.Projects {
			items[i] = NewProjectResponse(project)
		}
	}
	return ListResponse{Projects: items, Unavailable: result.Unavailable}
}

// ErrorResponse is the public error body.
type ErrorResponse struct {
	Error string `json:"error"`
}

type OwnerResponse struct {
	Login     string `json:"login"`
	AvatarURL string `json:"avatarUrl"`
}

type ProjectResponse struct {
	Owner             *OwnerResponse `json:"owner,omitempty"`
	License           *string        `json:"license,omitempty"`
	GitHubID          *int64         `json:"githubId,omitempty"`
	GitHubName        *string        `json:"githubName,omitempty"`
	FullName          *string        `json:"fullName,omitempty"`
	HTMLURL           *string        `json:"htmlUrl,omitempty"`
	SubscribersCount  *int64         `json:"subscribersCount,omitempty"`
	Disabled          bool           `json:"disabled"`
	Visibility        *string        `json:"visibility,omitempty"`
	Fork              bool           `json:"fork"`
	IsTemplate        bool           `json:"isTemplate"`
	CloneURL          *string        `json:"cloneUrl,omitempty"`
	SSHURL            *string        `json:"sshUrl,omitempty"`
	ID                string         `json:"id"`
	Description       string         `json:"description"`
	Language          string         `json:"language"`
	Stars             *int64         `json:"stars"`
	Forks             *int64         `json:"forks,omitempty"`
	GitHubDescription *string        `json:"githubDescription,omitempty"`
	CreatedAt         *time.Time     `json:"createdAt,omitempty"`
	UpdatedAt         *time.Time     `json:"updatedAt,omitempty"`
	PushedAt          *time.Time     `json:"pushedAt,omitempty"`
	OpenIssues        *int64         `json:"openIssues,omitempty"`
	DefaultBranch     string         `json:"defaultBranch,omitempty"`
	Topics            []string       `json:"topics"`
	Homepage          *string        `json:"homepage,omitempty"`
	Archived          bool           `json:"archived"`
	DataAvailable     bool           `json:"dataAvailable"`
	SyncedAt          *time.Time     `json:"syncedAt,omitempty"`
}

// NewProjectResponse maps business data to the public project contract.
func NewProjectResponse(p Project) ProjectResponse {
	result := ProjectResponse{
		License:           p.License,
		GitHubID:          p.GitHubID,
		GitHubName:        p.GitHubName,
		FullName:          p.FullName,
		HTMLURL:           p.HTMLURL,
		SubscribersCount:  p.SubscribersCount,
		Disabled:          p.Disabled,
		Visibility:        p.Visibility,
		Fork:              p.Fork,
		IsTemplate:        p.IsTemplate,
		CloneURL:          p.CloneURL,
		SSHURL:            p.SSHURL,
		ID:                p.ID,
		Description:       p.Description,
		Language:          p.Language,
		Stars:             p.Stars,
		Forks:             p.Forks,
		GitHubDescription: p.GitHubDescription,
		CreatedAt:         p.CreatedAt,
		UpdatedAt:         p.UpdatedAt,
		PushedAt:          p.PushedAt,
		OpenIssues:        p.OpenIssues,
		DefaultBranch:     p.DefaultBranch,
		Topics:            p.Topics,
		Homepage:          p.Homepage,
		Archived:          p.Archived,
		DataAvailable:     p.DataAvailable,
		SyncedAt:          p.SyncedAt,
	}
	if p.Owner != nil {
		result.Owner = &OwnerResponse{Login: p.Owner.Login, AvatarURL: p.Owner.AvatarURL}
	}
	return result
}
