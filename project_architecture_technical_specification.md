# Project 1: Intelligent UI Component Analysis & Code Review Assistant

**Technical Specification & System Architecture Blueprint**

| Field | Details |
| :--- | :--- |
| **Project Title** | Intelligent UI Component Analysis & Code Review Assistant |
| **Domain** | Developer Tools, Automated Code Quality & AI-Assisted Review |
| **Tagline** | AI-powered accessibility, best-practice, and unit-test auditing for Vue 3, SCSS, and TypeScript components |
| **Academic Context** | 3rd-Year Software Development Attachment — Dept. of CSE, RUET |
| **Author** | Mahmudul Hasan Mahmud (Roll: 2203062) |
| **Supervisor** | Md. Zahirul Islam, Assistant Professor, Dept. of CSE, RUET |
| **Architecture Revision** | Polyglot Microservices (Vue 3 + Go/Gin API + Python/FastAPI AI Engine + Dual LLM Support) |

> **Stack Revision Note:** The initial proposal listed Node.js/Express for the backend API layer. This specification replaces Express with **Go (Golang) + Gin** to provide compile-time type safety, native concurrency for long-running LLM jobs, built-in cryptographic primitives for API key storage, and a minimal Docker container footprint, while keeping all functional deliverables and microservices boundaries intact.

---

## 1. Problem Statement & Core Value Proposition

Frontend teams maintaining component libraries in **Vue 3, SCSS, and TypeScript** face three recurring bottlenecks:

1. **Inconsistent Accessibility Enforcement:** Manual code reviews routinely miss WCAG 2.1 AA defects such as missing ARIA attributes, broken keyboard focus management, non-semantic interactive elements, and insufficient color contrast.
2. **Reviewer-Dependent Quality Standards:** Vue 3 Composition API anti-patterns (reactivity leaks, weak TypeScript prop definitions, unscoped styles) accumulate as technical debt under sprint pressure.
3. **Under-Tested UI Components:** Writing boilerplate unit tests (Vitest/Jest) for props, emitted events, and conditional branches is frequently postponed or skipped.

### Core Solution
This project delivers a **standalone, self-hostable web workspace** that acts as an automated quality gate. Developers paste or drag-and-drop Vue Single File Components (`.vue`), SCSS stylesheets (`.scss`), or TypeScript modules (`.ts`), and the platform runs a **hybrid Static AST Parsing + LLM Reasoning Pipeline** to return:

* A **WCAG 2.1 AA Accessibility Audit** mapped to exact success criteria.
* A **Vue 3 & TypeScript Best-Practice Audit** evaluated against configurable style rules.
* Ready-to-refine **Vitest / Jest Unit Test Skeletons**.
* A **Plain-Language Explanation Layer** attached to every finding so junior developers understand *why* an issue matters.
* Exportable **HTML and PDF Compliance Reports** and a **Personal Audit History Dashboard**.

---

## 2. Practical Usage Scenarios

| Scenario | Practical Workflow | Value Delivered |
| :--- | :--- | :--- |
| **Pre-PR Self-Check** | A developer drops a newly written `.vue` component into the workspace before opening a Pull Request, fixes flagged accessibility/reactivity bugs, and copies the generated Vitest skeleton into the repository. | Eliminates basic defects before human reviewers spend time on the PR. |
| **PR Compliance Evidence** | After passing the audit, the developer exports the report as **PDF or HTML** and attaches it to the Pull Request description. | Gives senior reviewers and QA verifiable WCAG 2.1 AA and style-guide evidence. |
| **Junior Developer Upskilling** | Junior engineers read the plain-language rationale alongside each flagged line rather than blindly applying IDE auto-fixes. | Builds lasting intuition around screen readers, Vue reactivity, and strict TypeScript. |
| **Component Library Health Tracking** | Developers review historical audits on their dashboard across iterations of a component. | Surfaces recurring team blind spots (e.g., contrast or typing gaps) and tracks technical debt reduction. |
| **Privacy-Sensitive Teams** | Users toggle the LLM backend to **Local Ollama** inside a local Docker deployment so proprietary UI code never leaves their machine. | Enables full AI auditing with zero external data transmission. |

