package scheduling

import (
	"fmt"
	"math"

	"github.com/madhugoutham/mini-scheduler/pkg/plugins"
	"github.com/madhugoutham/mini-scheduler/pkg/types"
)

// Scheduler orchestrates the 4-phase scheduling cycle:
// Discover → Filter → Score → Select
//
// This is the CORE of the EPP. In the real llm-d, the Scheduler
// is invoked by the ext_proc handler for every incoming request.
type Scheduler struct {
	Filters []plugins.Filter
	Scorers []plugins.Scorer
}

// NewScheduler creates a scheduler with the given plugins.
func NewScheduler(filters []plugins.Filter, scorers []plugins.Scorer) *Scheduler {
	return &Scheduler{
		Filters: filters,
		Scorers: scorers,
	}
}

// Schedule runs the complete scheduling cycle and returns the best pod.
func (s *Scheduler) Schedule(ctx *types.SchedulingContext, pods []*types.Pod) (*types.SchedulingResult, error) {
	if len(pods) == 0 {
		return nil, fmt.Errorf("no pods available for model %s", ctx.ModelName)
	}
	startCount := len(pods)
	// ═══ PHASE 2: FILTER ═══
	// Run all filters in order. Each narrows the candidate list.
	candidates := pods
	for _, filter := range s.Filters {
		before := len(candidates)
		candidates = filter.Filter(ctx, candidates)
		fmt.Printf(" [filter:%s] %d → %d pods\n", filter.Name(), before, len(candidates))
	}
	if len(candidates) == 0 {
		return nil, fmt.Errorf("all %d pods filtered out for %s", startCount, ctx.RequestID)
	}
	// ═══ PHASE 3: SCORE ═══
	// Run all scorers on every candidate. Sum scores per pod.
	type scoredPod struct {
		pod   *types.Pod
		score float64
	}
	scoredPods := make([]scoredPod, 0, len(candidates))
	for _, pod := range candidates {
		totalScore := 0.0
		for _, scorer := range s.Scorers {
			score := scorer.Score(ctx, pod)
			totalScore += score
			fmt.Printf(" [scorer:%s] %s = %.1f\n", scorer.Name(), pod.Name, score)
		}
		fmt.Printf(" [TOTAL] %s = %.1f\n", pod.Name, totalScore)
		scoredPods = append(scoredPods, scoredPod{pod: pod, score: totalScore})
	}
	// ═══ PHASE 4: SELECT ═══
	// Pick the pod with the highest total score.
	best := scoredPods[0]
	for _, sp := range scoredPods[1:] {
		if sp.score > best.score {
			best = sp
		}
	}
	// Build detailed reason string
	reason := fmt.Sprintf("selected %s (score=%.1f) from %d candidates (started with %d pods)",
		best.pod.Name, best.score, len(candidates), startCount)
	return &types.SchedulingResult{
		SelectedPod:  best.pod,
		TotalScore:   best.score,
		Reason:       reason,
		FilteredFrom: startCount,
		FilteredTo:   len(candidates),
	}, nil
}

// ScheduleWithFallback tries the normal schedule cycle. If all pods are
// filtered out, falls back to the pod with the shortest queue.
func (s *Scheduler) ScheduleWithFallback(ctx *types.SchedulingContext, pods []*types.Pod) (*types.SchedulingResult, error) {
	result, err := s.Schedule(ctx, pods)
	if err == nil {
		return result, nil
	}
	// Fallback: find the least-loaded pod regardless of filters
	fmt.Printf(" [FALLBACK] Normal scheduling failed: %v\n", err)
	fmt.Printf(" [FALLBACK] Falling back to least-loaded pod\n")
	var bestPod *types.Pod
	minQueue := math.MaxInt32
	for _, pod := range pods {
		if pod.IsReady && pod.QueueDepth < minQueue {
			minQueue = pod.QueueDepth
			bestPod = pod
		}
	}

	if bestPod == nil {
		return nil, fmt.Errorf("no ready pods available at all")
	}

	return &types.SchedulingResult{
		SelectedPod:  bestPod,
		TotalScore:   0,
		Reason:       fmt.Sprintf("FALLBACK: selected least-loaded pod %s (queue=%d)", bestPod.Name, bestPod.QueueDepth),
		FilteredFrom: len(pods),
		FilteredTo:   1,
	}, nil
}
