# CompLens — Intelligent UI Component Analysis & Code Review Assistant

AI-powered **WCAG 2.1 AA accessibility**, **Vue 3 / TypeScript / SCSS best-practice**, and **Vitest / Jest unit-test** auditing workspace built on a polyglot microservices architecture (**Vue 3 + Go/Gin + Python/FastAPI + PostgreSQL 16 + Gotenberg v9**).

---

## Key Capabilities

1. **Hybrid Static AST + AI Reasoning Pipeline**
   - Splits Vue Single File Components (`.vue`) into `<template>`, `<script>`, and `<style>` blocks with exact 1-based line offsets.
   - Extracts deterministic Intermediate Representations (IR) via **Tree-sitter** (`tree-sitter-html`, `tree-sitter-typescript`, `tree-sitter-css`).
   - Computes **exact WCAG 2.1 relative luminance contrast ratios** $(L_1 + 0.05) / (L_2 + 0.05)$ deterministically in Python so color math is never hallucinated.
2. **Dual-Mode LLM Support + Instant Offline AST Engine**
   - **Remote API (BYOK):** Google Gemini, OpenAI, DeepSeek, Groq, or any OpenAI-compatible `/v1` endpoint. API keys are encrypted at rest in Go using **AES-256-GCM** (`crypto/aes` + `crypto/cipher`) and never returned in plaintext (`sk-...9a4f` masked hints only).
   - **Local Ollama / Private Runners:** Connects to `http://host.docker.internal:11434/v1` (or `http://localhost:11434/v1`) with one-click **"Test Connection & Discover Models"** via `GET /api/tags` and **PydanticAI v2** automatic schema validation retries (`retries=2`).
   - **Deterministic Offline AST Engine:** Built-in zero-network mode for instant static WCAG + Vue/TS audits and test scaffolding out of the box.
3. **Educational Developer Explanations & Runnable Test Suites**
   - Every flagged line includes a **Plain-Language Rationale** explaining real-world impact on screen readers, keyboard navigation, or Vue reactivity.
   - Generates ready-to-run **Vitest** or **Jest** (`@vue/test-utils`) `.spec.ts` files from extracted props, emitted events, and conditional branches.
4. **Live SSE Progress, Compliance Exports & Trend Analytics**
   - Goroutine job runner broadcasts live pipeline stages (`PENDING` → `PARSING` → `WCAG_AUDIT` → `TEST_GEN` → `COMPLETED`) over **Server-Sent Events (SSE)**.
   - One-click **A4 HTML** and **Gotenberg v9 PDF** report exports, plus a personal **Audit History & Trend Dashboard**.

---

## Repository Structure

```text
comp-lens/
├── docker-compose.yml              # Orchestrates postgres, gotenberg, ai-service, go-api, frontend
├── .env.example                    # Environment configuration template
├── .github/workflows/ci.yml        # Automated CI for Go, Python (uv/ruff/pytest), and Vue (vue-tsc/vitest)
├── backend/                        # Go 1.27 + Gin Core API Gateway
│   ├── cmd/server/main.go          # HTTP server, DB bootstrap & graceful shutdown
│   ├── migrations/                 # PostgreSQL 16 schema migrations
│   └── internal/
│       ├── config/                 # Environment loader
│       ├── crypto/                 # AES-256-GCM key vault & key masking
│       ├── database/               # pgx/v5 PostgreSQL store + in-memory store & rule presets
│       ├── middleware/             # JWT auth, CORS, token-bucket rate limiter
│       ├── handlers/               # Auth, LLM vault, Rule profiles, Audits, SSE, Exports, Analytics
│       ├── services/               # FastAPI HTTP client, Goroutine runner + SSE hub, HTML/PDF exporter
│       └── templates/report.html   # Print-ready A4 compliance report template
├── ai-service/                     # Python 3.12 + FastAPI + Tree-sitter + PydanticAI v2
│   ├── app/
│   │   ├── main.py                 # Internal FastAPI endpoints (/health, /internal/parse, /internal/analyze)
│   │   ├── schemas/audit.py        # Strict Pydantic v2 IR & audit schemas
│   │   ├── parsers/                # SFC splitter, template_ast, ts_ast, scss_ast + WCAG contrast math
│   │   └── llm/                    # OpenAI-compat / Ollama provider, prompts, PydanticAI pipeline
│   └── tests/                      # Pytest suite for parsers, contrast math & PydanticAI pipeline
├── frontend/                       # Vue 3 + TypeScript + Pinia + Vue Router + CodeMirror 6 + SCSS
│   └── src/
│       ├── api/                    # Typed REST, SSE EventSource & file export client
│       ├── stores/                 # authStore, auditStore, llmSettingsStore, ruleStore
│       ├── components/             # CodeEditor, ScoreGauge, IssueCard, ExportMenu, LiveProgressBanner
│       └── views/                  # WorkspaceView, ReportDetailView, DashboardView, SettingsView, AuthView
└── docs/
    ├── openapi.yaml                # OpenAPI 3.1 REST API specification
    └── sample_audit_report.html    # Sample exported compliance report artifact
```

---

## Quickstart (Docker Compose — Recommended)

```bash
cp .env.example .env
docker compose up --build
```

- **Vue 3 Web Workspace:** http://localhost:5173
- **Go / Gin REST API:** http://localhost:8080/api/v1/health
- **FastAPI AI & AST Service:** http://localhost:8000/health

> **Using Local Ollama with Docker:** Start Ollama on your host (`ollama serve` and `ollama pull qwen2.5-coder:7b`). Inside **Settings → LLM Vault**, click **Ollama (Local)** (`http://host.docker.internal:11434/v1`) and press **Test Connection & Discover Ollama Models**.

---

## Running Locally Without Docker

1. **AI & AST Microservice (`ai-service/`):**
   ```bash
   cd ai-service
   uv sync --dev
   uv run uvicorn app.main:app --reload --port 8000
   ```
2. **Go Core API (`backend/`):**
   *(Connects to PostgreSQL via `DATABASE_URL`, or automatically falls back to the built-in in-memory store in `development` mode if PostgreSQL is not running locally.)*
   ```bash
   cd backend
   go run ./cmd/server
   ```
3. **Vue 3 Frontend (`frontend/`):**
   ```bash
   cd frontend
   npm install
   npm run dev
   ```

---

## Running Automated Tests & Checks

```bash
# 1. Go Backend
cd backend && go vet ./... && go test -v ./...

# 2. Python AI & AST Service
cd ai-service && uv run ruff check . && uv run pytest -v

# 3. Vue 3 Frontend
cd frontend && npm run type-check && npm run test:unit -- --run && npm run build
```