---

## 3. High-Level System Architecture

The system follows a **decoupled microservices architecture** containerized with Docker Compose. Web management, security, persistence, and report generation are isolated in **Go (Gin)**, while AST parsing and LLM orchestration live in **Python (FastAPI)**.

~~~text
+-----------------------------------------------------------------------------+
|                        CLIENT LAYER (Vue 3 SPA)                             |
|  [ Drag-and-Drop / Code Editor ]  [ Audit Dashboard ]  [ LLM Settings UI ]  |
|                Vue 3 (Composition API) + TypeScript + Pinia + SCSS          |
+--------------------------------------+--------------------------------------+
                                       | HTTPS / REST JSON / SSE (Progress)
                                       v
+-----------------------------------------------------------------------------+
|                    CORE BACKEND API (Go 1.27 + Gin)                         |
|  - JWT Authentication & User Management (bcrypt + golang-jwt)               |
|  - File Ingestion, Payload Validation & Rule Profile Management             |
|  - Encrypted LLM Key Vault (AES-256-GCM via standard crypto/aes)            |
|  - Async Audit Orchestrator & SSE Status Broadcaster (Goroutines)           |
|  - HTML Report Renderer (html/template)                                     |
+-----------+---------------------------------+-------------------+-----------+
            |                                 |                   |
            | SQL (pgx / sqlc or GORM)        | Internal HTTP     | HTTP Multipart
            v                                 v                   v
+-----------------------+    +------------------------------+   +--------------------+
|   PostgreSQL 16+      |    |   AI & PARSING MICROSERVICE  |   |  Gotenberg v9      |
| - users               |    |      (Python + FastAPI)      |   | (Docker Sidecar)   |
| - user_llm_configs    |    |                              |   |                    |
| - rule_profiles       |    | 1. SFC Block Splitter        |   | Converts Go HTML   |
| - submissions         |    | 2. Tree-sitter AST Parsers   |   | audit reports into |
| - audit_reports       |    |    (Template / TS / SCSS)    |   | print-ready PDFs   |
| - audit_issues        |    | 3. Structured IR Builder     |   +--------------------+
+-----------------------+    | 4. PydanticAI v2 Pipeline    |
                             |    - WCAG 2.1 AA Pass        |
                             |    - Vue/TS Best-Practice    |
                             |    - Vitest/Jest Generator   |
                             |    - Explanation Layer       |
                             +--------------+---------------+
                                            | OpenAI-Compatible API (/v1)
                       +--------------------+--------------------+
                       |                                         |
                       v                                         v
         +---------------------------+             +---------------------------+
         |  REMOTE LLM (BYOK Mode)   |             |  LOCAL LLM (Ollama Mode)  |
         | - Gemini / OpenAI /       |             | - Ollama / LM Studio      |
         |   DeepSeek / Groq / etc.  |             | - host.docker.internal    |
         | - Fast (2-5s per audit)   |             | - Offline / Private       |
         +---------------------------+             +---------------------------+
~~~

### End-to-End Request Lifecycle

