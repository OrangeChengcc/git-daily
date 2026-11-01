package github

import (
	"context"
	"fmt"
	"math"
)

type StarWeek struct {
	Week  int64   `json:"week"`
	Total int64   `json:"total"`
	Days  []int64 `json:"days"`
}

// Six weeks cover thirty days even when the current week has just begun.
func (c *Client) GetStarHistory(ctx context.Context, id string) ([]StarWeek, error) {
	if !repositoryID.MatchString(id) {
		return nil, fmt.Errorf("invalid repository identifier")
	}
	var payload []struct {
		Week  *int64   `json:"week"`
		Total *int64   `json:"total"`
		Days  []*int64 `json:"days"`
	}
	if err := c.getJSONVersion(ctx, "/repos/"+id+"/stargazers/history?per_page=6&page=1", &payload, 1<<20, "2026-03-10"); err != nil {
		return nil, err
	}
	if len(payload) == 0 || len(payload) > 6 {
		return nil, fmt.Errorf("missing or excessive GitHub star history")
	}
	history := make([]StarWeek, 0, len(payload))
	for i, raw := range payload {
		if raw.Week == nil || raw.Total == nil || *raw.Week <= 0 || *raw.Total < 0 || len(raw.Days) != 7 || (i > 0 && *raw.Week >= history[i-1].Week) {
			return nil, fmt.Errorf("invalid GitHub star history")
		}
		week := StarWeek{Week: *raw.Week, Total: *raw.Total, Days: make([]int64, 7)}
		var total int64
		for day, count := range raw.Days {
			if count == nil || *count < 0 || *count > math.MaxInt64-total {
				return nil, fmt.Errorf("invalid GitHub daily star count")
			}
			week.Days[day] = *count
			total += *count
		}
		if total != week.Total {
			return nil, fmt.Errorf("inconsistent GitHub weekly star total")
		}
		history = append(history, week)
	}
	return history, nil
}
