// Package types defines the core data structures for the mini-scheduler.
// In the real llm-d, these come from the gateway-api-inference-extension.
package types

// Pod represents a vLLM backend server.
// In production, this data comes from Kubernetes informers watching the InferencePool.
type Pod struct {
	Name         string            // "vllm-decode-0"
	IP           string            // "10.244.3.89"
	Port         int               // 8000
	QueueDepth   int               // Number of requests waiting (vllm:num requests waiting)
	CacheHitRate float64           // Prefix cache hit rate (0.0 to 1.0)
	KVCacheUsage float64           // GPU KV cache usage (0.0 to 1.0)
	Role         string            // "prefill", "decode", or "unified"
	ModelName    string            // "llama-70b"
	IsReady      bool              // Pod health check passed
	Labels       map[string]string // Kubernetes labels
}

// GetAddress returns the pod's network address.
func (p *Pod) GetAddress() string {
	return p.IP + ":" + formatPort(p.Port)
}

func formatPort(port int) string {
	// Simple int to string without importing strconv for now
	if port == 0 {
		return "0"
	}
	result := ""
	n := port
	for n > 0 {
		result = string(rune('0'+n%10)) + result
		n /= 10
	}
	return result
}

// SchedulingContext holds information about the incoming inference request.
// In the real llm-d, this is parsed from the ext_proc request headers and body.
type SchedulingContext struct {
	RequestID  string // Unique identifier for this request
	ModelName  string // Which model the user wants (e.g., "llama-70b")
	PromptHash string // Hash of the prompt prefix (for cache matching)
	TokenCount int    // Number of input tokens in the prompt
	Priority   string // "Critical" or "Default" (from InferenceModel)
	SessionID  string // For session affinity (optional)
}

// SchedulingResult is what the scheduler returns after making a decision.
type SchedulingResult struct {
	SelectedPod  *Pod    // The chosen pod
	TotalScore   float64 // The winning score
	Reason       string  // Human-readable explanation
	FilteredFrom int     // How many pods we started with
	FilteredTo   int     // How many survived filtering
}
