# ModelLens · 镜测

[简体中文](./README.md) | **English**

**ModelLens** is a single-binary, local-first web tool for auditing and benchmarking LLM API providers and relay channels. It brings together **streaming speed benchmarking & fake-streaming detection**, **model authenticity fingerprinting powered by Dubias**, and **2D animated SVG / 3D interactive Canvas drawing evaluations** — while keeping all API keys and audit records strictly isolated on your local machine.

## Screenshots

| Home | Audit report |
| :---: | :---: |
| ![Audit settings and relay rankings](docs/screenshots/home.png) | ![Latency, model fingerprints, and health checks](docs/screenshots/report.png) |
| Choose a relay and model, then compare the latest run for each relay. | Review first-token latency, throughput, fingerprint matches, and drawing results. |
| **Advanced tests** | **Schedules** |
| ![Four optional tests and run history](docs/screenshots/advanced.png) | ![Entry point for creating a schedule](docs/screenshots/schedules.png) |
| Check tokenization, long-context reasoning, instruction following, and multi-turn edits. | Schedule recurring checks to track changes in latency and model matches. |

---

## Key Features

### 1. Multi-Protocol Channel Management & Smart Paste
- **Native 3-Protocol Direct Client**: Supports `OpenAI Chat Completions` (`/v1/chat/completions`), `OpenAI Responses` (`/v1/responses`), and `Anthropic Messages` (`/v1/messages`, with switchable `x-api-key` and `Bearer` authentication).
- **Smart Paste Credential Extraction**: Paste forum snippets, `.env` blocks, `curl` commands, or JSON configs to automatically extract the Base URL, API Key (including automatic decoding of Base64-encoded keys), inferred API protocol, and suggested provider name.
- **Connectivity Toolbox**: Built-in automatic protocol probing across all three endpoints, one-click model list fetching, batch model liveness & latency testing, plus custom HTTP headers (`customHeaders`) and custom endpoint paths (`modelsPath`, `chatPath`).

### 2. Streaming Speed Benchmark & Fake-Streaming Detection
- **Granular Timing Breakdown**: Separately tracks text Time-to-First-Token (`TTFT Text`), reasoning/thinking Time-to-First-Token (`TTFT Think`), thinking duration, output duration, total duration, and effective output throughput (`TPS`), supporting 1–5 sampling rounds averaged automatically.
- **16-Bin Cadence Sparkline & Anomaly Detection**: Maps SSE chunk arrival timestamps into a 16-bin cadence bar chart and detects buffered burst dumps, abnormally long inter-chunk silent gaps, and sparse-chunk fake-streaming patterns.

