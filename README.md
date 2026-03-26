# Mini-Scheduler

**An LLM inference scheduler that mirrors [llm-d](https://github.com/llm-d)'s EPP (Endpoint Picker Plugin) architecture.**

> Discover → Filter → Score → Select

Imagine you send a question to an AI chatbot. Behind the scenes, there are multiple GPU servers ("pods") that can answer you. **Which one should handle YOUR request?** That's what this scheduler decides — in milliseconds.

---

## Interactive Explainer

This repo includes a fully interactive visual explanation at **[`docs/how-it-works.html`](docs/how-it-works.html)** — open it in your browser to see:

- Animated architecture diagrams
- Step-by-step pipeline visualization with pod chips being filtered and scored
- Syntax-highlighted code deep-dives for every file
- A **live simulation** button that replays the 4-phase scheduling cycle in real time
- Import-chain cards showing exactly how every file connects

To view it locally:

```bash
cd docs && python3 -m http.server 8765
# Open http://localhost:8765/how-it-works.html
```

---

## The Big Picture

| Step | What Happens |
|------|-------------|
| **1. You send a request** | `POST /schedule` with an OpenAI-format JSON body |
| **2. Server receives it** | Parses JSON, identifies the model, hashes the prompt |
| **3. Filters eliminate bad pods** | Unhealthy? Gone. Wrong role? Gone. Queue too long? Gone. |
| **4. Scorers rank survivors** | Cache hits get bonus points, busy queues get penalties |
| **5. Highest score wins** | Your request is routed to the best pod |

---

## Project Structure

```
mini-scheduler/
├── cmd/
│   └── main.go                  ← entry point: creates pods, configures plugins, starts server
├── pkg/
│   ├── types/
│   │   └── types.go             ← data structures (Pod, SchedulingContext, SchedulingResult)
│   ├── plugins/
│   │   ├── interfaces.go        ← contracts: Filter & Scorer interfaces
│   │   ├── filters/
│   │   │   ├── ready_filter.go  ← is the pod healthy?
│   │   │   ├── by_role.go       ← prefill vs decode role
│   │   │   └── max_queue.go     ← queue too long? reject
│   │   └── scorers/
│   │       ├── prefix_cache.go  ← cache hit = big bonus (+100)
│   │       ├── load_aware.go    ← penalize busy pods (-10/queued req)
│   │       └── kv_capacity.go   ← penalize full GPU memory
│   ├── scheduling/
│   │   └── scheduler.go         ← THE BRAIN: orchestrates Filter → Score → Select
│   └── server/
│       └── server.go            ← HTTP API (/schedule, /health, /pods)
├── test/
│   └── scheduler_test.go        ← 7 test cases
├── docs/
│   └── how-it-works.html        ← interactive visual explainer
└── go.mod
```

---

## Architecture

```
                    ┌──────────────┐
                    │   main.go    │  ← entry point
                    └──────┬───────┘
                           │ creates & wires
                    ┌──────▼───────┐
                    │    Server    │  ← HTTP API (pkg/server)
                    └──────┬───────┘
                           │ calls on each request
                    ┌──────▼───────┐
                    │  Scheduler   │  ← the brain (pkg/scheduling)
                    └──────┬───────┘
                           │ runs plugins
                ┌──────────┴──────────┐
          ┌─────▼─────┐        ┌──────▼─────┐
          │  Filters   │        │  Scorers   │
          │ ready      │        │ prefix     │
          │ by_role    │        │ load_aware │
          │ max_queue  │        │ kv_capacity│
          └─────┬──────┘        └──────┬─────┘
                │    implement         │
          ┌─────▼──────────────────────▼─────┐
          │  interfaces.go  +  types.go      │
          │  (Filter/Scorer)   (Pod/Context) │
          └──────────────────────────────────┘
```

---

## The 4-Phase Pipeline

### Phase 1: Discover

Find all available pods. In production, Kubernetes informers watch the InferencePool. Here we simulate 5 vLLM pods:

| Pod | Queue | Cache Hit | KV Usage | Role | Ready |
|-----|-------|-----------|----------|------|-------|
| vllm-decode-0 | 2 | 92% | 65% | decode | Yes |
| vllm-decode-1 | 8 | 10% | 45% | decode | Yes |
| vllm-decode-2 | 0 | 55% | 30% | decode | Yes |
| vllm-prefill-0 | 1 | 80% | 70% | prefill | Yes |
| vllm-decode-3 | 15 | 95% | 92% | decode | **No** |

### Phase 2: Filter

Three filters run in sequence, each narrowing the candidate list:

1. **ReadyFilter** — removes `vllm-decode-3` (not healthy) → 5 → 4 pods
2. **ByRoleFilter("decode")** — removes `vllm-prefill-0` (wrong role) → 4 → 3 pods
3. **MaxQueueFilter(12)** — all remaining queues ≤ 12 → 3 → 3 pods

### Phase 3: Score

Three scorers run on every surviving pod. Scores are summed:

| Pod | Prefix Cache | Load Aware | KV Capacity | **Total** |
|-----|-------------|------------|-------------|-----------|
| vllm-decode-0 | +46.0 | -20.0 | 0.0 | **26.0** |
| vllm-decode-1 | +5.0 | -80.0 | 0.0 | **-75.0** |
| vllm-decode-2 | +27.5 | 0.0 | 0.0 | **27.5** |

### Phase 4: Select

**Winner: `vllm-decode-2`** with score 27.5 — empty queue (no load penalty) and decent cache hit rate.

---

## How Files Connect

| From | To | How |
|------|----|-----|
| `cmd/main.go` | `pkg/server` | `srv := server.NewServer(sched, pods)` then `srv.Start(9002)` |
| `cmd/main.go` | `pkg/scheduling` | `sched := scheduling.NewScheduler(filterChain, scorerChain)` |
| `pkg/server` | `pkg/scheduling` | On each POST: `s.scheduler.ScheduleWithFallback(ctx, s.pods)` |
| `pkg/scheduling` | `pkg/plugins` | Loops through `[]Filter` and `[]Scorer` interfaces |
| `filters/*.go` | `plugins.Filter` | Each implements `Name()` + `Filter()` with compile-time check |
| `scorers/*.go` | `plugins.Scorer` | Each implements `Name()` + `Score()` with compile-time check |
| **Everything** | `pkg/types` | Shared data: `Pod`, `SchedulingContext`, `SchedulingResult` |

---

## Quick Start

```bash
# Build
go build -o mini-scheduler ./cmd/
echo "Build successful!"

# Run tests
go test -v ./...

# Race detector
go test -race ./...

# Start the server
./mini-scheduler
```

Then in another terminal:

```bash
# Health check
curl -s http://localhost:9002/health | jq .

# List pods
curl -s http://localhost:9002/pods | jq .

# Schedule a request
curl -s -X POST http://localhost:9002/schedule \
  -H "Content-Type: application/json" \
  -d '{
    "model": "llama-70b",
    "messages": [
      {"role": "system", "content": "You are a helpful coding assistant."},
      {"role": "user", "content": "What is Kubernetes?"}
    ],
    "max_tokens": 100
  }' | jq .
```

---

## Scorer Logic Summary

| Scorer | Formula | Why It Matters |
|--------|---------|---------------|
| **PrefixCacheScorer** | +100 for exact cache hit, else `hitRate × 50` | 88% faster TTFT when prefix is already in GPU memory |
| **LoadAwareScorer** | `-weight × queueDepth` (default weight=10) | Every queued request adds ~100ms to your wait time |
| **KVCapacityScorer** | 0 if <70%, gentle ramp 70-90%, -100 if >90% | Above 90% the pod evicts cached prefixes → cache misses |

---

## Built By

**Madhu Goutham Reddy Ambati**
