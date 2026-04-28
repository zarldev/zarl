# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What is Zarl

Zarl is a conversational AI assistant with multimodal capabilities: speech-to-text (Whisper/Moonshine via sherpa-onnx), LLM inference (llama.cpp server with a Qwen3.6-35B-A3B dynamic quant), text-to-speech (Kokoro via sherpa-onnx), and face recognition (dlib/go-face). Single Go binary with embedded React frontend. Zarl has a tool-calling system that lets it interact with Home Assistant, search the web, manage memories per person, and run background research tasks autonomously.

## Build & Dev Commands

Uses **Task** (Taskfile.yml) as the build system:

```bash
task setup              # first-time bootstrap (frontend:install + proto)
task proto              # buf lint + buf generate (proto -> Go + TypeScript)
task up                 # docker compose up -d (dolt, qdrant, searxng)
task up:llm             # also brings up llama-server (GPU profile, :8081)
task frontend:dev       # Vite dev server on :5173, proxies RPC to :8080
task frontend:build     # Production frontend build
task build              # Single binary with embedded frontend
task run                # ./zarl with .env loaded (does NOT rebuild)
task test               # Go tests with -race
task clean              # Remove build artifacts
```

Backend rebuilds are manual: edit Go → `task build` → restart `task run`.
There is no hot-reload target for the backend.

**Dev workflow:** `task up` (services), then `task build && task run` in
one terminal and `task frontend:dev` in another.

**Run a single test:** `go test -race -run TestName ./path/to/package/...`

**SQLC regeneration:** `cd repository && sqlc generate` after changing `repository/queries/*.sql` or `migrations/`.

## Architecture

Single binary deployment: Go backend serves ConnectRPC API + embedded React SPA.

### Layers

- **`cmd/zarl/`** - Entry point, wires dependencies, HTTP/2 server with h2c
- **`service/`** - Business logic: LlamaCppClient (primary LLM, via OpenAI-compatible endpoint), OllamaClient (embeddings via nomic-embed-text), Transcriber, KokoroSynthesizer, FaceService, Session, NotificationStore, Tool/Registry
- **`repository/`** - Data access via sqlc-generated code against Dolt (MySQL-compatible on :3307)
- **`transport/grpc/`** - ConnectRPC handlers (ZarlServer, AdminServer, ToolManager)
- **`proto/zarl/v1/`** - Protobuf definitions (source of truth for API types)
- **`frontend/`** - React 19 + Vite + TailwindCSS v4 + ConnectRPC web client

Each layer owns its types. Map between layers at boundaries.

### Code Generation

- **Protobuf:** `buf generate` outputs Go to `transport/grpc/gen/`, TypeScript to `frontend/src/gen/`
- **SQLC:** Queries in `repository/queries/*.sql`, generated Go in `repository/gen/`, config in `repository/sqlc.yaml`

### Key RPC Services

- **ZarlService.Converse** - Server-streaming: accepts audio/text + optional image, streams back transcription + LLM text + TTS audio chunks
- **AdminService** - Unary RPCs for prompt CRUD, person management, voice settings, tool providers, and task management

### Tool System

All tools implement `service.Tool` interface and register in `service.Registry`. Tools are organized by package:

- **`tools/`** - Task management tools (start_task, task_status, schedule_task)
- **`tools/time.go`** - Time tool (always registered, no provider)
- **`tools/homeassistant/`** - Home Assistant control (ha_get_state, ha_call_service, ha_list_entities)
- **`tools/memory/`** - Per-person memory (remember, recall, forget) stored in Qdrant
- **`tools/searxng/`** - Web search via SearXNG
- **`tools/wiki/`** - Semantic search over local Wikipedia in Qdrant
- **`tools/timer/`** - Timer management
- **`tools/mcp/`** - Generic MCP remote tool wrapper (JSON-RPC 2.0 over HTTP)
- **`tools/spotify/`** - Spotify Web API playback control
- **`tools/code/`** - Coder-lane tools (bash + file editing)

Tool providers are configured in the DB (`tool_providers` table) and managed via `transport/grpc/tool_manager.go`.

Tools are dynamically selected per conversation turn via `service.ToolSelector` — the user's latest message is embedded against each tool's description (cached, invalidated on `Registry.Version()` change) and the top-N cosine-ranked tools plus a small always-on core (`current_time`, `gesture`, `render_chart`, `remember`, `recall`) are shipped on the Chat request, shrinking per-turn tool-spec overhead from ~9k tokens to ~2–3k on the current 50+ tool roster. The taskrunner keeps its profile-based whitelist (`taskrunner/profile.go`).

