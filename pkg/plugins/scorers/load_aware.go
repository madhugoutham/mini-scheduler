package scorers

import (
	"github.com/madhugoutham/mini-scheduler/pkg/plugins"
	"github.com/madhugoutham/mini-scheduler/pkg/types"
)

var _ plugins.Scorer = (*LoadAwareScorer)(nil)

// LoadAwareScorer penalizes pods based on their queue depth.
// This is the MOST IMPORTANT scorer for preventing tail latency.
//
// Math: Every queued request adds ~avg_prefill time to YOUR TTFT._
// If avg prefill = 100ms and queue = 10, your request waits 1
// just in the queue before prefill even starts.
//
// Score = -Weight * QueueDepth
// Default weight = 10.0, so queue=5 gives score=-50
type LoadAwareScorer struct {
	Weight float64
}

func NewLoadAwareScorer(weight float64) *LoadAwareScorer {
	if weight == 0 {
		weight = 10.0 // default
	}
	return &LoadAwareScorer{Weight: weight}
}
func (s *LoadAwareScorer) Name() string { return "load-aware" }
func (s *LoadAwareScorer) Score(ctx *types.SchedulingContext, pod *types.Pod) float64 {
	return -s.Weight * float64(pod.QueueDepth)
}