1. **Submission:** The developer uploads or pastes code in Vue 3, selects a **Rule Profile** (e.g., *Strict Vue 3 + WCAG AA*), and clicks **Run Audit**.
2. **Ingestion & Job Creation (Go/Gin):** Gin authenticates the JWT, validates file size and extension (`.vue`, `.ts`, `.scss`), persists a `submissions` record with status `PENDING` in PostgreSQL, and decrypts the user's selected LLM provider config in memory.
3. **Async Dispatch & Live Status:** Because local Ollama models can take 30–90 seconds on CPU, Go dispatches the analysis call inside a background goroutine (with a generous HTTP timeout of 120–180s) and streams progress stages (`PARSING` -> `WCAG_AUDIT` -> `BEST_PRACTICES` -> `TEST_GEN` -> `COMPLETED`) to the Vue frontend via **Server-Sent Events (SSE)** or polling.
4. **Static AST Extraction (FastAPI):** FastAPI splits a Vue SFC into `<template>`, `<script>`, and `<style>` blocks and parses each with **Tree-sitter** into a deterministic JSON Intermediate Representation (IR)—capturing exact DOM nodes, ARIA attributes, event listeners, TypeScript prop/emit symbols, and SCSS selectors/color tokens.
5. **Coordinated LLM Analysis (FastAPI):** FastAPI passes the compact IR (along with line-numbered source snippets and active rules) through a **PydanticAI v2** pipeline enforcing strict Pydantic output schemas, with automatic retry on validation errors.
6. **Persistence & Dashboard Rendering:** FastAPI returns the validated structured JSON report to Go. Go stores the report and normalized issues in PostgreSQL, updates the job status to `COMPLETED`, and notifies the Vue dashboard.
7. **Report Export:** When the user requests an export, Go renders a clean HTML document via `html/template`. For HTML downloads, it streams directly; for PDF downloads, Go posts the HTML to the **Gotenberg v9** container and streams the resulting PDF back to the browser.

---

## 4. Complete Technology Stack

| Layer | Technology / Library | Purpose & Architectural Rationale |
| :--- | :--- | :--- |
| **Frontend Framework** | **Vue 3** (`<script setup>`), **TypeScript**, **Vite** | Matches the target component domain; fast HMR and strict type safety. |
| **Frontend State & UI** | **Pinia**, **Vue Router**, **SCSS**, **CodeMirror 6** (or Monaco) | Clean state stores for audits/settings; syntax-highlighted code input & inline issue annotations. |
| **Backend API** | **Go 1.26 / 1.27**, **Gin (`gin-gonic/gin`)** | Express-like routing and middleware ergonomics, built-in struct validation (`go-playground/validator`), native goroutines, and ~20 MB static Docker binaries. |
| **Go Database Layer** | **PostgreSQL 16+**, **pgx/v5** + **sqlc** *(or GORM)* | `sqlc` generates compile-time type-safe Go code from raw SQL; GORM is a fast-ramp alternative if ORM ergonomics are preferred. |
| **Go Auth & Crypto** | `golang-jwt/jwt/v5`, `golang.org/x/crypto/bcrypt`, stdlib `crypto/aes` & `crypto/cipher` | Stateless JWT access/refresh auth; zero-dependency AES-256-GCM encryption for stored LLM API keys. |
| **AI & Parsing Microservice** | **Python 3.12+**, **FastAPI**, **Uvicorn**, **Pydantic v2** | Async Python service tailored for AST tooling and structured LLM orchestration. |
| **Static Code Parsing** | **Tree-sitter** (`tree-sitter`, `tree-sitter-typescript`, `tree-sitter-css`, HTML/Vue grammar) + custom SFC splitter | Produces accurate, line-mapped syntax trees for templates, TypeScript symbols, and SCSS rules without fragile regexes. |
| **LLM Orchestration** | **PydanticAI v2** (or `openai` SDK + `Instructor`) | Provider-agnostic agent/structured-output layer with automatic JSON schema validation and retries across both remote and local models. |
| **PDF / HTML Export** | Go `html/template` + **Gotenberg v9** (`gotenberg/gotenberg:9`) | Headless Chromium PDF rendering isolated in a lightweight sidecar container—avoids complex Go PDF layout libraries. |
| **Generated Test Targets** | **Vitest** & **Jest** (`@vue/test-utils`) | Output skeletons follow modern Vue Test Utils conventions ready to drop into CI. |
| **DevOps & CI/CD** | **Docker**, **Docker Compose**, **GitHub Actions** | Single-command local startup (`docker compose up`), automated Go/Python/Vue linting and unit test workflows. |

---

## 5. Deep Dive into Core Subsystems

### 5.1 Hybrid AST Parsing Pipeline (Why Parse Before the LLM?)

