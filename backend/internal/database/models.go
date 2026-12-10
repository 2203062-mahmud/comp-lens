package database

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

var (
	ErrNotFound      = errors.New("record not found")
	ErrDuplicateUser = errors.New("email already registered")
	ErrForbidden     = errors.New("forbidden")
)

type User struct {
	ID           string    `json:"id"`
	FullName     string    `json:"full_name"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type UserLLMConfig struct {
	ID              string    `json:"id"`
	UserID          string    `json:"user_id"`
	Label           string    `json:"label"`
	ProviderType    string    `json:"provider_type"`
	ProviderName    string    `json:"provider_name"`
	BaseURL         string    `json:"base_url"`
	ModelName       string    `json:"model_name"`
	EncryptedAPIKey []byte    `json:"-"`
	KeyNonce        []byte    `json:"-"`
	KeyHint         *string   `json:"key_hint"`
	IsDefault       bool      `json:"is_default"`
	CreatedAt       time.Time `json:"created_at"`
}

type RuleProfile struct {
	ID          string          `json:"id"`
	UserID      *string         `json:"user_id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	WCAGLevel   string          `json:"wcag_level"`
	TestRunner  string          `json:"test_runner"`
	RulesJSON   json.RawMessage `json:"rules_json"`
	IsBuiltin   bool            `json:"is_builtin"`
	CreatedAt   time.Time       `json:"created_at"`
}

