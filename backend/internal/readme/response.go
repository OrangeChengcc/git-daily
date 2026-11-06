package readme

import (
	"gitdaily/api/internal/projects"
)

type DetailResponse struct {
	Project      projects.Project `json:"project"`
	Readme       *ReadmeDetail    `json:"readme"`
	ReadmeStatus string           `json:"readmeStatus"`
}

type MediaResponse struct {
	Media []MediaItem `json:"media"`
}
