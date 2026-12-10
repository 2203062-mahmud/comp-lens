-- 1. Users
CREATE TABLE IF NOT EXISTS users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    full_name     VARCHAR(120) NOT NULL,
    email         VARCHAR(255) UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. User LLM Configurations (Supports Remote BYOK & Local Ollama)
CREATE TABLE IF NOT EXISTS user_llm_configs (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id           UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    label             VARCHAR(80) NOT NULL,
    provider_type     VARCHAR(20) NOT NULL,
    provider_name     VARCHAR(40) NOT NULL,
    base_url          TEXT NOT NULL,
    model_name        VARCHAR(120) NOT NULL,
    encrypted_api_key BYTEA,
    key_nonce         BYTEA,
    key_hint          VARCHAR(20),
    is_default        BOOLEAN NOT NULL DEFAULT FALSE,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 3. Configurable Best-Practice & Accessibility Rule Profiles
CREATE TABLE IF NOT EXISTS rule_profiles (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       UUID REFERENCES users(id) ON DELETE CASCADE,
    name          VARCHAR(100) NOT NULL,
    description   TEXT,
    wcag_level    VARCHAR(10) NOT NULL DEFAULT 'AA',
    test_runner   VARCHAR(20) NOT NULL DEFAULT 'vitest',
    rules_json    JSONB NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 4. Component Submissions
CREATE TABLE IF NOT EXISTS submissions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    rule_profile_id UUID REFERENCES rule_profiles(id) ON DELETE SET NULL,
    component_name  VARCHAR(150) NOT NULL,
    file_type       VARCHAR(20) NOT NULL,
    source_code     TEXT NOT NULL,
    source_hash     CHAR(64) NOT NULL,
    status          VARCHAR(20) NOT NULL DEFAULT 'PENDING',
    error_message   TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 5. Audit Reports (Summary & Generated Tests)
CREATE TABLE IF NOT EXISTS audit_reports (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    submission_id         UUID UNIQUE NOT NULL REFERENCES submissions(id) ON DELETE CASCADE,
    llm_provider_used     VARCHAR(60) NOT NULL,
    llm_model_used        VARCHAR(120) NOT NULL,
    accessibility_score   INT NOT NULL CHECK (accessibility_score BETWEEN 0 AND 100),
    best_practice_score   INT NOT NULL CHECK (best_practice_score BETWEEN 0 AND 100),
    overall_score         INT NOT NULL CHECK (overall_score BETWEEN 0 AND 100),
    summary_markdown      TEXT NOT NULL,
    ast_ir_json           JSONB NOT NULL,
    generated_test_code   TEXT NOT NULL,
    test_framework        VARCHAR(20) NOT NULL,
    processing_time_ms    INT NOT NULL,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 6. Individual Normalized Audit Issues
CREATE TABLE IF NOT EXISTS audit_issues (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    report_id       UUID NOT NULL REFERENCES audit_reports(id) ON DELETE CASCADE,
    category        VARCHAR(30) NOT NULL,
    severity        VARCHAR(15) NOT NULL,
    rule_code       VARCHAR(60) NOT NULL,
    title           VARCHAR(200) NOT NULL,
    line_start      INT,
    line_end        INT,
    code_snippet    TEXT,
    suggested_fix   TEXT,
    rationale       TEXT NOT NULL,
    wcag_criterion  TEXT
);

-- Agreement with the deterministic AST tree (NULL for older reports and non-LLM engines)
ALTER TABLE audit_reports ADD COLUMN IF NOT EXISTS det_issue_count INT;
ALTER TABLE audit_reports ADD COLUMN IF NOT EXISTS det_confirmed_count INT;
ALTER TABLE audit_reports ADD COLUMN IF NOT EXISTS llm_extra_count INT;

-- Widen wcag_criterion on databases created before it became TEXT
-- (deterministic labels like "WCAG 1.3.1 ... / 3.3.2 ..." exceed 50 chars).
ALTER TABLE audit_issues ALTER COLUMN wcag_criterion TYPE TEXT;

CREATE INDEX IF NOT EXISTS idx_submissions_user_created ON submissions(user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_issues_report_cat ON audit_issues(report_id, category, severity);