type Submission struct {
	ID            string    `json:"id"`
	UserID        string    `json:"user_id"`
	RuleProfileID *string   `json:"rule_profile_id"`
	ComponentName string    `json:"component_name"`
	FileType      string    `json:"file_type"`
	SourceCode    string    `json:"source_code"`
	SourceHash    string    `json:"source_hash"`
	Status        string    `json:"status"`
	ErrorMessage  *string   `json:"error_message,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

type AuditReport struct {
	ID                 string          `json:"id"`
	SubmissionID       string          `json:"submission_id"`
	LLMProviderUsed    string          `json:"llm_provider_used"`
	LLMModelUsed       string          `json:"llm_model_used"`
	AccessibilityScore int             `json:"accessibility_score"`
	BestPracticeScore  int             `json:"best_practice_score"`
	OverallScore       int             `json:"overall_score"`
	SummaryMarkdown    string          `json:"summary_markdown"`
	ASTIRJSON          json.RawMessage `json:"ast_ir_json"`
	GeneratedTestCode  string          `json:"generated_test_code"`
	TestFramework      string          `json:"test_framework"`
	ProcessingTimeMs   int             `json:"processing_time_ms"`
	// Agreement with the deterministic tree. Nil for reports created before tracking
	// or for engines that do not use an LLM.
	DetIssueCount     *int      `json:"-"`
	DetConfirmedCount *int      `json:"-"`
	LLMExtraCount     *int      `json:"-"`
	CreatedAt         time.Time `json:"created_at"`
}

type AuditIssue struct {
	ID            string  `json:"id"`
	ReportID      string  `json:"report_id"`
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

type SubmissionSummary struct {
	ID                 string    `json:"id"`
	ComponentName      string    `json:"component_name"`
	FileType           string    `json:"file_type"`
	SourceHash         string    `json:"source_hash"`
	Status             string    `json:"status"`
	ErrorMessage       *string   `json:"error_message,omitempty"`
	OverallScore       *int      `json:"overall_score"`
	AccessibilityScore *int      `json:"accessibility_score"`
	BestPracticeScore  *int      `json:"best_practice_score"`
	LLMProviderUsed    *string   `json:"llm_provider_used"`
	LLMModelUsed       *string   `json:"llm_model_used"`
	IssuesCount        int       `json:"issues_count"`
	CreatedAt          time.Time `json:"created_at"`
}

type AuditListFilter struct {
	UserID   string
	FileType string
	Status   string
	Search   string
	Page     int
	Limit    int
}

type PaginatedSubmissions struct {
	Items []SubmissionSummary `json:"items"`
	Total int                 `json:"total"`
	Page  int                 `json:"page"`
	Limit int                 `json:"limit"`
}

type ScorePoint struct {
	SubmissionID       string    `json:"submission_id"`
	ComponentName      string    `json:"component_name"`
	OverallScore       int       `json:"overall_score"`
	AccessibilityScore int       `json:"accessibility_score"`
	BestPracticeScore  int       `json:"best_practice_score"`
	CreatedAt          time.Time `json:"created_at"`
}

type RecurringIssueStat struct {
	RuleCode string `json:"rule_code"`
	Title    string `json:"title"`
	Category string `json:"category"`
	Severity string `json:"severity"`
	Count    int    `json:"count"`
}

type AnalyticsTrends struct {
	TotalAudits           int                  `json:"total_audits"`
	CompletedAudits       int                  `json:"completed_audits"`
	AvgOverallScore       float64              `json:"avg_overall_score"`
	AvgAccessibilityScore float64              `json:"avg_accessibility_score"`
	AvgBestPracticeScore  float64              `json:"avg_best_practice_score"`
	ScoreTimeline         []ScorePoint         `json:"score_timeline"`
	TopIssues             []RecurringIssueStat `json:"top_issues"`
	SeverityBreakdown     map[string]int       `json:"severity_breakdown"`
	ModelAgreement        []ModelAgreementStat `json:"model_agreement"`
}

// ModelAgreementStat compares one LLM model's findings with the deterministic tree
// across completed audits. Agreement is the share of tree rule types the model also reported.
type ModelAgreementStat struct {
	Provider           string  `json:"provider"`
	Model              string  `json:"model"`
	Audits             int     `json:"audits"`
	TreeRuleTypes      int     `json:"tree_rule_types"`
	ConfirmedRuleTypes int     `json:"confirmed_rule_types"`
	AgreementPct       float64 `json:"agreement_pct"`
	AvgExtraFindings   float64 `json:"avg_extra_findings"`
}

type Store interface {
	Close()

	// Users
	CreateUser(ctx context.Context, fullName, email, passwordHash string) (User, error)
	GetUserByEmail(ctx context.Context, email string) (User, error)
	GetUserByID(ctx context.Context, id string) (User, error)

	// User LLM Configurations
	ListLLMConfigs(ctx context.Context, userID string) ([]UserLLMConfig, error)
	GetLLMConfig(ctx context.Context, userID, configID string) (UserLLMConfig, error)
	GetDefaultLLMConfig(ctx context.Context, userID string) (*UserLLMConfig, error)
	CreateLLMConfig(ctx context.Context, cfg UserLLMConfig) (UserLLMConfig, error)
	SetDefaultLLMConfig(ctx context.Context, userID, configID string) error
	DeleteLLMConfig(ctx context.Context, userID, configID string) error

	// Rule Profiles
	ListRuleProfiles(ctx context.Context, userID string) ([]RuleProfile, error)
	GetRuleProfile(ctx context.Context, userID, profileID string) (RuleProfile, error)
	CreateRuleProfile(ctx context.Context, profile RuleProfile) (RuleProfile, error)
	DeleteRuleProfile(ctx context.Context, userID, profileID string) error

	// Submissions & Audit Reports
	CreateSubmission(ctx context.Context, sub Submission) (Submission, error)
	UpdateSubmissionStatus(ctx context.Context, submissionID, status string, errMsg *string) error
	GetSubmission(ctx context.Context, userID, submissionID string) (Submission, error)
	ListSubmissions(ctx context.Context, filter AuditListFilter) (PaginatedSubmissions, error)
	SaveAuditReportWithIssues(ctx context.Context, report AuditReport, issues []AuditIssue) (AuditReport, error)
	GetAuditReportBySubmission(ctx context.Context, submissionID string) (*AuditReport, []AuditIssue, error)

	// Analytics
	GetAnalyticsTrends(ctx context.Context, userID string) (AnalyticsTrends, error)
}

func DefaultSystemRuleProfiles() []RuleProfile {
	strictRules, _ := json.Marshal(map[string]any{
		"WCAG-2.1.1":                     true,
		"WCAG-1.1.1":                     true,
		"WCAG-1.3.1":                     true,
		"WCAG-1.4.3":                     true,
		"WCAG-2.4.7":                     true,
		"WCAG-4.1.2":                     true,
		"vue-require-v-for-key":          true,
		"vue-no-untyped-props":           true,
		"ts-no-explicit-any":             true,
		"vue-typed-emits":                true,
		"vue-no-reactive-destructure":    true,
		"vue-props-reactivity-awareness": true,
		"vue-require-scoped-style":       true,
		"vue-button-explicit-type":       true,
	})
	aaaRules, _ := json.Marshal(map[string]any{
		"WCAG-2.1.1":                  true,
		"WCAG-1.1.1":                  true,
		"WCAG-1.3.1":                  true,
		"WCAG-1.4.6":                  true,
		"WCAG-2.4.7":                  true,
		"WCAG-4.1.2":                  true,
		"vue-require-v-for-key":       true,
		"vue-no-untyped-props":        true,
		"ts-no-explicit-any":          true,
		"vue-no-reactive-destructure": true,
		"vue-require-scoped-style":    true,
	})
	jestBalanced, _ := json.Marshal(map[string]any{
		"WCAG-2.1.1":                  true,
		"WCAG-1.1.1":                  true,
		"WCAG-1.4.3":                  true,
		"vue-require-v-for-key":       true,
		"vue-no-untyped-props":        true,
		"vue-no-reactive-destructure": true,
		"vue-require-scoped-style":    false,
	})

	now := time.Now().UTC()
	return []RuleProfile{
		{
			ID:          "00000000-0000-0000-0000-000000000001",
			UserID:      nil,
			Name:        "Strict Vue 3 + WCAG 2.1 AA",
			Description: "Recommended quality gate enforcing WCAG 2.1 AA contrast/keyboard accessibility, strict TypeScript props & emits, scoped SCSS, and Vitest specs.",
			WCAGLevel:   "AA",
			TestRunner:  "vitest",
			RulesJSON:   strictRules,
			IsBuiltin:   true,
			CreatedAt:   now,
		},
		{
			ID:          "00000000-0000-0000-0000-000000000002",
			UserID:      nil,
			Name:        "Accessibility First (WCAG 2.1 AAA)",
			Description: "High-contrast 7:1 AAA accessibility audit with strict ARIA, semantic focus indicators, and Vitest assertions.",
			WCAGLevel:   "AAA",
			TestRunner:  "vitest",
			RulesJSON:   aaaRules,
			IsBuiltin:   true,
			CreatedAt:   now,
		},
		{
			ID:          "00000000-0000-0000-0000-000000000003",
			UserID:      nil,
			Name:        "Jest Migration Standard (WCAG AA)",
			Description: "Balanced Vue 3 + WCAG 2.1 AA profile generating Jest (@jest/globals) unit test skeletons and allowing global stylesheets.",
			WCAGLevel:   "AA",
			TestRunner:  "jest",
			RulesJSON:   jestBalanced,
			IsBuiltin:   true,
			CreatedAt:   now,
		},
	}
}
