package daily

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"sort"
)

// GenerateToday is the same use case for the scheduler and the one-shot command.
// Reads never generate recommendations or contact GitHub.
func (s *DailyService) GenerateToday(ctx context.Context) (DailyGenerationResult, error) {
	date := s.now().In(dailyLocation).Format("2006-01-02")
	if !s.validDate(date) {
		return DailyGenerationResult{}, ErrInvalidDailyDate
	}
	result, err := s.store.PublishDaily(ctx, date, func(candidates []DailyCandidate) []string {
		return selectDailyCandidates(candidates, s.count, rand.Shuffle)
	})
	if err != nil {
		return result, err
	}
	if result.Created && s.cache != nil {
		if err := s.cache.Invalidate(ctx, date); err != nil {
			slog.Warn("daily publication cache invalidation failed", "date", date)
		} else {
			// Bypass any read started before publication when warming the new version.
			s.reads.Forget(date)
			if _, err := s.readThrough(ctx, date); err != nil {
				slog.Warn("daily publication cache warmup failed", "date", date)
			}
		}
	}
	slog.Info("daily recommendations ready", "date", date, "count", result.Count, "created", result.Created)
	return result, nil
}

func dailyTier(stars int64) int {
	switch {
	case stars < 1000:
		return -1
	case stars < 10000:
		return 0
	case stars < 20000:
		return 1
	case stars < 30000:
		return 2
	case stars < 50000:
		return 3
	default:
		return 4
	}
}

func selectDailyCandidates(candidates []DailyCandidate, count int, shuffle func(int, func(int, int))) []string {
	if count <= 0 {
		return []string{}
	}
	var pools [5][]string
	seen := make(map[string]bool, len(candidates))
	for _, candidate := range candidates {
		tier := dailyTier(candidate.Stars)
		if tier >= 0 && !seen[candidate.ProjectID] {
			pools[tier] = append(pools[tier], candidate.ProjectID)
			seen[candidate.ProjectID] = true
		}
	}
	for i := range pools {
		shuffle(len(pools[i]), func(a, b int) { pools[i][a], pools[i][b] = pools[i][b], pools[i][a] })
	}
	selected := make([]string, 0, count)
	weights := []int{3, 3, 2, 2}
	// The small 1k–10k pool receives at most one slot even at 15/20 per day.
	if count >= 10 && len(pools[0]) > 0 {
		selected = append(selected, pools[0][0])
		weights = []int{2, 3, 2, 2}
	}
	remaining := count - len(selected)
	weightSum := 0
	for _, weight := range weights {
		weightSum += weight
	}
	quotas := make([]int, len(weights))
	order := []int{0, 1, 2, 3}
	assigned := 0
	for i, weight := range weights {
		quotas[i] = remaining * weight / weightSum
		assigned += quotas[i]
	}
	sort.SliceStable(order, func(a, b int) bool {
		return remaining*weights[order[a]]%weightSum > remaining*weights[order[b]]%weightSum
	})
	for i := 0; i < remaining-assigned; i++ {
		quotas[order[i]]++
	}
	leftovers := make([]string, 0)
	for i, quota := range quotas {
		pool := pools[i+1]
		take := min(quota, len(pool))
		selected = append(selected, pool[:take]...)
		leftovers = append(leftovers, pool[take:]...)
	}
	// A depleted tier borrows from the other eligible pools without relaxing cooldown.
	shuffle(len(leftovers), func(a, b int) { leftovers[a], leftovers[b] = leftovers[b], leftovers[a] })
	selected = append(selected, leftovers[:min(count-len(selected), len(leftovers))]...)
	shuffle(len(selected), func(a, b int) { selected[a], selected[b] = selected[b], selected[a] })
	return selected
}
