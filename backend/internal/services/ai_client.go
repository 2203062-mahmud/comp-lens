package services

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type RuleProfilePayload struct {
	Name       string          `json:"name"`
	WCAGLevel  string          `json:"wcag_level"`
	TestRunner string          `json:"test_runner"`
	RulesJSON  json.RawMessage `json:"rules_json"`
}

type LLMRuntimeConfigPayload struct {
	ProviderType string `json:"provider_type"`
	ProviderName string `json:"provider_name"`
	BaseURL      string `json:"base_url"`
	ModelName    string `json:"model_name"`
	APIKey       string `json:"api_key,omitempty"`
}

type AnalyzeRequestPayload struct {
	ComponentName string                  `json:"component_name"`
	FileType      string                  `json:"file_type"`
	SourceCode    string                  `json:"source_code"`
	RuleProfile   RuleProfilePayload      `json:"rule_profile"`
	LLMConfig     LLMRuntimeConfigPayload `json:"llm_config"`
}

type AnalyzeIssuePayload struct {
	Category      string  `json:"category"`
	Severity      string  `json:"severity"`
	RuleCode      string  `json:"rule_code"`
	Title         string  `json:"title"`
	LineStart     *int    `json:"line_start"`
	LineEnd       *int    `json:"line_end"`
	CodeSnippet   *string `json:"code_snippet"`
	SuggestedFix  *string `json:"suggested_fix"`
	Rationale     string  `json:"rationale"`
	WCAGCriterion *string `json:"wcag_criterion"`
}

type AnalyzeResponsePayload struct {
	LLMProviderUsed    string                `json:"llm_provider_used"`
	LLMModelUsed       string                `json:"llm_model_used"`
	AccessibilityScore int                   `json:"accessibility_score"`
	BestPracticeScore  int                   `json:"best_practice_score"`
	OverallScore       int                   `json:"overall_score"`
	SummaryMarkdown    string                `json:"summary_markdown"`
	ASTIR              json.RawMessage       `json:"ast_ir"`
	Issues             []AnalyzeIssuePayload `json:"issues"`
	GeneratedTestCode  string                `json:"generated_test_code"`
	TestFramework      string                `json:"test_framework"`
	ProcessingTimeMs   int                   `json:"processing_time_ms"`
	DetIssueCount      *int                  `json:"det_issue_count"`
	DetConfirmedCount  *int                  `json:"det_confirmed_count"`
	LLMExtraCount      *int                  `json:"llm_extra_count"`
}

type LLMTestRequestPayload struct {
	ProviderType string `json:"provider_type"`
	ProviderName string `json:"provider_name"`
	BaseURL      string `json:"base_url"`
	ModelName    string `json:"model_name"`
	APIKey       string `json:"api_key,omitempty"`
}

type LLMTestResponsePayload struct {
	OK             bool     `json:"ok"`
	ModelAvailable bool     `json:"model_available"`
	Status         string   `json:"status"`
	ProviderType   string   `json:"provider_type"`
	Message        string   `json:"message"`
	LatencyMs      int      `json:"latency_ms"`
	Models         []string `json:"models"`
}

type AnalyzerClient interface {
	Analyze(ctx context.Context, req AnalyzeRequestPayload) (*AnalyzeResponsePayload, error)
	TestConnection(ctx context.Context, req LLMTestRequestPayload) (*LLMTestResponsePayload, error)
}

type SourceCheckPayload struct {
	Filename   string `json:"filename"`
	SourceCode string `json:"source_code"`
}

type SourceCheckResult struct {
	Valid     bool                  `json:"valid"`
	FileType  *string               `json:"file_type"`
	LineCount int                   `json:"line_count"`
	Issues    []AnalyzeIssuePayload `json:"issues"`
}

// SourceChecker validates code before an audit is started.
type SourceChecker interface {
	CheckSource(ctx context.Context, req SourceCheckPayload) (*SourceCheckResult, error)
}

type StreamingAnalyzerClient interface {
	AnalyzerClient
	AnalyzeStream(
		ctx context.Context,
		req AnalyzeRequestPayload,
		onProgress func(stage string, percent int, message string),
	) (*AnalyzeResponsePayload, error)
}

type ndjsonStreamEnvelope struct {
	Type    string                  `json:"type"`
	Stage   string                  `json:"stage"`
	Percent int                     `json:"percent"`
	Message string                  `json:"message"`
	Detail  string                  `json:"detail"`
	Data    *AnalyzeResponsePayload `json:"data"`
}

type HTTPAnalyzerClient struct {
	baseURL    string
	httpClient *http.Client
}

func NewHTTPAnalyzerClient(baseURL string, timeout time.Duration) *HTTPAnalyzerClient {
	if timeout <= 0 {
		timeout = 600 * time.Second
	}
	return &HTTPAnalyzerClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}
}

func (c *HTTPAnalyzerClient) AnalyzeStream(
	ctx context.Context,
	req AnalyzeRequestPayload,
	onProgress func(stage string, percent int, message string),
) (*AnalyzeResponsePayload, error) {
	bodyBytes, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal analyze request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/internal/analyze/stream", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/x-ndjson")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("call ai-service /internal/analyze/stream: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return c.Analyze(ctx, req)
	}
	if resp.StatusCode >= 400 {
		errBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("ai-service HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(errBytes)))
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)

	var finalResult *AnalyzeResponsePayload
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var env ndjsonStreamEnvelope
		if unmarshalErr := json.Unmarshal(line, &env); unmarshalErr != nil {
			continue
		}
		switch env.Type {
		case "progress":
			if onProgress != nil {
				onProgress(env.Stage, env.Percent, env.Message)
			}
		case "error":
			return nil, errors.New(env.Detail)
		case "result":
			finalResult = env.Data
		}
	}
	if scanErr := scanner.Err(); scanErr != nil {
		return nil, fmt.Errorf("read ai-service stream: %w", scanErr)
	}
	if finalResult == nil {
		return nil, errors.New("ai-service stream closed without returning final report")
	}
	return finalResult, nil
}

func (c *HTTPAnalyzerClient) Analyze(ctx context.Context, req AnalyzeRequestPayload) (*AnalyzeResponsePayload, error) {
	bodyBytes, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal analyze request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/internal/analyze", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("call ai-service /internal/analyze: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read ai-service response: %w", err)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("ai-service HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var out AnalyzeResponsePayload
	if err := json.Unmarshal(respBytes, &out); err != nil {
		return nil, fmt.Errorf("decode ai-service analyze response: %w", err)
	}
	return &out, nil
}

func (c *HTTPAnalyzerClient) TestConnection(ctx context.Context, req LLMTestRequestPayload) (*LLMTestResponsePayload, error) {
	bodyBytes, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal llm test request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/internal/llm/test", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("call ai-service /internal/llm/test: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("ai-service HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var out LLMTestResponsePayload
	if err := json.Unmarshal(respBytes, &out); err != nil {
		return nil, fmt.Errorf("decode llm test response: %w", err)
	}
	return &out, nil
}

func (c *HTTPAnalyzerClient) CheckSource(ctx context.Context, req SourceCheckPayload) (*SourceCheckResult, error) {
	bodyBytes, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal check request: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/internal/check", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("call ai-service /internal/check: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("ai-service /internal/check returned HTTP %d", resp.StatusCode)
	}

	var out SourceCheckResult
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("decode ai-service check response: %w", err)
	}
	return &out, nil
}
