package github

import (
	source "gitdaily/api/internal/contracts/github"
	"time"
)

type wireOwner struct {
	Login     string `json:"login"`
	AvatarURL string `json:"avatar_url"`
}

type wireLicense struct {
	SPDXID string `json:"spdx_id"`
	Name   string `json:"name"`
}

type wireRepository struct {
	Owner            *wireOwner   `json:"owner,omitempty"`
	License          *wireLicense `json:"license,omitempty"`
	ID               int64        `json:"id"`
	Name             string       `json:"name"`
	FullName         string       `json:"full_name"`
	HTMLURL          string       `json:"html_url"`
	Description      *string      `json:"description"`
	Language         *string      `json:"language"`
	Stars            *int64       `json:"stargazers_count"`
	Forks            *int64       `json:"forks_count"`
	SubscribersCount *int64       `json:"subscribers_count"`
	CreatedAt        time.Time    `json:"created_at"`
	UpdatedAt        time.Time    `json:"updated_at"`
	PushedAt         time.Time    `json:"pushed_at"`
	OpenIssues       int64        `json:"open_issues_count"`
	DefaultBranch    string       `json:"default_branch"`
	Topics           []string     `json:"topics"`
	Homepage         *string      `json:"homepage"`
	Archived         bool         `json:"archived"`
	Disabled         bool         `json:"disabled"`
	Visibility       string       `json:"visibility"`
	Fork             bool         `json:"fork"`
	IsTemplate       bool         `json:"is_template"`
	CloneURL         string       `json:"clone_url"`
	SSHURL           string       `json:"ssh_url"`
}

type wireStarredRepository struct {
	Repository wireRepository `json:"repo"`
	StarredAt  time.Time      `json:"starred_at"`
}

func (w wireRepository) repository() source.Repository {
	return source.Repository{Owner: (*source.Owner)(w.Owner), License: (*source.License)(w.License), ID: w.ID, Name: w.Name, FullName: w.FullName, HTMLURL: w.HTMLURL, Description: w.Description, Language: w.Language, Stars: w.Stars, Forks: w.Forks, SubscribersCount: w.SubscribersCount, CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt, PushedAt: w.PushedAt, OpenIssues: w.OpenIssues, DefaultBranch: w.DefaultBranch, Topics: w.Topics, Homepage: w.Homepage, Archived: w.Archived, Disabled: w.Disabled, Visibility: w.Visibility, Fork: w.Fork, IsTemplate: w.IsTemplate, CloneURL: w.CloneURL, SSHURL: w.SSHURL}
}
