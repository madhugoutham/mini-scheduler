package filters

import (
	"github.com/madhugoutham/mini-scheduler/pkg/plugins"
	"github.com/madhugoutham/mini-scheduler/pkg/types"
)

var _ plugins.Filter = (*MaxQueueFilter)(nil)

// MaxQueueFilter removes pods whose queue depth exceeds a threshold.
// This is a SAFETY valve — even if a pod has great cache hits,
// if its queue is 50 deep, routing more traffic there will make
// EVERYONE's latency worse (including the requests already queued).
type MaxQueueFilter struct {
	MaxDepth int
}

func NewMaxQueueFilter(maxDepth int) *MaxQueueFilter {
	return &MaxQueueFilter{MaxDepth: maxDepth}
}

func (f *MaxQueueFilter) Name() string { return "max-queue" }

func (f *MaxQueueFilter) Filter(ctx *types.SchedulingContext, pods []*types.Pod) []*types.Pod {
	var result []*types.Pod
	for _, pod := range pods {
		if pod.QueueDepth <= f.MaxDepth {
			result = append(result, pod)
		}
	}
	return result
}
