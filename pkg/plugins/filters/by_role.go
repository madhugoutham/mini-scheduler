package filters

import (
	"github.com/madhugoutham/mini-scheduler/pkg/plugins"
	"github.com/madhugoutham/mini-scheduler/pkg/types"
)

var _ plugins.Filter = (*ByRoleFilter)(nil)

// ByRoleFilter keeps only pods with a specific role (prefill/decode/unified).
// In llm-d, this is used for P/D disaggregation — the prefill scheduling pass
// filters to role=prefill pods, the decode pass filters to role=decode pods.
type ByRoleFilter struct {
	AllowedRole string // e.g., "decode" or "prefill"
}

func NewByRoleFilter(role string) *ByRoleFilter {
	return &ByRoleFilter{AllowedRole: role}
}

func (f *ByRoleFilter) Name() string {
	return "by-role"
}

func (f *ByRoleFilter) Filter(ctx *types.SchedulingContext, pods []*types.Pod) []*types.Pod {
	var result []*types.Pod
	for _, pod := range pods {
		if pod.Role == f.AllowedRole || pod.Role == "unified" {
			result = append(result, pod)
		}
	}
	return result
}