### 3. Model Authenticity Fingerprinting (Powered by Dubias)
- **Dubias Reference Bank Integration**: Powered by [`github.com/Ikaleio/dubias/sdk/go`](https://github.com/Ikaleio/dubias). The reference bank warms up asynchronously on startup (cached locally at `lmfpd-data.bin`) and can be re-synced on demand from the Settings page.
- **Target model**: The home page matches gateway IDs against the reference bank, accounting for nested routes, dates, and reasoning effort suffixes. Select a card or search the full bank to override a match. Unknown IDs require a choice. Selecting “Other / unlisted” skips model-specific and fingerprint checks without disabling speed tests.
- **Multi-Round Multilingual Random-Number Challenges**: Runs 1–3 parallel multilingual random-number challenges with live streaming progress and automatic early-stop truncation once target counts are reached, producing candidate model/family probability rankings, declared/expected model match percentages, and authenticity verdicts (consistent, suspected route substitution, or partial sample ranking).
- **Tokenizer Sanity Check & Reasoning Effort Controls**: Optional lightweight Tokenizer `prompt_tokens` sanity check; supports 6 reasoning effort levels (`default / off / low / medium / high / xhigh`) plus low-effort protection during fingerprint sampling (`fpForceLow`) to avoid burning excessive reasoning tokens.

### 4. 2D Animated SVG & 3D Interactive Drawing Benchmarks
- **Dual Prompt Modes**:
  - **Classic Mode**: The classic *"Pelican riding a bicycle"* benchmark.
  - **Combinatorial Random Prompt Pool**: Randomly combines **24 subjects × 18 actions × 18 scenes = 7,776 unique scenes** to prevent relay caching and memorization.
- **SVG Sanitization & Sandboxed Rendering**: 2D SVG outputs are automatically sanitized to strip `<script>`, `<foreignObject>`, inline event handlers, and external URLs while normalizing `viewBox` and counting vector nodes; 3D mode generates a self-contained HTML5 Canvas / inline CSS 3D scene with smooth auto-rotation and 360° mouse-drag orbit.
- **Two-Phase Async Execution & Independent Retry**: Core speed and fingerprint results render immediately upon completion while 2D/3D drawings finish asynchronously in the background and patch the saved report; individual 2D or 3D retries, lower-effort retries, and prompt rerolls are supported directly from the report page.

### 5. Real-Time SSE Pipeline, Side-by-Side Comparison & Local Tooling

- **Scheduled audits (v0.6.7)**: At `/schedules`, combine providers and models, preview the next three runs in server local time, and choose an interval, daily times or five-field cron. Targets run sequentially. Editing preserves history. Configure fingerprint, health, tool and advanced checks; cutoff and audio only run for GPT 6.3 Astra.
- **Alerts**: Count consecutive problems per target and send notifications via webhook, Feishu, Telegram or Bark. Test delivery before saving. Keep the data directory and backups private: the local database contains notification credentials.
- **GPT 6.3 Astra only**: Selecting this target enables two optional checks. The offline timeline samples four dated facts and one abstention question. It estimates knowledge coverage, not a training date or proof of browsing. The audio check (v0.6.5) sends a randomized five-second WAV via Chat Completions or Responses (skipped on Anthropic). Replay the original clip in the report to check the note count in each of three groups, the pitch contour, and which group has longer notes.
- **Interactive test guide**: Open 原理 (`/principles`) to explore all 13 tests step by step. Switch between flat illustrations and a 2.5D isometric workshop, and compare normal and anomalous examples.
- **Real-Time SSE Streaming**: Streams live progress and incremental updates (`stage`, `sample`, `pelican`, `core_ready`, `pelican_update`, `completed`, `error`, `cancelled`) to the browser.
- **Audit history (v0.6.6)**: Search, filter, sort and customize columns for the latest 200 records at `/records`. Select runs to compare (including multiple runs on one channel), delete or export as CSV / JSON. Selections persist across filters. With no selection, exports include all filtered rows.
- **Full Multi-View SPA**: Includes the Audit Console (`/`), Multi-Record Comparison (`/compare`), Audit History (`/records`), Detailed Report (`/records/:id`), Provider Management (`/providers`), and Settings (`/settings`).
- **Zero-CGO Local Persistence**: Uses pure-Go SQLite (`modernc.org/sqlite` in WAL mode) to persist channels, audit records, and preferences, with one-click database backup.
- **Secret-Redacted Log Drawer & Download**: In-memory ring buffer (last 1,000 entries) plus daily rotating JSONL log files (14-day retention), automatically redacting API keys and Bearer tokens, with level/category/keyword search and one-click log download.
- **Local Proxy**: Supports `auto`, `on`, `custom` (explicit URL), and `off` (direct). Detection checks proxy environment variables and common local ports, excluding the Mihomo controller port `9090`. Local addresses bypass the proxy.
- **UI Appearance Customization**: Supports `light / dark / warm` themes, `clean / dots / paper` background textures, `compact / comfortable / spacious` density modes, and `90% / 100% / 110%` UI scaling.

---

## Tech Stack & Architecture

| Layer | Technology | Notes |
| --- | --- | --- |
| **Backend** | Go + `net/http` | Standard-library HTTP routing and SSE streaming, minimal dependencies |
| **Asset Embedding** | `//go:embed all:web/dist` | Bundles the compiled frontend into a single standalone binary |
| **Local Database** | `modernc.org/sqlite` | Pure-Go SQLite driver (WAL mode), cross-compiles without CGO |
| **Fingerprinting** | `github.com/Ikaleio/dubias/sdk/go` | Official Dubias Go SDK with local cache & on-demand sync |
| **Frontend** | React 19 + TypeScript + Vite 6 | Client-side routing, live `EventSource` updates, CSS-variable theming |

```text
Browser (React 19 SPA)
  │  HTTP REST + Server-Sent Events (/api/audits/{id}/events)
  ▼
Go Single Binary (net/http + go:embed web/dist)
  ├── Runner ──► Phase 1 (Core): Speed Probe + Dubias Fingerprint ──► SSE core_ready
  │          └── Phase 2 (Async): 2D SVG & 3D HTML Draw Probes   ──► SSE pelican_update
  ├── Provider Client (OpenAI / Responses / Anthropic + Auto Local Proxy)
  ├── Store (modernc.org/sqlite WAL ──► ModelLens-Data/modellens.db)
  └── Logger (Secret-redacted ring buffer + daily JSONL ──► ModelLens-Data/logs/)
```

---

## Quick Start

### Prerequisites
- **Go** (see [`go.mod`](./go.mod); latest stable Go release recommended)
- **Node.js** (Node.js 18+ and npm recommended)

### 1. Build the Frontend Assets

> **Important**: [`main.go`](./main.go) embeds the frontend via `//go:embed all:web/dist`. You **must build `web/dist` first** before running `go build` or `go run .`.

```bash
cd web
npm install
npm run build
cd ..
```

### 2. Build and Run

```bash
# Optional (China mainland mirror for faster Go module downloads):
# macOS / Linux:
#   export GOPROXY=https://goproxy.cn,direct
# Windows PowerShell:
#   $env:GOPROXY="https://goproxy.cn,direct"

# Option 1: Run directly
go run .

# Option 2: Compile a single binary
go build -o modellens .
./modellens
# On Windows, build as modellens.exe and run .\modellens.exe
```

Then open your browser at:

```text
http://127.0.0.1:8080
```

---

## CLI Flags & Development Mode

### CLI Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-addr` | `127.0.0.1:8080` | HTTP listen address and port |
| `-data-dir` | `~/Documents` (auto-isolated) | Root data directory; ModelLens automatically isolates data inside `ModelLens-Data/` |
| `-base-path` | Empty | Public prefix such as `/modellens`, or `MODELLENS_BASE_PATH` |
| `-auth-user` | Empty | Username, or `MODELLENS_AUTH_USER` |
| `-auth-pass` | Empty | Password; prefer `MODELLENS_AUTH_PASS` to avoid exposing it in process arguments |

Login requires **both** credentials to be nonempty. For public deployments set both in a restricted environment file and keep the listener on loopback. An HTTPS reverse proxy can use `location /modellens/` with `proxy_pass http://127.0.0.1:8080/;`. Overwrite `Host`, `X-Real-IP`, and `X-Forwarded-Proto` and disable `proxy_buffering` for SSE. Public `/api/health` returns only `{"ok":true}` when login is enabled.

Sessions last seven days, or 30 days with “Remember this device”. Unless you supply `MODELLENS_AUTH_SECRET`, the signing secret persists in `ModelLens-Data/.auth_secret`. Changing credentials or the secret and restarting invalidates old sessions. Login does not encrypt SQLite; restrict access to the data directory.

**Optional two-factor authentication (TOTP):** With password login enabled, open Settings → Two-factor authentication, scan the locally generated QR code with an authenticator, and enter its six-digit code. Save the eight single-use recovery codes offline; they appear only once. Regeneration requires your password and a fresh authenticator code. Disabling also accepts a recovery code in place of the authenticator code. Enabling or disabling signs out other devices.

**Emergency reset over SSH:** Stop the service, delete `ModelLens-Data/.totp.json`, then restart. Alternatively, start once with `-totp-reset` or `MODELLENS_TOTP_RESET=1`, remove the option immediately, then sign in and enroll again. Password login stays enabled. The signing secret protects the stored TOTP key; disable TOTP before changing `MODELLENS_AUTH_SECRET` or replacing `.auth_secret`.

Example:

```bash
./modellens -addr 127.0.0.1:9090 -data-dir /path/to/workspace
```

### Hot-Reload Development Mode

1. **Start the Go backend** on `:8080` (ensure `web/dist` has been built at least once):
   ```bash
   go run . -addr 127.0.0.1:8080
   ```
2. **Start the Vite dev server** on `:5173` (automatically proxies `/api` to `http://127.0.0.1:8080`):
   ```bash
   cd web
   npm run dev
   ```
3. Visit `http://localhost:5173` for instant frontend HMR backed by the live Go API & SSE server.

---

## Project Structure

```text
.
├── main.go                     # Entry point, CLI flags, embedded static FS, and server bootstrap
├── go.mod / go.sum             # Go module dependencies
├── internal/
│   ├── api/                    # HTTP routes, REST handlers, SSE streaming, and SPA fallback serving
│   ├── config/                 # Data directory isolation guardrails (ModelLens-Data/) & default paths
│   ├── logger/                 # Structured logger, API key/Bearer redaction, 14-day daily rotation
│   ├── probe/                  # Speed/cadence analysis, Dubias fingerprinting, 2D/3D drawing & SVG sanitizer
│   ├── provider/               # OpenAI / Responses / Anthropic clients, protocol probing, local proxy scanner
│   ├── runner/                 # Two-phase concurrent audit orchestrator & SSE event broadcaster
│   └── store/                  # Pure-Go SQLite schema migrations, CRUD operations, and DB backup
└── web/
    ├── index.html
    ├── package.json
    ├── vite.config.ts          # Vite build config and /api dev proxy
    └── src/
        ├── App.tsx             # Top-level state, client routing, and SSE lifecycle handling
        ├── types.ts            # Shared TypeScript models and protocol/effort constants
        ├── api/                # Typed frontend HTTP API client
        ├── components/         # Header, SupplierModal, LogDrawer, LightboxModal, DrawingWaitStage, etc.
        ├── styles/             # Theme, texture, density, and scale CSS variable system
        ├── utils/              # Smart paste parser (with Base64 decoding), scoring, and formatters
        └── views/              # Home, Compare, History, Report, Channels, and Settings views
```

---

## API Overview

All backend endpoints are served under the `/api` prefix:

### Channels & Connectivity Probing
- `GET /api/channels` · `POST /api/channels` · `PUT /api/channels/{id}` · `DELETE /api/channels/{id}` — Manage API channels
- `POST /api/channels/detect-protocol` — Probe OpenAI / Responses / Anthropic protocol compatibility
- `POST /api/channels/fetch-models` — Fetch available model IDs from the channel's `/models` endpoint
- `POST /api/channels/test-models` — Batch-test selected models for liveness and latency

### Real-Time Audits (SSE)
- `POST /api/audits` — Start an audit run and return `runId`
- `GET /api/audits/{id}/events` — Subscribe to live SSE events (`stage`, `sample`, `pelican`, `core_ready`, `pelican_update`, `completed`, `error`, `cancelled`)
- `POST /api/audits/{id}/cancel` — Cancel an active audit run

### Records & Drawing Retries
- `GET /api/records` · `GET /api/records/{id}` — List recent summaries (up to 200, without drawings or audio) or fetch a full report
- `POST /api/records/batch-delete` — Delete records by `{"ids":["rec_1","rec_2"]}` and return the actual `deleted` count
- `POST /api/records/{id}/retry-pelican` — Retry 2D or 3D drawing independently (supports effort override and prompt reroll)
- `DELETE /api/records/{id}` · `DELETE /api/records` — Delete a single record or clear all records

### Settings, Fingerprint Bank, Logs & Utilities
- `GET /api/health` — Health check, DB stats, and Dubias library status
- `GET /api/settings` · `PUT /api/settings` — Read/update UI preferences, proxy settings, and backup directory
- `POST /api/settings/detect-proxy` — Re-scan environment variables and common local proxy ports
- `POST /api/settings/backup` — Checkpoint SQLite WAL and export a timestamped `.db` backup
- `GET /api/fingerprint/models` · `POST /api/fingerprint/sync` — List Dubias reference models / force-sync the reference bank
- `GET /api/logs` · `GET /api/logs/download` · `DELETE /api/logs` — Query, download today's JSONL log file, or clear logs
- `GET /api/draw/pool` — Retrieve the combinatorial drawing prompt pool (subjects / actions / scenes)

---

## Local Data Isolation & Privacy

- **Local-First Storage**: All API keys, provider configurations, audit records, and UI preferences are stored exclusively in a local isolated directory, defaulting to `~/Documents/ModelLens-Data` (falling back to the user home directory or current working directory if `Documents` does not exist).
- **Isolated Directory Layout**:
  - `modellens.db` — Primary SQLite database (WAL mode)
  - `lmfpd-data.bin` — Cached Dubias fingerprint reference bank
  - `logs/modellens-YYYY-MM-DD.log` — Daily rotating JSONL logs (automatically pruned after 14 days)
- **Path Safety Guardrails**: Both `-data-dir` and backup paths must be absolute user-level paths without `..` traversal segments or forbidden system directories, and are automatically isolated under a dedicated `ModelLens-Data/` subdirectory so your original folders stay clean.
- **Automatic Credential Redaction**: Logs written to the in-memory ring buffer and daily JSONL files automatically mask API keys (`sk-*`, `sk-ant-*`, `sk-proj-*`, `AIza*`, `xai-*`, `gsk_*`, `cr_*`) and `Bearer` tokens.
- **Network Transparency**: Aside from direct requests to the LLM API channels you configure and optional reference-bank syncs from official Dubias sources (`lm.ikale.io / jsdmirror`), ModelLens never uploads your API keys or audit data to any telemetry or third-party server.
