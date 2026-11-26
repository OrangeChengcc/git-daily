package github

import (
	"encoding/json"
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

type wireSearchResult struct {
	TotalCount int              `json:"total_count"`
	Incomplete bool             `json:"incomplete_results"`
	Items      []wireRepository `json:"items"`
}

type wireStarredRepository struct {
	Repository wireRepository `json:"repo"`
	StarredAt  time.Time      `json:"starred_at"`
}

func (w wireRepository) repository() Repository {
	return Repository{Owner: (*Owner)(w.Owner), License: (*License)(w.License), ID: w.ID, Name: w.Name, FullName: w.FullName, HTMLURL: w.HTMLURL, Description: w.Description, Language: w.Language, Stars: w.Stars, Forks: w.Forks, SubscribersCount: w.SubscribersCount, CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt, PushedAt: w.PushedAt, OpenIssues: w.OpenIssues, DefaultBranch: w.DefaultBranch, Topics: w.Topics, Homepage: w.Homepage, Archived: w.Archived, Disabled: w.Disabled, Visibility: w.Visibility, Fork: w.Fork, IsTemplate: w.IsTemplate, CloneURL: w.CloneURL, SSHURL: w.SSHURL}
}
func repositoryWire(r Repository) wireRepository {
	return wireRepository{Owner: (*wireOwner)(r.Owner), License: (*wireLicense)(r.License), ID: r.ID, Name: r.Name, FullName: r.FullName, HTMLURL: r.HTMLURL, Description: r.Description, Language: r.Language, Stars: r.Stars, Forks: r.Forks, SubscribersCount: r.SubscribersCount, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, PushedAt: r.PushedAt, OpenIssues: r.OpenIssues, DefaultBranch: r.DefaultBranch, Topics: r.Topics, Homepage: r.Homepage, Archived: r.Archived, Disabled: r.Disabled, Visibility: r.Visibility, Fork: r.Fork, IsTemplate: r.IsTemplate, CloneURL: r.CloneURL, SSHURL: r.SSHURL}
}
func (w wireSearchResult) result() SearchResult {
	return SearchResult{TotalCount: w.TotalCount, Incomplete: w.Incomplete, Items: fromWire(w.Items)}
}
func fromWire(items []wireRepository) []Repository {
	if items == nil {
		return nil
	}
	results := make([]Repository, len(items))
	for i, item := range items {
		results[i] = item.repository()
	}
	return results
}
func toWire(items []Repository) []wireRepository {
	if items == nil {
		return nil
	}
	results := make([]wireRepository, len(items))
	for i, item := range items {
		results[i] = repositoryWire(item)
	}
	return results
}

// DecodeCheckpoint reads the historical GitHub-shaped checkpoint representation.
func DecodeCheckpoint(data []byte, target any) error {
	switch v := target.(type) {
	case *Repository:
		var wire wireRepository
		if err := json.Unmarshal(data, &wire); err != nil {
			return err
		}
		*v = wire.repository()
		return nil
	case *[]Repository:
		var wire []wireRepository
		if err := json.Unmarshal(data, &wire); err != nil {
			return err
		}
		*v = fromWire(wire)
		return nil
	case *SearchResult:
		var wire wireSearchResult
		if err := json.Unmarshal(data, &wire); err != nil {
			return err
		}
		*v = wire.result()
		return nil
	default:
		return json.Unmarshal(data, target)
	}
}

// EncodeCheckpoint writes a checkpoint that earlier import commands can resume.
func EncodeCheckpoint(value any) ([]byte, error) {
	switch v := value.(type) {
	case Repository:
		value = repositoryWire(v)
	case []Repository:
		value = toWire(v)
	case SearchResult:
		value = wireSearchResult{v.TotalCount, v.Incomplete, toWire(v.Items)}
	}
	return json.MarshalIndent(value, "", "  ")
}