### Background Task Runner

`taskrunner/runner.go` executes autonomous LLM loops in the background:

- Shares the llama-server with the conversation path but runs on a dedicated `*openai.Client` + `*http.Client` so the two request streams don't serialize in Go. Concurrency at the server layer is provided by llama.cpp's `-np 2` (two parallel slots with continuous batching).
- Iterates up to `max_iterations` (default 20), calling tools and accumulating findings
- `start_task` and `schedule_task` are excluded from the runner's tool set to prevent recursive spawning
- `ConversationLock` yields to real-time conversation when active
- Findings are embedded and stored in Qdrant (`task_findings` collection)
- Per-iteration notifications are pushed to the frontend via `NotificationStore`
- `taskrunner/scheduler.go` handles cron-based recurring tasks via `robfig/cron/v3`

#### Task Profiles

`taskrunner/profile.go` + `builtin_profiles.go` + `profile_registry.go` define named execution profiles (`default`, `researcher`, `coder`). Each `Profile` is a code-defined skeleton with a tool whitelist (by `service.ToolName`), a provider whitelist (opts into every tool under a provider — useful for MCP servers that rename tools), a model override, a prompt prefix, and `MaxIterations`. DB-backed `TaskProfileOverride` rows (migration `010_task_profiles.sql`, extended by `013_profile_tool_names.sql` and `014_profiles.sql`) are merged in at runtime to produce a `ResolvedProfile`. Profiles are how the taskrunner gets a different "personality" (smaller toolset, different prompt) without forking the runner.

### Sensor System

`sensor/` runs periodic observers that push broadcast notifications onto the session bus when their observed value changes, giving the assistant ambient awareness (weather, Home Assistant state, time-of-day, MCP notification streams) without the user having to ask.

- `Sensor` interface: `Key()`, `Interval()`, `Poll(ctx) (Observation, error)` — returns `ErrNoChange` when unchanged so the runner suppresses spammy re-reports
- `Runner` owns one goroutine per sensor, dispatching changed observations to `Handler`s (keep handlers fast — push to a bus, don't block on IO)
- Intervals under 100ms are clamped to protect against misconfigured sensors burning CPU
- Concrete sensors: `hass_state.go` (Home Assistant entities), `mcp_notification.go` (MCP server pushes), `timeofday.go`, `fromtool.go` (wraps a tool call as a sensor), `reactive.go`
- Sensor *proposals* (the LLM asking for a new sensor to be installed) flow through `repository/sensor_proposal.go` and `taskrunner/propose_sensor.go`; migrations `011_sensor_proposals.sql` and `012_sensor_proposal_kind.sql` back the proposal table

### Environment Variables

Defaults below match `cmd/zarl/config.go`. `.env.example` is the canonical reference; `docs/running.md` has the full table.

`PORT` (8080), `CHAT_URL` (**required**, OpenAI-compatible /v1 endpoint — no default), `CHAT_MODEL` (qwen3.6-35b-a3b), `TASK_CHAT_URL` (defaults to CHAT_URL — set to a distinct endpoint only when you want the taskrunner on a separate llama-server), `TASK_CHAT_MODEL` (defaults to CHAT_MODEL), `EMBED_URL` (http://localhost:11434/v1, embeddings only — OpenAI-compatible /v1), `EMBED_MODEL` (nomic-embed-text), `MODELS_DIR` (./deploy/models — single root for STT/TTS/dlib/GGUF; subpaths fixed), `DOLT_DSN` (root:@tcp(localhost:3307)/zarl?parseTime=true)

### Database

Dolt SQL server via docker-compose. Migrations in `migrations/`. Key tables: `prompts` (system prompt management with active flag), `persons` (face embeddings as JSON, 128-dim vectors, Euclidean distance threshold 0.6), `tool_providers` (provider config), `tool_calls` (execution log), `tasks` (background task state and scheduling), `settings` (key-value pairs for persisted runtime config like voice settings).

### External Services (docker-compose)

- **Dolt** (:3307) - MySQL-compatible database
- **Qdrant** (:6333) - Vector database for memory, wiki search, and task findings
- **SearXNG** (:8888) - Meta search engine for web_search tool

### Frontend

React 19 SPA with dual-panel UI (user camera + AI talking head). Voice activity detection via @ricky0123/vad-web. ConnectRPC web client for API calls. Client-side routing (/ for chat, /admin for admin panel). The talking head uses Three.js with a GLB model.
