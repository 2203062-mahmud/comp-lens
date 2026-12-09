package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/comp-lens/backend/internal/config"
	"github.com/comp-lens/backend/internal/database"
	"github.com/comp-lens/backend/internal/handlers"
	"github.com/comp-lens/backend/internal/middleware"
	"github.com/comp-lens/backend/internal/services"
	"github.com/gin-gonic/gin"
)

type stubAnalyzer struct {
	lastDecryptedKey string
}

func (s *stubAnalyzer) Analyze(_ context.Context, req services.AnalyzeRequestPayload) (*services.AnalyzeResponsePayload, error) {
	s.lastDecryptedKey = req.LLMConfig.APIKey
	line := 4
	crit := "WCAG 2.1.1 Keyboard (Level A)"
	snip := `<div @click="save">Save</div>`
	fix := `<button type="button" @click="save">Save</button>`

	return &services.AnalyzeResponsePayload{
		LLMProviderUsed:    req.LLMConfig.ProviderName,
		LLMModelUsed:       req.LLMConfig.ModelName,
		AccessibilityScore: 78,
		BestPracticeScore:  86,
		OverallScore:       82,
		SummaryMarkdown:    "### Executive Summary\n1 keyboard accessibility defect detected.",
		ASTIR:              json.RawMessage(`{"file_type":"vue_sfc","total_lines":12}`),
		Issues: []services.AnalyzeIssuePayload{
			{
				Category:      "accessibility",
				Severity:      "critical",
				RuleCode:      "WCAG-2.1.1",
				Title:         "Clickable div lacks keyboard support",
				LineStart:     &line,
				LineEnd:       &line,
				CodeSnippet:   &snip,
				SuggestedFix:  &fix,
				Rationale:     "Keyboard users cannot focus or activate a plain div.",
				WCAGCriterion: &crit,
			},
		},
		GeneratedTestCode: "import { describe, it, expect } from 'vitest'\ndescribe('SaveButton', () => { it('renders', () => expect(true).toBe(true)) })",
		TestFramework:     req.RuleProfile.TestRunner,
		ProcessingTimeMs:  42,
	}, nil
}

func (s *stubAnalyzer) TestConnection(_ context.Context, req services.LLMTestRequestPayload) (*services.LLMTestResponsePayload, error) {
	s.lastDecryptedKey = req.APIKey
	return &services.LLMTestResponsePayload{
		OK:             true,
		ModelAvailable: true,
		Status:         "active",
		ProviderType:   req.ProviderType,
		Message:        "Connected",
		LatencyMs:      12,
		Models:         []string{"qwen2.5-coder:7b", "gpt-4o-mini"},
	}, nil
}

func setupTestServer(t *testing.T) (*gin.Engine, *stubAnalyzer, func()) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	gotenbergSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/forms/chromium/convert/html" {
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write([]byte("%PDF-1.7 mock pdf content"))
			return
		}
		http.NotFound(w, r)
	}))

	cfg := config.Config{
		Port:             "8080",
		Env:              "test",
		CORSOrigins:      []string{"http://localhost:5173"},
		JWTSecret:        "test-jwt-secret-key-at-least-32-chars",
		JWTAccessTTL:     15 * time.Minute,
		JWTRefreshTTL:    24 * time.Hour,
		AppEncryptionKey: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		AIServiceTimeout: 10 * time.Second,
		GotenbergURL:     gotenbergSrv.URL,
	}

	store := database.NewMemoryStore()
	tokenMgr := middleware.NewTokenManager(cfg.JWTSecret, cfg.JWTAccessTTL, cfg.JWTRefreshTTL)
	analyzer := &stubAnalyzer{}
	hub := services.NewSSEHub()
	runner := services.NewAuditRunner(store, analyzer, hub, 10*time.Second)
	exporter, err := services.NewExporter(cfg.GotenbergURL, "")
	if err != nil {
		t.Fatalf("NewExporter failed: %v", err)
	}

	router := handlers.SetupRouter(handlers.ServerDeps{
		Config:       cfg,
		Store:        store,
		TokenManager: tokenMgr,
		Analyzer:     analyzer,
		Runner:       runner,
		Exporter:     exporter,
	})

	cleanup := func() {
		gotenbergSrv.Close()
		store.Close()
	}
	return router, analyzer, cleanup
}

