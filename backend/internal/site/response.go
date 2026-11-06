package site

import "time"

type RepositoryResponse struct {
	Repository  string    `json:"repository"`
	HTMLURL     string    `json:"htmlUrl"`
	Stars       int64     `json:"stars"`
	UpdatedAt   time.Time `json:"updatedAt"`
	Unavailable bool      `json:"unavailable"`
}

type StarResponse struct {
	Starred bool `json:"starred"`
}

type StarError struct {
	Code  string `json:"code"`
	Error string `json:"error"`
}