Sending raw component files straight to an LLM leads to hallucinated line numbers, missed nested DOM elements, and inflated token costs. The FastAPI parser extracts a structured **Intermediate Representation (IR)** first:

~~~json
{
  "file_type": "vue_sfc",
  "template_ir": {
    "elements": [
      {
        "tag": "div",
        "line": 4,
        "attributes": { "class": "submit-btn" },
        "events": ["@click"],
        "aria_attributes": [],
        "has_keyboard_handler": false,
        "tabindex": null
      },
      {
        "tag": "img",
        "line": 7,
        "attributes": { ":src": "iconUrl" },
        "has_alt": false
      }
    ],
    "conditional_branches": ["v-if=\"isLoading\"", "v-else"]
  },
  "script_ir": {
    "lang": "ts",
    "is_script_setup": true,
    "props": [
      { "name": "label", "type": "any", "required": false, "line": 15 }
    ],
    "emits": ["submit", "cancel"],
    "reactive_primitives": ["ref", "computed", "watch"],
    "potential_reactivity_issues": ["destructured_props_at_line_18"]
  },
  "style_ir": {
    "lang": "scss",
    "scoped": false,
    "color_declarations": [
      { "selector": ".submit-btn", "color": "#9e9e9e", "background": "#ffffff", "line": 32 }
    ]
  }
}
~~~

**Deterministic Pre-Checks Included in Python:**
* **Exact Color Contrast Math:** Where static hex/RGB color pairs exist in SCSS, Python calculates exact WCAG contrast ratios ($L_1 + 0.05$ over $L_2 + 0.05$) deterministically before passing them to the LLM—preventing LLM math errors.
* **Exact Line Mapping:** Every Tree-sitter node carries `start_point` and `end_point`, grounding all AI feedback to real line numbers.

---

### 5.2 Coordinated LLM Analysis Pipeline

FastAPI processes the IR + source code across four structured outputs governed by strict Pydantic models:

1. **WCAG 2.1 AA Accessibility Pass:**
   * Checks semantic HTML, interactive non-button elements (`<div @click>` lacking `role`, `tabindex`, and `@keydown.enter`/`@keydown.space`), missing `alt` attributes, form label associations, ARIA validity, and computed color contrast failures.
   * Maps every issue to an explicit WCAG 2.1 criterion (e.g., `WCAG 2.1.1 Keyboard (Level A)`, `WCAG 1.4.3 Contrast Minimum (Level AA)`).
2. **Vue 3 & TypeScript Best-Practice Pass:**
   * Evaluates against the user's selected **Rule Profile** (e.g., forbidding `any` in `defineProps`, warning on destructuring reactive objects without `toRefs`, flagging unscoped styles, checking missing `:key` on `v-for`, enforcing `defineEmits` typing).
   * Assigns severity (`critical`, `high`, `medium`, `low`, `info`), line range, and a concrete unified diff or corrected code snippet.
3. **Unit Test Scaffolding Pass:**
   * Consumes the extracted `props`, `emits`, and `conditional_branches` from the IR to generate a runnable **Vitest** or **Jest** spec file using `@vue/test-utils` (`mount`), covering default render, prop variations, emitted event assertions, and edge cases.
4. **Plain-Language Explanation Layer:**
   * Every accessibility and best-practice finding includes a `rationale` field written in clear, educational language explaining the real-world impact (e.g., *"Screen readers announce a clickable `<div>` as plain text, and keyboard-only users cannot focus or activate it without `tabindex` and keyboard handlers"*).

---

### 5.3 Dual LLM Provider Strategy (Remote BYOK + Local Ollama)

Because major cloud providers and local runners all support the **OpenAI `/v1/chat/completions` wire protocol**, FastAPI uses a single unified `LLMClient` adapter driven by per-request runtime configuration:

