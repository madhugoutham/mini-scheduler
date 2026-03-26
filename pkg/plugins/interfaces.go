package plugins

import "github.com/madhugoutham/mini-scheduler/pkg/types"

type Filter interface {
	Name() string
	Filter(ctx *types.SchedulingContext, pods []*types.Pod) []*types.Pod
}

type Scorer interface {
	Name() string
	Score(ctx *types.SchedulingContext, pod *types.Pod) float64
}
