package githubapi

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	source "gitdaily/api/internal/shared/github"
	"net/http"
)

func (c *Client) GetREADME(ctx context.Context, id string) (README, error) {
	if !source.RepositoryRef(id).Valid() {
		return README{}, fmt.Errorf("invalid repository identifier")
	}
	// Pin the snapshot to a repository commit. The README response's sha is a
	// blob identifier and cannot be used as a ref for linked images or files.
	var commits []struct {
		SHA string `json:"sha"`
	}
	if err := c.getJSON(ctx, "/repos/"+id+"/commits?per_page=1", &commits, 1<<20); err != nil {
		return README{}, err
	}
	if len(commits) == 0 || !commitID.MatchString(commits[0].SHA) {
		return README{}, fmt.Errorf("invalid GitHub commit")
	}
	commitSHA := commits[0].SHA
	var payload struct {
		Name        string `json:"name"`
		Path        string `json:"path"`
		SHA         string `json:"sha"`
		Content     string `json:"content"`
		Encoding    string `json:"encoding"`
		HTMLURL     string `json:"html_url"`
		DownloadURL string `json:"download_url"`
	}
	if err := c.getJSONVersion(ctx, "/repos/"+id+"/readme?ref="+commitSHA, &payload, 4<<20, "2022-11-28"); err != nil {
		var status *httpStatusError
		if errors.As(err, &status) && status.code == http.StatusNotFound {
			return README{}, ErrNoREADME
		}
		return README{}, err
	}
	if payload.Name == "" || payload.Path == "" || payload.SHA == "" || payload.Content == "" || payload.Encoding != "base64" {
		return README{}, fmt.Errorf("incomplete GitHub README data")
	}
	content, err := base64.StdEncoding.DecodeString(payload.Content)
	if err != nil {
		return README{}, fmt.Errorf("invalid GitHub README encoding")
	}
	if len(content) == 0 || len(content) > 1<<20 {
		return README{}, fmt.Errorf("GitHub README exceeds 1 MiB limit")
	}
	return README{Name: payload.Name, Path: payload.Path, SHA: payload.SHA, CommitSHA: commitSHA, Content: string(content), Encoding: payload.Encoding, HTMLURL: payload.HTMLURL, DownloadURL: payload.DownloadURL}, nil
}