| Mode | Supported Providers | Typical Models | Latency | Best Used For |
| :--- | :--- | :--- | :--- | :--- |
| **Remote API (BYOK)** | Google Gemini, OpenAI, DeepSeek, Groq, Anthropic (via OpenAI-compat/PydanticAI) | `gemini-flash`, `deepseek-chat`, `gpt-4o-mini` / latest frontier equivalents | 2–5 sec | High-accuracy WCAG reasoning, complex TS types, public deployments. |
| **Local LLM** | Ollama, LM Studio, vLLM | `qwen2.5-coder:7b` (8–16 GB RAM), `qwen-coder:27b` / `devstral:24b` (24–32 GB RAM) | 15–90 sec | Offline demos, zero API cost, strict code privacy. |

#### Security & Connectivity Design
* **API Key Encryption (Go):** When users save a remote API key in their profile, Go encrypts it using **AES-256-GCM** with a server-side master key (`APP_ENCRYPTION_KEY` in `.env`) before writing to PostgreSQL. Saved keys are never returned to the browser—the API returns only a masked hint (e.g., `sk-...9a4f`). Users may also run ephemeral audits by supplying a key per-request without persisting it.
* **Local Ollama Networking in Docker:** In `docker-compose.yml`, the FastAPI container reaches a host-installed Ollama daemon via `http://host.docker.internal:11434/v1` (with `extra_hosts: ["host.docker.internal:host-gateway"]` enabled for Linux hosts).
* **Model Auto-Discovery & Health Check:** The Vue Settings screen includes a **"Test Connection"** button. When Local Ollama is selected, Go proxies a `GET /api/tags` check via FastAPI to auto-populate a dropdown of installed local models.
* **Schema Resilience for Local Models:** PydanticAI is configured with `retries=2` so if a smaller 7B local model emits malformed JSON or omits a required field, the validation error is fed back to the model automatically to self-correct before returning to Go.

---

## 6. Database Schema Design (PostgreSQL)

~~~sql
-- 1. Users
CREATE TABLE users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    full_name     VARCHAR(120) NOT NULL,
    email         VARCHAR(255) UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. User LLM Configurations (Supports Remote BYOK & Local Ollama)
