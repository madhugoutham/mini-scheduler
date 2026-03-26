package main

import (
	"fmt"
	"log"

	"github.com/madhugoutham/mini-scheduler/pkg/plugins"
	"github.com/madhugoutham/mini-scheduler/pkg/plugins/filters"
	"github.com/madhugoutham/mini-scheduler/pkg/plugins/scorers"
	"github.com/madhugoutham/mini-scheduler/pkg/scheduling"
	"github.com/madhugoutham/mini-scheduler/pkg/server"
	"github.com/madhugoutham/mini-scheduler/pkg/types"
)

func main() {
	fmt.Println("╔══════════════════════════════════════════════╗")
	fmt.Println("║ Mini Inference Scheduler (EPP)               ║")
	fmt.Println("║ Mirrors llm-d-inference-scheduler            ║")
	fmt.Println("║ Built by: Madhu Goutham Reddy Ambati         ║")
	fmt.Println("╚══════════════════════════════════════════════╝")

	// ═══ PHASE 1: DISCOVER PODS ═══
	// In production, this comes from Kubernetes informers watching InferencePool.
	// Here we simulate 5 vLLM pods with realistic metrics.
	pods := []*types.Pod{
		{
			Name: "vllm-decode-0", IP: "10.244.1.10", Port: 8000,
			QueueDepth: 2, CacheHitRate: 0.92, KVCacheUsage: 0.65,
			Role: "decode", ModelName: "llama-70b", IsReady: true,
			Labels: map[string]string{"llm-d.ai/role": "decode"},
		},
		{
			Name: "vllm-decode-1", IP: "10.244.1.11", Port: 8000,
			QueueDepth: 8, CacheHitRate: 0.10, KVCacheUsage: 0.45,
			Role: "decode", ModelName: "llama-70b", IsReady: true,
			Labels: map[string]string{"llm-d.ai/role": "decode"},
		},
		{
			Name: "vllm-decode-2", IP: "10.244.1.12", Port: 8000,
			QueueDepth: 0, CacheHitRate: 0.55, KVCacheUsage: 0.30,
			Role: "decode", ModelName: "llama-70b", IsReady: true,
			Labels: map[string]string{"llm-d.ai/role": "decode"},
		},
		{
			Name: "vllm-prefill-0", IP: "10.244.2.20", Port: 8000,
			QueueDepth: 1, CacheHitRate: 0.80, KVCacheUsage: 0.70,
			Role: "prefill", ModelName: "llama-70b", IsReady: true,
			Labels: map[string]string{"llm-d.ai/role": "prefill"},
		},
		{
			Name: "vllm-decode-3", IP: "10.244.1.13", Port: 8000,
			QueueDepth: 15, CacheHitRate: 0.95, KVCacheUsage: 0.92,
			Role: "decode", ModelName: "llama-70b", IsReady: false, // NOT READY!
			Labels: map[string]string{"llm-d.ai/role": "decode"},
		},
	}

	// ═══ CONFIGURE PLUGINS ═══
	// This mirrors the EndpointPickerConfig YAML in llm-d.
	filterChain := []plugins.Filter{
		filters.NewReadyFilter(),          // Remove unhealthy pods
		filters.NewByRoleFilter("decode"), // Keep only decode pods
		filters.NewMaxQueueFilter(12),     // Remove severely overloaded pods
	}

	prefixScorer := scorers.NewPrefixCacheScorer(100.0)
	scorerChain := []plugins.Scorer{
		prefixScorer,                       // +100 for cache hit
		scorers.NewLoadAwareScorer(10.0),   // -10 per queued request
		scorers.NewKVCapacityScorer(50.0),  // Penalty for full KV cache
	}

	// ═══ CREATE SCHEDULER ═══
	sched := scheduling.NewScheduler(filterChain, scorerChain)

	// ═══ START SERVER ═══
	srv := server.NewServer(sched, pods)
	log.Fatal(srv.Start(9002))
}
