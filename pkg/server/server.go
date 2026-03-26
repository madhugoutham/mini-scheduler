package server

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync/atomic"

	"github.com/madhugoutham/mini-scheduler/pkg/scheduling"
	"github.com/madhugoutham/mini-scheduler/pkg/types"
)

// Server is a simplified HTTP server that mimics the EPP's ext_proc interface.
// In production, this would be a gRPC server implementing the ext_proc protocol.
// For learning, we use HTTP so you can test with curl.
type Server struct {
	scheduler *scheduling.Scheduler
	pods      []*types.Pod
	requestID atomic.Int64
}

// NewServer creates a new server with the given scheduler and pod list.
func NewServer(scheduler *scheduling.Scheduler, pods []*types.Pod) *Server {
	return &Server{
		scheduler: scheduler,
		pods:      pods,
	}
}

// InferenceRequest matches the OpenAI API format (simplified).
type InferenceRequest struct {
	Model    string `json:"model"`
	Messages []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"messages"`
	MaxTokens int  `json:"max_tokens"`
	Stream    bool `json:"stream"`
}

// SchedulingResponse is what our EPP returns.
type SchedulingResponse struct {
	RequestID    string  `json:"request_id"`
	SelectedPod  string  `json:"selected_pod"`
	PodAddress   string  `json:"pod_address"`
	Score        float64 `json:"score"`
	Reason       string  `json:"reason"`
	FilteredFrom int     `json:"filtered_from"`
	FilteredTo   int     `json:"filtered_to"`
}

// Start begins listening for requests.
func (s *Server) Start(port int) error {
	http.HandleFunc("/schedule", s.handleSchedule)
	http.HandleFunc("/health", s.handleHealth)
	http.HandleFunc("/pods", s.handlePods)

	addr := fmt.Sprintf(":%d", port)
	log.Printf(" Mini-scheduler EPP listening on %s", addr)
	log.Printf(" POST /schedule — Schedule an inference request")
	log.Printf(" GET /health — Health check")
	log.Printf(" GET /pods — List all known pods")
	return http.ListenAndServe(addr, nil)
}

func (s *Server) handleSchedule(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}

	var req InferenceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}

	// Build scheduling context from the request
	id := s.requestID.Add(1)
	ctx := &types.SchedulingContext{
		RequestID:  fmt.Sprintf("req-%d", id),
		ModelName:  req.Model,
		PromptHash: hashPrompt(req),
		TokenCount: estimateTokens(req),
		Priority:   "Default",
	}

	log.Printf("\n═══ SCHEDULING REQUEST %s ═══", ctx.RequestID)
	log.Printf(" Model: %s | Tokens: ~%d | Prefix: %s",
		ctx.ModelName, ctx.TokenCount, ctx.PromptHash[:8])

	// Run the scheduling cycle!
	result, err := s.scheduler.ScheduleWithFallback(ctx, s.pods)
	if err != nil {
		log.Printf(" ❌ ERROR: %v", err)
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}

	log.Printf(" ✅ SELECTED: %s (score=%.1f)",
		result.SelectedPod.Name, result.TotalScore)
	log.Printf(" Route to: %s", result.SelectedPod.GetAddress())

	// Simulate the pod processing the request (increment queue)
	result.SelectedPod.QueueDepth++

	// In production: EPP tells Envoy to route to this pod by setting
	// the x-gateway-destination-endpoint header in the ext_proc response.
	resp := SchedulingResponse{
		RequestID:    ctx.RequestID,
		SelectedPod:  result.SelectedPod.Name,
		PodAddress:   result.SelectedPod.GetAddress(),
		Score:        result.TotalScore,
		Reason:       result.Reason,
		FilteredFrom: result.FilteredFrom,
		FilteredTo:   result.FilteredTo,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)

	// Simulate request completing after a bit (decrement queue)
	go func() {
		// In real life this would be triggered by the response completing
		result.SelectedPod.QueueDepth--
	}()
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Write([]byte(`{"status":"healthy"}`))
}

func (s *Server) handlePods(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(s.pods)
}

// hashPrompt creates a simple hash of the system prompt for cache matching.
func hashPrompt(req InferenceRequest) string {
	h := ""
	for _, msg := range req.Messages {
		if msg.Role == "system" {
			h = fmt.Sprintf("%x", []byte(msg.Content)[:min(16, len(msg.Content))])
			break
		}
	}
	if h == "" {
		h = "no-system-prompt"
	}
	return h
}

func estimateTokens(req InferenceRequest) int {
	total := 0
	for _, msg := range req.Messages {
		total += len(msg.Content) / 4 // ~4 chars per token
	}
	return total
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
