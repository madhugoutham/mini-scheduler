package test

import (
	"testing"

	"github.com/madhugoutham/mini-scheduler/pkg/plugins"
	"github.com/madhugoutham/mini-scheduler/pkg/plugins/filters"
	"github.com/madhugoutham/mini-scheduler/pkg/plugins/scorers"
	"github.com/madhugoutham/mini-scheduler/pkg/scheduling"
	"github.com/madhugoutham/mini-scheduler/pkg/types"
)

func makePods() []*types.Pod {
	return []*types.Pod{
		{Name: "pod-0", QueueDepth: 2, CacheHitRate: 0.9, KVCacheUsage: 0.5, Role: "decode", IsReady: true},
		{Name: "pod-1", QueueDepth: 8, CacheHitRate: 0.1, KVCacheUsage: 0.4, Role: "decode", IsReady: true},
		{Name: "pod-2", QueueDepth: 0, CacheHitRate: 0.5, KVCacheUsage: 0.3, Role: "prefill", IsReady: true},
		{Name: "pod-3", QueueDepth: 15, CacheHitRate: 0.95, KVCacheUsage: 0.92, Role: "decode", IsReady: false},
	}
}

func TestByRoleFilter(t *testing.T) {
	tests := []struct {
		name      string
		role      string
		wantCount int
	}{
		{"filter to decode", "decode", 3},   // pod-0, pod-1, pod-3
		{"filter to prefill", "prefill", 1}, // pod-2
		{"filter to unified", "unified", 0}, // none
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := filters.NewByRoleFilter(tt.role)
			result := f.Filter(&types.SchedulingContext{}, makePods())
			if len(result) != tt.wantCount {
				t.Errorf("got %d pods, want %d", len(result), tt.wantCount)
			}
		})
	}
}

func TestReadyFilter(t *testing.T) {
	f := filters.NewReadyFilter()
	result := f.Filter(&types.SchedulingContext{}, makePods())
	// pod-3 is not ready, should be filtered out
	if len(result) != 3 {
		t.Errorf("got %d pods, want 3 (pod-3 should be filtered)", len(result))
	}
}

func TestMaxQueueFilter(t *testing.T) {
	tests := []struct {
		name      string
		maxQueue  int
		wantCount int
	}{
		{"max 10 removes heavy queue", 10, 3}, // pod-3 has queue 15
		{"max 5 removes moderate", 5, 2},      // pod-1(8) and pod-3(15) removed
		{"max 0 keeps only empty", 0, 1},       // only pod-2 (queue=0)
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := filters.NewMaxQueueFilter(tt.maxQueue)
			result := f.Filter(&types.SchedulingContext{}, makePods())
			if len(result) != tt.wantCount {
				t.Errorf("got %d, want %d", len(result), tt.wantCount)
			}
		})
	}
}

func TestLoadAwareScorer(t *testing.T) {
	s := scorers.NewLoadAwareScorer(10.0)
	ctx := &types.SchedulingContext{}

	tests := []struct {
		name  string
		queue int
		want  float64
	}{
		{"empty queue", 0, 0},
		{"queue 5", 5, -50},
		{"queue 10", 10, -100},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pod := &types.Pod{QueueDepth: tt.queue}
			got := s.Score(ctx, pod)
			if got != tt.want {
				t.Errorf("got %.1f, want %.1f", got, tt.want)
			}
		})
	}
}

func TestKVCapacityScorer(t *testing.T) {
	s := scorers.NewKVCapacityScorer(50.0)
	ctx := &types.SchedulingContext{}

	tests := []struct {
		name  string
		usage float64
		check func(float64) bool
	}{
		{"low usage (no penalty)", 0.5, func(v float64) bool { return v == 0 }},
		{"medium usage (gentle)", 0.8, func(v float64) bool { return v < 0 && v > -50 }},
		{"high usage (severe)", 0.95, func(v float64) bool { return v <= -100 }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pod := &types.Pod{KVCacheUsage: tt.usage}
			got := s.Score(ctx, pod)
			if !tt.check(got) {
				t.Errorf("usage=%.2f: got score %.1f, unexpected", tt.usage, got)
			}
		})
	}
}

func TestFullSchedulingCycle(t *testing.T) {
	filterChain := []plugins.Filter{
		filters.NewReadyFilter(),
		filters.NewByRoleFilter("decode"),
		filters.NewMaxQueueFilter(12),
	}
	scorerChain := []plugins.Scorer{
		scorers.NewLoadAwareScorer(10.0),
		scorers.NewKVCapacityScorer(50.0),
	}

	sched := scheduling.NewScheduler(filterChain, scorerChain)
	ctx := &types.SchedulingContext{RequestID: "test-1", ModelName: "llama-70b"}

	result, err := sched.Schedule(ctx, makePods())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// pod-0 should win: decode, ready, queue=2, moderate KV usage
	// pod-1: queue=8 (heavy penalty)
	// pod-2: filtered (prefill role)
	// pod-3: filtered (not ready)
	if result.SelectedPod.Name != "pod-0" {
		t.Errorf("expected pod-0, got %s (score=%.1f)",
			result.SelectedPod.Name, result.TotalScore)
	}
}

func TestAllFilteredFallback(t *testing.T) {
	filterChain := []plugins.Filter{
		filters.NewMaxQueueFilter(0),     // Only queue=0 pods pass
		filters.NewByRoleFilter("decode"), // No decode pods with queue=0
	}
	scorerChain := []plugins.Scorer{
		scorers.NewLoadAwareScorer(10.0),
	}

	sched := scheduling.NewScheduler(filterChain, scorerChain)
	ctx := &types.SchedulingContext{RequestID: "test-fallback", ModelName: "llama-70b"}

	// Normal schedule should fail
	_, err := sched.Schedule(ctx, makePods())
	if err == nil {
		t.Error("expected error when all pods filtered, got nil")
	}

	// Fallback should succeed
	result, err := sched.ScheduleWithFallback(ctx, makePods())
	if err != nil {
		t.Fatalf("fallback should not fail: %v", err)
	}
	if result.SelectedPod == nil {
		t.Fatal("fallback should return a pod")
	}
	t.Logf("Fallback selected: %s (queue=%d)",
		result.SelectedPod.Name, result.SelectedPod.QueueDepth)
}
