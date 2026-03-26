package scorers

import (
	"github.com/madhugoutham/mini-scheduler/pkg/plugins"
	"github.com/madhugoutham/mini-scheduler/pkg/types"
)

var _ plugins.Scorer = (*KVCapacityScorer)(nil)

// KVCapacityScorer penalizes pods with high KV cache usage.
// When a pod's KV cache is >90% full, it starts evicting cached prefixes,
// which causes cache misses and recomputation — killing TTFT.
//
// This scorer gives a gentle penalty that increases sharply above 80%.
type KVCapacityScorer struct {
	Weight float64
}

func NewKVCapacityScorer(weight float64) *KVCapacityScorer {
	if weight == 0 {
		weight = 50.0
	}
	return &KVCapacityScorer{Weight: weight}
}
func (s *KVCapacityScorer) Name() string { return "kv-capacity" }
func (s *KVCapacityScorer) Score(ctx *types.SchedulingContext, pod *types.Pod) float64 {
	usage := pod.KVCacheUsage
	if usage < 0.7 {
		return 0 // Plenty of room, no penalty
	}
	if usage < 0.9 {
		return -s.Weight * (usage - 0.7) * 5 // Gentle ramp: 0 to -50
	}
	// Above 90%: severe penalty
	return -s.Weight * 2 // -100 (strong "stay away" signal)
}
