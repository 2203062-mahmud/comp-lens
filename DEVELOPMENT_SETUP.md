# CompLens — New Device Setup & Development Guide

This guide walks you through setting up **CompLens** from a fresh Git clone on a new Windows, macOS, or Linux machine for local development.

---

## 1. System & Hardware Requirements

| Component | Minimum (Cloud API / Offline AST) | Recommended (With Local Ollama 7B) |
| :--- | :--- | :--- |
| **OS** | Windows 10/11, macOS 13+, or Linux (Ubuntu 22.04+) | Windows 11, macOS (Apple Silicon), or Linux |
| **RAM** | 8 GB | 16 GB+ |
| **GPU / VRAM** | Not required | 6 GB+ VRAM (for fast `qwen2.5-coder:7b` inference) |
| **Disk Space** | 2 GB (dependencies & build caches) | 8 GB+ (includes ~5 GB for `qwen2.5-coder:7b`) |

---

## 2. Required Software & Toolchains

### Option A — Full Containerized Stack (Recommended for Production Parity)
- **Git**
- **Docker Desktop** (or Docker Engine + Docker Compose v2)
- *(Optional for local private AI)* **Ollama** — https://ollama.com/download

### Option B — Native Local Development (Fastest Hot-Reload, No Docker Required)
Install the following toolchains:
1. **Git**
2. **Go `1.27+`** — https://go.dev/dl/
3. **Python `3.12+`** & **`uv`** (fast Python package/venv manager) — https://docs.astral.sh/uv/getting-started/installation/
4. **Node.js `22+`** (includes `npm`) — https://nodejs.org/
5. *(Optional)* **Ollama** — for offline/private AI auditing (`qwen2.5-coder:7b`)
6. *(Optional)* **Google Chrome or Microsoft Edge** — used automatically by the Go backend as a local headless Chromium fallback for **Export PDF** when Docker/Gotenberg isn't running.
7. *(Optional)* **PostgreSQL 16+** — if not running locally, the Go backend automatically falls back to an in-memory store when `GO_ENV=development`.

Verify your toolchains in a terminal:
```bash
git --version
go version        # expected: go1.27.x
uv --version      # expected: uv 0.x+
node --version    # expected: v22+ (or v24/v26)
npm --version
```

---

## 3. Fresh Clone & Environment Setup

### 3.1 Clone the Repository
```bash
git clone https://github.com/2203062-mahmud/comp-lens.git
cd comp-lens
```

### 3.2 Configure Environment Variables
Copy the template `.env.example` to `.env`:

- **Windows (PowerShell):**
  ```powershell
  Copy-Item .env.example .env
  ```
- **macOS / Linux:**
  ```bash
  cp .env.example .env
  ```

For shared or production deployments, replace the placeholder secrets in `.env`:
- `JWT_SECRET`: Any random string (32+ characters).
- `APP_ENCRYPTION_KEY`: Must be **exactly 64 hex characters (32 bytes)** for AES-256-GCM encryption of saved LLM API keys.
  - Generate one quickly with Python:
    ```bash
    python -c "import secrets; print(secrets.token_hex(32))"
    ```

> **Security Note:** `.env` is listed in `.gitignore` and must never be committed.

---

## 4. Running the Project

### Path A: Docker Compose (All 5 Services in One Command)
Starts **PostgreSQL 16**, **Gotenberg v9** (PDF renderer), **FastAPI AI Service**, **Go/Gin API**, and **Vue 3 (Nginx)** together:

```bash
docker compose up --build
```

| Service | URL |
| :--- | :--- |
| **Vue 3 Frontend** | http://localhost:5173 |
| **Go / Gin REST API** | http://localhost:8080/api/v1/health |
| **FastAPI AI & AST Service** | http://localhost:8000/health |
| **PostgreSQL 16** | `localhost:5432` |

To stop containers:
```bash
docker compose down
```

---

### Path B: Native Local Development (Hot-Reload Without Docker)

Open **3 separate terminals** from the repository root (`comp-lens/`):

#### Terminal 1 — Python AI & AST Microservice (`:8000`)
```bash
cd ai-service
uv sync --dev
uv run uvicorn app.main:app --reload --port 8000
```
Verify at: http://127.0.0.1:8000/health (should return `"tree_sitter_ready": true`).

#### Terminal 2 — Go / Gin Core Backend API (`:8080`)
```bash
cd backend
go mod download
go run ./cmd/server
```
- If PostgreSQL is running and reachable via `DATABASE_URL`, Go auto-applies `migrations/000001_init_schema.up.sql` and seeds the 3 built-in WCAG/Vue rule presets.
- If PostgreSQL is **not** running locally and `GO_ENV=development`, Go logs a warning and falls back to an in-memory store so you can develop immediately.
- **Note:** Go does not hot-reload on `.go` file edits; press `Ctrl+C` and re-run `go run ./cmd/server` after editing backend code.

#### Terminal 3 — Vue 3 + Vite Frontend (`:5173`)
```bash
cd frontend
npm ci
npm run dev
```
Open http://localhost:5173 in your browser.

---

## 5. Setting Up AI Providers (Optional — Works Offline Out of the Box)

CompLens supports three analysis modes:

1. **Deterministic Tree-sitter AST Engine (Built-In, 0 Setup):**
   - Always `Active` out of the box with zero API keys or Ollama required.
2. **Local Ollama (Private / Offline AI):**
   - Install Ollama, pull the recommended coding model, and start the daemon:
     ```bash
     ollama pull qwen2.5-coder:7b
     ollama serve
     ```
   - `ai-service` automatically routes `127.0.0.1:11434` when running natively and `host.docker.internal:11434` when running inside Docker.
3. **Remote Cloud API (BYOK — Gemini, OpenAI, DeepSeek, Groq):**
   - Sign in → open **Settings** (`/settings`) → select a provider preset, paste your API key, and click **Verify Key & Model Availability (0 Credits)** (uses free `/v1/models` metadata check — 0 tokens billed) → **Save Configuration**.

---

## 6. Running the Automated Verification Suite

Run these checks before opening a pull request (mirrors `.github/workflows/ci.yml`):

```bash
# 1. Go Backend (vet, unit & integration tests, build)
cd backend
go vet ./...
go test -v ./...
go build ./...

# 2. Python AI & AST Service (lint & pytest)
cd ../ai-service
uv run ruff check .
uv run pytest -v

# 3. Vue 3 Frontend (TypeScript check, Vitest, production build)
cd ../frontend
npm run type-check
npm run test:unit -- --run
npm run build
```

---

## 7. Common Troubleshooting

- **Local Ollama shows `Inactive` in the Engine Selector:**
  Make sure Ollama is running (`ollama serve`) and `qwen2.5-coder:7b` is pulled (`ollama list`), then click **↻ Verify (0 Credits)** in the Workspace or Settings.
- **PDF Export without Docker:**
  When Gotenberg (`localhost:3000`) is offline, the Go exporter automatically falls back to your local Chrome or Edge binary in headless mode. Ensure Google Chrome or Microsoft Edge is installed, or run `docker compose up gotenberg`.
- **Port Already in Use (`5173`, `8000`, `8080`, `5432`):**
  Override ports in `.env` (`FRONTEND_PORT`, `AI_SERVICE_PORT`, `GO_API_PORT`, `POSTGRES_PORT`) and update `VITE_API_BASE_URL` / `CORS_ALLOWED_ORIGINS` accordingly.
- **In-Memory Dev Mode Resets Users on Backend Restart:**
  When running `go run ./cmd/server` without PostgreSQL, user accounts and audits live in memory. Start PostgreSQL (`docker compose up postgres`) for persistent local storage.
