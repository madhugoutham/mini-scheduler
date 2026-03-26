package filters

import (
	"github.com/madhugoutham/mini-scheduler/pkg/plugins"
	"github.com/madhugoutham/mini-scheduler/pkg/types"
)

var _ plugins.Filter = (*ReadyFilter)(nil)

// ReadyFilter removes pods that haven't passed their health check.
// In production, a pod might be "Running" in K8s but still loading the model
// (vLLM can take 60+ seconds to load a 70B model into GPU memory).
type ReadyFilter struct{}

func NewReadyFilter() *ReadyFilter { return &ReadyFilter{} }

func (f *ReadyFilter) Name() string { return "ready" }

func (f *ReadyFilter) Filter(ctx *types.SchedulingContext, pods []*types.Pod) []*types.Pod {
	var result []*types.Pod
	for _, pod := range pods {
		if pod.IsReady {
			result = append(result, pod)
		}
	}
	return result
}