CREATE TABLE user_llm_configs (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id           UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    label             VARCHAR(80) NOT NULL,               -- e.g. "My Gemini Key", "Local Ollama"
    provider_type     VARCHAR(20) NOT NULL,               -- 'remote_api' | 'local_ollama'
    provider_name     VARCHAR(40) NOT NULL,               -- 'gemini' | 'openai' | 'deepseek' | 'ollama' | 'custom'
    base_url          TEXT NOT NULL,
    model_name        VARCHAR(120) NOT NULL,
    encrypted_api_key BYTEA,                              -- AES-256-GCM ciphertext (NULL for Ollama)
    key_nonce         BYTEA,                              -- Unique 12-byte GCM nonce
    key_hint          VARCHAR(20),                        -- Masked display hint e.g. "sk-...4f2a"
    is_default        BOOLEAN NOT NULL DEFAULT FALSE,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 3. Configurable Best-Practice & Accessibility Rule Profiles
CREATE TABLE rule_profiles (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       UUID REFERENCES users(id) ON DELETE CASCADE, -- NULL = System Built-in Preset
    name          VARCHAR(100) NOT NULL,
    description   TEXT,
    wcag_level    VARCHAR(10) NOT NULL DEFAULT 'AA',      -- 'A' | 'AA' | 'AAA'
    test_runner   VARCHAR(20) NOT NULL DEFAULT 'vitest',  -- 'vitest' | 'jest'
    rules_json    JSONB NOT NULL,                         -- Toggleable Vue/TS/SCSS rules & severities
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 4. Component Submissions
CREATE TABLE submissions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    rule_profile_id UUID REFERENCES rule_profiles(id) ON DELETE SET NULL,
    component_name  VARCHAR(150) NOT NULL,                -- e.g. "PrimaryButton.vue"
    file_type       VARCHAR(20) NOT NULL,                 -- 'vue_sfc' | 'scss' | 'typescript'
    source_code     TEXT NOT NULL,
    source_hash     CHAR(64) NOT NULL,                    -- SHA-256 for trend grouping by component
    status          VARCHAR(20) NOT NULL DEFAULT 'PENDING', -- PENDING | PARSING | ANALYZING | COMPLETED | FAILED
    error_message   TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 5. Audit Reports (Summary & Generated Tests)
CREATE TABLE audit_reports (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    submission_id         UUID UNIQUE NOT NULL REFERENCES submissions(id) ON DELETE CASCADE,
    llm_provider_used     VARCHAR(60) NOT NULL,
    llm_model_used        VARCHAR(120) NOT NULL,
    accessibility_score   INT NOT NULL CHECK (accessibility_score BETWEEN 0 AND 100),
    best_practice_score   INT NOT NULL CHECK (best_practice_score BETWEEN 0 AND 100),
    overall_score         INT NOT NULL CHECK (overall_score BETWEEN 0 AND 100),
    summary_markdown      TEXT NOT NULL,
    ast_ir_json           JSONB NOT NULL,                 -- Stored parsed IR for debugging/re-runs
    generated_test_code   TEXT NOT NULL,                  -- Vitest/Jest test skeleton
    test_framework        VARCHAR(20) NOT NULL,
    processing_time_ms    INT NOT NULL,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 6. Individual Normalized Audit Issues (For Filtering & Analytics Trends)
CREATE TABLE audit_issues (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    report_id       UUID NOT NULL REFERENCES audit_reports(id) ON DELETE CASCADE,
    category        VARCHAR(30) NOT NULL,                 -- 'accessibility' | 'best_practice' | 'style'
    severity        VARCHAR(15) NOT NULL,                 -- 'critical' | 'high' | 'medium' | 'low' | 'info'
    rule_code       VARCHAR(60) NOT NULL,                 -- e.g. "WCAG-2.1.1", "vue-no-untyped-props"
    title           VARCHAR(200) NOT NULL,
    line_start      INT,
    line_end        INT,
    code_snippet    TEXT,
    suggested_fix   TEXT,
    rationale       TEXT NOT NULL,                        -- Plain-language educational explanation
    wcag_criterion  VARCHAR(50)                           -- Nullable, populated for accessibility issues
);

CREATE INDEX idx_submissions_user_created ON submissions(user_id, created_at DESC);
CREATE INDEX idx_audit_issues_report_cat ON audit_issues(report_id, category, severity);
~~~

---

## 7. REST API Specification

### 7.1 Public API (Go + Gin — `/api/v1`)

| Method | Endpoint | Auth | Description |
| :--- | :--- | :--- | :--- |
| `POST` | `/auth/register` | Public | Register a new developer account. |
| `POST` | `/auth/login` | Public | Authenticate and receive JWT access/refresh tokens. |
| `GET` | `/auth/me` | Bearer | Retrieve current user profile. |
| `GET` | `/settings/llm` | Bearer | List saved LLM configs (keys returned masked). |
| `POST` | `/settings/llm` | Bearer | Save a Remote BYOK or Local Ollama config (AES-256-GCM encrypted). |
| `POST` | `/settings/llm/test` | Bearer | Test connectivity and (for Ollama) return available local models. |
| `DELETE` | `/settings/llm/:id` | Bearer | Delete a saved LLM configuration. |
| `GET` | `/rules` | Bearer | List built-in and custom Vue/TS/WCAG rule profiles. |
| `POST` | `/rules` | Bearer | Create a custom rule profile. |
| `POST` | `/audits` | Bearer | Submit a `.vue`, `.scss`, or `.ts` file (multipart or JSON) and trigger async audit. |
| `GET` | `/audits` | Bearer | Paginated audit history with score trends & filters. |
| `GET` | `/audits/:id` | Bearer | Fetch full audit report, issues list, AST summary, and generated test file. |
| `GET` | `/audits/:id/stream` | Bearer | Server-Sent Events (SSE) stream for live audit progress updates. |
| `GET` | `/audits/:id/export?format=pdf\|html` | Bearer | Export audit report as standalone HTML or Gotenberg-rendered PDF. |
| `GET` | `/analytics/trends` | Bearer | Aggregated dashboard metrics (average scores over time, top recurring WCAG/Vue issues). |

### 7.2 Internal AI Microservice API (Python + FastAPI — Docker Internal Network Only)

| Method | Endpoint | Description |
| :--- | :--- | :--- |
| `GET` | `/health` | Service health check and Tree-sitter grammar readiness. |
| `POST` | `/internal/parse` | Accepts raw `.vue`/`.scss`/`.ts` source; returns structured AST Intermediate Representation. |
| `POST` | `/internal/analyze` | Accepts source + rule profile + runtime LLM credentials (`base_url`, `api_key`, `model`); runs AST parsing + full LLM pipeline and returns validated JSON report. |
| `POST` | `/internal/ollama/models` | Queries a target Ollama base URL (`GET /api/tags`) to list installed local models. |

---

## 8. Recommended Monorepo Directory Structure

~~~text
ui-component-auditor/
├── docker-compose.yml              # Orchestrates frontend, go-api, ai-service, postgres, gotenberg
├── .env.example                    # Template for DB, JWT secret, AES master key, default LLM vars
├── .github/
│   └── workflows/
│       └── ci.yml                  # Go test/vet, Pytest/Ruff, Vue type-check/Vitest
│
├── frontend/                       # Vue 3 + TypeScript + Pinia + SCSS
│   ├── Dockerfile
│   ├── package.json
│   └── src/
│       ├── api/                    # Axios / Fetch client + SSE stream helper
│       ├── stores/                 # authStore, auditStore, llmSettingsStore, ruleStore
│       ├── views/
│       │   ├── WorkspaceView.vue   # Drag-and-drop / code editor + quick audit trigger
│       │   ├── ReportDetailView.vue# Tabbed WCAG, Best-Practices, Diff, & Vitest viewer
│       │   ├── DashboardView.vue   # Audit history table & quality trend charts
│       │   └── SettingsView.vue    # Remote BYOK / Local Ollama config + Rule Profiles
│       └── components/             # CodeEditor, IssueCard, ScoreGauge, ExportMenu
│
├── backend-go/                     # Go 1.27 + Gin API Gateway
│   ├── Dockerfile                  # Multi-stage build -> distroless/alpine (~20 MB image)
│   ├── go.mod
│   ├── cmd/server/main.go          # Entry point & graceful shutdown
│   ├── migrations/                 # PostgreSQL SQL migrations (golang-migrate)
│   └── internal/
│       ├── config/                 # Env loader
│       ├── crypto/                 # AES-256-GCM encryption/decryption helpers
│       ├── database/               # pgx connection pool + sqlc generated queries (or GORM models)
│       ├── middleware/             # JWT auth, CORS, request logging, rate limiting
│       ├── handlers/               # auth, llm_settings, rules, audits, exports, analytics
│       ├── services/
│       │   ├── ai_client.go        # net/http client calling FastAPI with configurable timeouts
│       │   ├── audit_runner.go     # Goroutine job runner + SSE hub
│       │   └── exporter.go         # Go html/template + Gotenberg HTTP client
│       └── templates/
│           └── report.html         # Clean A4 print-ready HTML/CSS template for exports
│
└── ai-service/                     # Python 3.12 + FastAPI + Tree-sitter + PydanticAI
    ├── Dockerfile
    ├── pyproject.toml
    └── app/
        ├── main.py                 # FastAPI app & internal routes
        ├── schemas/                # Strict Pydantic v2 input/output models
        ├── parsers/
        │   ├── sfc_splitter.py     # Splits <template>, <script>, <style> with line offsets
        │   ├── template_ast.py     # Tree-sitter HTML/Vue template extractor
        │   ├── ts_ast.py           # Tree-sitter TypeScript props/emits/reactivity extractor
        │   ├── scss_ast.py         # Tree-sitter SCSS selector & contrast analyzer
        │   └── ir_builder.py       # Combines all extractors into unified JSON IR
        └── llm/
            ├── provider.py         # Unified Remote BYOK / Local Ollama client factory
            ├── prompts.py          # Versioned system prompts for WCAG, Vue/TS, Tests
            └── pipeline.py         # Coordinated analysis pipeline with schema retries
~~~

---

## 9. Phased Implementation Plan

Aligned with the 8 logical phases from the official project proposal, tailored to the **Go + Gin + FastAPI + Dual LLM** stack:

| Phase | Milestone | Concrete Tasks & Exit Criteria |
| :--- | :--- | :--- |
| **Phase 1** | **Requirements & Architecture** | Finalize WCAG 2.1 AA checklist (focusing on top 15 frontend UI criteria), confirm Go + Gin backend revision with supervisor, finalize PostgreSQL schema, and draft Vue 3 UI wireframes. |
| **Phase 2** | **Go + Gin Backend Foundation** | Scaffold Go project with Gin, set up PostgreSQL migrations, implement JWT auth (`register`/`login`), AES-256-GCM LLM config endpoints, and Rule Profile CRUD with unit tests. |
| **Phase 3** | **AST Code Parsing Microservice** | Build FastAPI service with SFC splitter and Tree-sitter extractors for `<template>`, `<script lang="ts">`, and `<style lang="scss">`. Add deterministic WCAG color contrast calculator and Pytest test suite using sample `.vue` fixtures. |
| **Phase 4** | **Dual LLM Analysis Pipeline** | Integrate PydanticAI v2 / OpenAI-compatible client supporting both Remote APIs (Gemini/OpenAI/DeepSeek) and Local Ollama. Implement WCAG 2.1 AA and Vue 3/TS Best-Practice passes with strict Pydantic validation and retry handling. |
| **Phase 5** | **Test Generation & Explanation Layer** | Build Vitest/Jest test skeleton generator driven by extracted props/emits/branches. Refine plain-language rationale prompts and benchmark output consistency across both remote and 7B local models. |
| **Phase 6** | **Frontend Workspace & Dashboard** | Build Vue 3 SPA with Pinia: drag-and-drop/code editor submission view, SSE live progress indicator, interactive report view (severity filtering, side-by-side suggested fixes, copyable test code), LLM settings panel with "Test Connection", and audit history/trend dashboard. |
| **Phase 7** | **Report Export & End-to-End Integration** | Wire Go `html/template` + Gotenberg v9 sidecar for clean A4 HTML and PDF exports. Perform end-to-end integration testing across all 5 Docker containers, test long-running Ollama timeouts, and harden error handling. |
| **Phase 8** | **Documentation, CI/CD & Demo Prep** | Add GitHub Actions CI workflow (Go, Python, Vue checks), finalize OpenAPI/REST documentation, generate showcase sample audit reports (PDF & HTML), and prepare live defense demo (with local Ollama ready as offline backup). |

---

## 10. Expected Project Deliverables

1. **Containerized Full-Stack Application:** One-command deployment via `docker compose up` launching Vue 3, Go/Gin API, Python/FastAPI AI Service, PostgreSQL, and Gotenberg.
2. **Documented REST API:** Complete endpoint documentation (OpenAPI / Postman collection) covering authentication, LLM configuration, component auditing, and report exports.
3. **Dual-Mode AI Auditing Engine:** Demonstrated parity working with both cloud LLM API keys and local Ollama models, backed by deterministic Tree-sitter AST preprocessing.
4. **Sample Exported Audit Reports:** Real-world PDF and HTML audit artifacts demonstrating WCAG 2.1 AA defect detection, Vue 3/TypeScript best-practice fixes, plain-language explanations, and runnable Vitest test skeletons.
5. **Technical Documentation & Deployment Guide:** Architecture documentation, environment setup guide, and test verification summary.