func doJSON(t *testing.T, r *gin.Engine, method, path string, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reqBody *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reqBody = bytes.NewReader(raw)
	} else {
		reqBody = bytes.NewReader(nil)
	}

	req := httptest.NewRequest(method, path, reqBody)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestEndToEndBackendWorkflow(t *testing.T) {
	router, analyzer, cleanup := setupTestServer(t)
	defer cleanup()

	// 1. Register
	regW := doJSON(t, router, http.MethodPost, "/api/v1/auth/register", "", map[string]any{
		"full_name": "Mahmudul Hasan",
		"email":     "mahmud@example.com",
		"password":  "StrongPass123!",
	})
	if regW.Code != http.StatusCreated {
		t.Fatalf("register failed: %d %s", regW.Code, regW.Body.String())
	}
	var regResp struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	_ = json.Unmarshal(regW.Body.Bytes(), &regResp)
	if regResp.AccessToken == "" {
		t.Fatal("expected non-empty access_token")
	}

	// 2. Login & Me
	loginW := doJSON(t, router, http.MethodPost, "/api/v1/auth/login", "", map[string]any{
		"email":    "mahmud@example.com",
		"password": "StrongPass123!",
	})
	if loginW.Code != http.StatusOK {
		t.Fatalf("login failed: %d", loginW.Code)
	}
	meW := doJSON(t, router, http.MethodGet, "/api/v1/auth/me", regResp.AccessToken, nil)
	if meW.Code != http.StatusOK {
		t.Fatalf("me failed: %d", meW.Code)
	}

	// 3. Save Encrypted Remote LLM Key & Verify Masking + Decryption on Test
	secretKey := "sk-test-secret-key-7890"
	llmW := doJSON(t, router, http.MethodPost, "/api/v1/settings/llm", regResp.AccessToken, map[string]any{
		"label":         "My OpenAI Key",
		"provider_type": "remote_api",
		"provider_name": "openai",
		"model_name":    "gpt-4o-mini",
		"api_key":       secretKey,
		"is_default":    true,
	})
	if llmW.Code != http.StatusCreated {
		t.Fatalf("create llm config failed: %d %s", llmW.Code, llmW.Body.String())
	}
	if strings.Contains(llmW.Body.String(), secretKey) {
		t.Fatal("raw API key must never appear in HTTP response")
	}
	var savedLLM struct {
		Config database.UserLLMConfig `json:"config"`
	}
	_ = json.Unmarshal(llmW.Body.Bytes(), &savedLLM)
	if savedLLM.Config.KeyHint == nil || *savedLLM.Config.KeyHint != "sk-t...7890" {
		t.Fatalf("unexpected key_hint: %v", savedLLM.Config.KeyHint)
	}

	testConnW := doJSON(t, router, http.MethodPost, "/api/v1/settings/llm/test", regResp.AccessToken, map[string]any{
		"config_id": savedLLM.Config.ID,
	})
	if testConnW.Code != http.StatusOK || analyzer.lastDecryptedKey != secretKey {
		t.Fatalf("test connection failed or did not decrypt key properly: %d", testConnW.Code)
	}

	statusCatalogW := doJSON(t, router, http.MethodGet, "/api/v1/settings/llm/status", regResp.AccessToken, nil)
	if statusCatalogW.Code != http.StatusOK || !strings.Contains(statusCatalogW.Body.String(), `"status":"unconfigured"`) {
		t.Fatalf("expected /settings/llm/status to include active and unconfigured catalog entries: %d %s", statusCatalogW.Code, statusCatalogW.Body.String())
	}

	// 4. Rule Profiles (presets + custom + builtin protection)
	rulesW := doJSON(t, router, http.MethodGet, "/api/v1/rules", regResp.AccessToken, nil)
	if rulesW.Code != http.StatusOK {
		t.Fatalf("list rules failed: %d", rulesW.Code)
	}
	delBuiltinW := doJSON(t, router, http.MethodDelete, "/api/v1/rules/00000000-0000-0000-0000-000000000001", regResp.AccessToken, nil)
	if delBuiltinW.Code != http.StatusForbidden {
		t.Fatalf("expected 403 deleting builtin rule, got %d", delBuiltinW.Code)
	}

	customRuleW := doJSON(t, router, http.MethodPost, "/api/v1/rules", regResp.AccessToken, map[string]any{
		"name":        "Team Strict Profile",
		"description": "Custom team rules",
		"wcag_level":  "AA",
		"test_runner": "vitest",
		"rules_json":  map[string]any{"WCAG-2.1.1": true},
	})
	if customRuleW.Code != http.StatusCreated {
		t.Fatalf("create custom rule failed: %d %s", customRuleW.Code, customRuleW.Body.String())
	}

	// 5. Submit Audit & Wait for Async Completion
	auditW := doJSON(t, router, http.MethodPost, "/api/v1/audits", regResp.AccessToken, map[string]any{
		"component_name": "SaveButton.vue",
		"source_code":    "<template><div @click=\"save\">Save</div></template>",
	})
	if auditW.Code != http.StatusAccepted {
		t.Fatalf("submit audit failed: %d %s", auditW.Code, auditW.Body.String())
	}
	var submitResp struct {
		Submission database.Submission `json:"submission"`
	}
	_ = json.Unmarshal(auditW.Body.Bytes(), &submitResp)
	subID := submitResp.Submission.ID

	var detailResp struct {
		Submission database.Submission    `json:"submission"`
		Report     *database.AuditReport  `json:"report"`
		Issues     []database.AuditIssue  `json:"issues"`
	}
	for range 40 {
		getW := doJSON(t, router, http.MethodGet, "/api/v1/audits/"+subID, regResp.AccessToken, nil)
		_ = json.Unmarshal(getW.Body.Bytes(), &detailResp)
		if detailResp.Submission.Status == "COMPLETED" && detailResp.Report != nil {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if detailResp.Submission.Status != "COMPLETED" || detailResp.Report == nil {
		t.Fatalf("expected audit to complete, got status=%s", detailResp.Submission.Status)
	}
	if len(detailResp.Issues) != 1 || detailResp.Report.OverallScore != 82 {
		t.Fatalf("unexpected report payload: %+v", detailResp)
	}

	// 6. SSE Stream for completed audit
	sseW := doJSON(t, router, http.MethodGet, "/api/v1/audits/"+subID+"/stream", regResp.AccessToken, nil)
	if sseW.Code != http.StatusOK || !strings.Contains(sseW.Body.String(), "COMPLETED") {
		t.Fatalf("SSE stream unexpected response: %d %s", sseW.Code, sseW.Body.String())
	}

	// 7. Export HTML & PDF
	htmlW := doJSON(t, router, http.MethodGet, "/api/v1/audits/"+subID+"/export?format=html", regResp.AccessToken, nil)
	if htmlW.Code != http.StatusOK || !strings.Contains(htmlW.Body.String(), "SaveButton.vue") {
		t.Fatalf("HTML export failed: %d", htmlW.Code)
	}

	pdfW := doJSON(t, router, http.MethodGet, "/api/v1/audits/"+subID+"/export?format=pdf", regResp.AccessToken, nil)
	if pdfW.Code != http.StatusOK || !strings.HasPrefix(pdfW.Body.String(), "%PDF-1.7") {
		t.Fatalf("PDF export failed: %d %s", pdfW.Code, pdfW.Body.String())
	}

	// 8. Analytics Trends
	trendsW := doJSON(t, router, http.MethodGet, "/api/v1/analytics/trends", regResp.AccessToken, nil)
	if trendsW.Code != http.StatusOK {
		t.Fatalf("analytics trends failed: %d", trendsW.Code)
	}
	var trends database.AnalyticsTrends
	_ = json.Unmarshal(trendsW.Body.Bytes(), &trends)
	if trends.CompletedAudits != 1 || trends.AvgOverallScore != 82 {
		t.Fatalf("unexpected analytics trends: %+v", trends)
	}
}
