package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(ctx context.Context, databaseURL string, migrationPath string) (*PostgresStore, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("create pgx pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	s := &PostgresStore{pool: pool}
	if migrationPath != "" {
		if sqlBytes, readErr := os.ReadFile(migrationPath); readErr == nil {
			if _, execErr := pool.Exec(ctx, string(sqlBytes)); execErr != nil {
				pool.Close()
				return nil, fmt.Errorf("apply init migration: %w", execErr)
			}
		}
	}

	if err := s.seedSystemRuleProfiles(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("seed system rule profiles: %w", err)
	}

	return s, nil
}

func (s *PostgresStore) Close() {
	if s.pool != nil {
		s.pool.Close()
	}
}

func (s *PostgresStore) seedSystemRuleProfiles(ctx context.Context) error {
	for _, p := range DefaultSystemRuleProfiles() {
		_, err := s.pool.Exec(ctx, `
			INSERT INTO rule_profiles (id, user_id, name, description, wcag_level, test_runner, rules_json)
			VALUES ($1, NULL, $2, $3, $4, $5, $6)
			ON CONFLICT (id) DO NOTHING
		`, p.ID, p.Name, p.Description, p.WCAGLevel, p.TestRunner, p.RulesJSON)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *PostgresStore) CreateUser(ctx context.Context, fullName, email, passwordHash string) (User, error) {
	var u User
	normEmail := strings.ToLower(strings.TrimSpace(email))
	err := s.pool.QueryRow(ctx, `
		INSERT INTO users (full_name, email, password_hash)
		VALUES ($1, $2, $3)
		RETURNING id, full_name, email, password_hash, created_at, updated_at
	`, strings.TrimSpace(fullName), normEmail, passwordHash).Scan(
		&u.ID, &u.FullName, &u.Email, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return User{}, ErrDuplicateUser
		}
		return User{}, err
	}
	return u, nil
}

func (s *PostgresStore) GetUserByEmail(ctx context.Context, email string) (User, error) {
	var u User
	normEmail := strings.ToLower(strings.TrimSpace(email))
	err := s.pool.QueryRow(ctx, `
		SELECT id, full_name, email, password_hash, created_at, updated_at
		FROM users WHERE LOWER(email) = $1
	`, normEmail).Scan(&u.ID, &u.FullName, &u.Email, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

func (s *PostgresStore) GetUserByID(ctx context.Context, id string) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `
		SELECT id, full_name, email, password_hash, created_at, updated_at
		FROM users WHERE id = $1
	`, id).Scan(&u.ID, &u.FullName, &u.Email, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

func (s *PostgresStore) ListLLMConfigs(ctx context.Context, userID string) ([]UserLLMConfig, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, label, provider_type, provider_name, base_url, model_name,
		       encrypted_api_key, key_nonce, key_hint, is_default, created_at
		FROM user_llm_configs
		WHERE user_id = $1
		ORDER BY is_default DESC, created_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]UserLLMConfig, 0)
	for rows.Next() {
		var c UserLLMConfig
		if err := rows.Scan(
			&c.ID, &c.UserID, &c.Label, &c.ProviderType, &c.ProviderName, &c.BaseURL, &c.ModelName,
			&c.EncryptedAPIKey, &c.KeyNonce, &c.KeyHint, &c.IsDefault, &c.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *PostgresStore) GetLLMConfig(ctx context.Context, userID, configID string) (UserLLMConfig, error) {
	var c UserLLMConfig
	err := s.pool.QueryRow(ctx, `
		SELECT id, user_id, label, provider_type, provider_name, base_url, model_name,
		       encrypted_api_key, key_nonce, key_hint, is_default, created_at
		FROM user_llm_configs
		WHERE id = $1 AND user_id = $2
	`, configID, userID).Scan(
		&c.ID, &c.UserID, &c.Label, &c.ProviderType, &c.ProviderName, &c.BaseURL, &c.ModelName,
		&c.EncryptedAPIKey, &c.KeyNonce, &c.KeyHint, &c.IsDefault, &c.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return UserLLMConfig{}, ErrNotFound
	}
	return c, err
}

func (s *PostgresStore) GetDefaultLLMConfig(ctx context.Context, userID string) (*UserLLMConfig, error) {
	var c UserLLMConfig
	err := s.pool.QueryRow(ctx, `
		SELECT id, user_id, label, provider_type, provider_name, base_url, model_name,
		       encrypted_api_key, key_nonce, key_hint, is_default, created_at
		FROM user_llm_configs
		WHERE user_id = $1
		ORDER BY is_default DESC, created_at DESC
		LIMIT 1
	`, userID).Scan(
		&c.ID, &c.UserID, &c.Label, &c.ProviderType, &c.ProviderName, &c.BaseURL, &c.ModelName,
		&c.EncryptedAPIKey, &c.KeyNonce, &c.KeyHint, &c.IsDefault, &c.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *PostgresStore) CreateLLMConfig(ctx context.Context, cfg UserLLMConfig) (UserLLMConfig, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return UserLLMConfig{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var count int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM user_llm_configs WHERE user_id = $1`, cfg.UserID).Scan(&count); err != nil {
		return UserLLMConfig{}, err
	}
	if count == 0 {
		cfg.IsDefault = true
	}
	if cfg.IsDefault {
		if _, err := tx.Exec(ctx, `UPDATE user_llm_configs SET is_default = FALSE WHERE user_id = $1`, cfg.UserID); err != nil {
			return UserLLMConfig{}, err
		}
	}

	var saved UserLLMConfig
	err = tx.QueryRow(ctx, `
		INSERT INTO user_llm_configs (
			user_id, label, provider_type, provider_name, base_url, model_name,
			encrypted_api_key, key_nonce, key_hint, is_default
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id, user_id, label, provider_type, provider_name, base_url, model_name,
		          encrypted_api_key, key_nonce, key_hint, is_default, created_at
	`, cfg.UserID, cfg.Label, cfg.ProviderType, cfg.ProviderName, cfg.BaseURL, cfg.ModelName,
		cfg.EncryptedAPIKey, cfg.KeyNonce, cfg.KeyHint, cfg.IsDefault,
	).Scan(
		&saved.ID, &saved.UserID, &saved.Label, &saved.ProviderType, &saved.ProviderName, &saved.BaseURL, &saved.ModelName,
		&saved.EncryptedAPIKey, &saved.KeyNonce, &saved.KeyHint, &saved.IsDefault, &saved.CreatedAt,
	)
	if err != nil {
		return UserLLMConfig{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return UserLLMConfig{}, err
	}
	return saved, nil
}

func (s *PostgresStore) SetDefaultLLMConfig(ctx context.Context, userID, configID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `UPDATE user_llm_configs SET is_default = FALSE WHERE user_id = $1`, userID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE user_llm_configs SET is_default = TRUE WHERE id = $1 AND user_id = $2`, configID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return tx.Commit(ctx)
}

func (s *PostgresStore) DeleteLLMConfig(ctx context.Context, userID, configID string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM user_llm_configs WHERE id = $1 AND user_id = $2`, configID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) ListRuleProfiles(ctx context.Context, userID string) ([]RuleProfile, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, name, COALESCE(description, ''), wcag_level, test_runner, rules_json, created_at
		FROM rule_profiles
		WHERE user_id IS NULL OR user_id = $1
		ORDER BY (user_id IS NULL) DESC, name ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]RuleProfile, 0)
	for rows.Next() {
		var p RuleProfile
		if err := rows.Scan(&p.ID, &p.UserID, &p.Name, &p.Description, &p.WCAGLevel, &p.TestRunner, &p.RulesJSON, &p.CreatedAt); err != nil {
			return nil, err
		}
		p.IsBuiltin = (p.UserID == nil)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *PostgresStore) GetRuleProfile(ctx context.Context, userID, profileID string) (RuleProfile, error) {
	var p RuleProfile
	err := s.pool.QueryRow(ctx, `
		SELECT id, user_id, name, COALESCE(description, ''), wcag_level, test_runner, rules_json, created_at
		FROM rule_profiles
		WHERE id = $1 AND (user_id IS NULL OR user_id = $2)
	`, profileID, userID).Scan(&p.ID, &p.UserID, &p.Name, &p.Description, &p.WCAGLevel, &p.TestRunner, &p.RulesJSON, &p.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return RuleProfile{}, ErrNotFound
	}
	p.IsBuiltin = (p.UserID == nil)
	return p, err
}

func (s *PostgresStore) CreateRuleProfile(ctx context.Context, profile RuleProfile) (RuleProfile, error) {
	var saved RuleProfile
	err := s.pool.QueryRow(ctx, `
		INSERT INTO rule_profiles (user_id, name, description, wcag_level, test_runner, rules_json)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, user_id, name, COALESCE(description, ''), wcag_level, test_runner, rules_json, created_at
	`, profile.UserID, profile.Name, profile.Description, profile.WCAGLevel, profile.TestRunner, profile.RulesJSON).Scan(
		&saved.ID, &saved.UserID, &saved.Name, &saved.Description, &saved.WCAGLevel, &saved.TestRunner, &saved.RulesJSON, &saved.CreatedAt,
	)
	saved.IsBuiltin = (saved.UserID == nil)
	return saved, err
}

func (s *PostgresStore) DeleteRuleProfile(ctx context.Context, userID, profileID string) error {
	var owner *string
	err := s.pool.QueryRow(ctx, `SELECT user_id FROM rule_profiles WHERE id = $1`, profileID).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if owner == nil {
		return ErrForbidden
	}
	if *owner != userID {
		return ErrNotFound
	}
	_, err = s.pool.Exec(ctx, `DELETE FROM rule_profiles WHERE id = $1`, profileID)
	return err
}

func (s *PostgresStore) CreateSubmission(ctx context.Context, sub Submission) (Submission, error) {
	var saved Submission
	status := sub.Status
	if status == "" {
		status = "PENDING"
	}
	err := s.pool.QueryRow(ctx, `
		INSERT INTO submissions (user_id, rule_profile_id, component_name, file_type, source_code, source_hash, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, user_id, rule_profile_id, component_name, file_type, source_code, source_hash, status, error_message, created_at
	`, sub.UserID, sub.RuleProfileID, sub.ComponentName, sub.FileType, sub.SourceCode, sub.SourceHash, status).Scan(
		&saved.ID, &saved.UserID, &saved.RuleProfileID, &saved.ComponentName, &saved.FileType,
		&saved.SourceCode, &saved.SourceHash, &saved.Status, &saved.ErrorMessage, &saved.CreatedAt,
	)
	return saved, err
}

func (s *PostgresStore) UpdateSubmissionStatus(ctx context.Context, submissionID, status string, errMsg *string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE submissions SET status = $2, error_message = $3 WHERE id = $1
	`, submissionID, status, errMsg)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) GetSubmission(ctx context.Context, userID, submissionID string) (Submission, error) {
	var sub Submission
	err := s.pool.QueryRow(ctx, `
		SELECT id, user_id, rule_profile_id, component_name, file_type, source_code, source_hash, status, error_message, created_at
		FROM submissions
		WHERE id = $1 AND user_id = $2
	`, submissionID, userID).Scan(
		&sub.ID, &sub.UserID, &sub.RuleProfileID, &sub.ComponentName, &sub.FileType,
		&sub.SourceCode, &sub.SourceHash, &sub.Status, &sub.ErrorMessage, &sub.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Submission{}, ErrNotFound
	}
	return sub, err
}

func (s *PostgresStore) ListSubmissions(ctx context.Context, filter AuditListFilter) (PaginatedSubmissions, error) {
	page := max(1, filter.Page)
	limit := filter.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	conditions := []string{"s.user_id = $1"}
	args := []any{filter.UserID}
	idx := 2

	if filter.FileType != "" {
		conditions = append(conditions, fmt.Sprintf("s.file_type = $%d", idx))
		args = append(args, filter.FileType)
		idx++
	}
	if filter.Status != "" {
		conditions = append(conditions, fmt.Sprintf("s.status = $%d", idx))
		args = append(args, filter.Status)
		idx++
	}
	if strings.TrimSpace(filter.Search) != "" {
		conditions = append(conditions, fmt.Sprintf("s.component_name ILIKE $%d", idx))
		args = append(args, "%"+strings.TrimSpace(filter.Search)+"%")
		idx++
	}
	whereClause := strings.Join(conditions, " AND ")

	var total int
	countSQL := fmt.Sprintf("SELECT COUNT(*) FROM submissions s WHERE %s", whereClause)
	if err := s.pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return PaginatedSubmissions{}, err
	}

	queryArgs := append(append([]any{}, args...), limit, offset)
	listSQL := fmt.Sprintf(`
		SELECT s.id, s.component_name, s.file_type, strings_trim_hash.source_hash, s.status, s.error_message, s.created_at,
		       r.overall_score, r.accessibility_score, r.best_practice_score, r.llm_provider_used, r.llm_model_used,
		       COALESCE((SELECT COUNT(*) FROM audit_issues ai WHERE ai.report_id = r.id), 0) AS issues_count
		FROM submissions s
		CROSS JOIN LATERAL (SELECT TRIM(s.source_hash) AS source_hash) strings_trim_hash
		LEFT JOIN audit_reports r ON r.submission_id = s.id
		WHERE %s
		ORDER BY s.created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereClause, idx, idx+1)

	rows, err := s.pool.Query(ctx, listSQL, queryArgs...)
	if err != nil {
		return PaginatedSubmissions{}, err
	}
	defer rows.Close()

	items := make([]SubmissionSummary, 0)
	for rows.Next() {
		var it SubmissionSummary
		if err := rows.Scan(
			&it.ID, &it.ComponentName, &it.FileType, &it.SourceHash, &it.Status, &it.ErrorMessage, &it.CreatedAt,
			&it.OverallScore, &it.AccessibilityScore, &it.BestPracticeScore, &it.LLMProviderUsed, &it.LLMModelUsed,
			&it.IssuesCount,
		); err != nil {
			return PaginatedSubmissions{}, err
		}
		items = append(items, it)
	}
	return PaginatedSubmissions{
		Items: items,
		Total: total,
		Page:  page,
		Limit: limit,
	}, rows.Err()
}

func (s *PostgresStore) SaveAuditReportWithIssues(ctx context.Context, report AuditReport, issues []AuditIssue) (AuditReport, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AuditReport{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	astJSON := report.ASTIRJSON
	if len(astJSON) == 0 {
		astJSON = json.RawMessage(`{}`)
	}

	var saved AuditReport
	err = tx.QueryRow(ctx, `
		INSERT INTO audit_reports (
			submission_id, llm_provider_used, llm_model_used,
			accessibility_score, best_practice_score, overall_score,
			summary_markdown, ast_ir_json, generated_test_code, test_framework, processing_time_ms,
			det_issue_count, det_confirmed_count, llm_extra_count
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		RETURNING id, submission_id, llm_provider_used, llm_model_used,
		          accessibility_score, best_practice_score, overall_score,
		          summary_markdown, ast_ir_json, generated_test_code, test_framework, processing_time_ms,
		          det_issue_count, det_confirmed_count, llm_extra_count, created_at
	`, report.SubmissionID, report.LLMProviderUsed, report.LLMModelUsed,
		report.AccessibilityScore, report.BestPracticeScore, report.OverallScore,
		report.SummaryMarkdown, astJSON, report.GeneratedTestCode, report.TestFramework, report.ProcessingTimeMs,
		report.DetIssueCount, report.DetConfirmedCount, report.LLMExtraCount,
	).Scan(
		&saved.ID, &saved.SubmissionID, &saved.LLMProviderUsed, &saved.LLMModelUsed,
		&saved.AccessibilityScore, &saved.BestPracticeScore, &saved.OverallScore,
		&saved.SummaryMarkdown, &saved.ASTIRJSON, &saved.GeneratedTestCode, &saved.TestFramework, &saved.ProcessingTimeMs,
		&saved.DetIssueCount, &saved.DetConfirmedCount, &saved.LLMExtraCount, &saved.CreatedAt,
	)
	if err != nil {
		return AuditReport{}, err
	}

	for _, iss := range issues {
		_, err := tx.Exec(ctx, `
			INSERT INTO audit_issues (
				report_id, category, severity, rule_code, title,
				line_start, line_end, code_snippet, suggested_fix, rationale, wcag_criterion
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		`, saved.ID, iss.Category, iss.Severity, iss.RuleCode, iss.Title,
			iss.LineStart, iss.LineEnd, iss.CodeSnippet, iss.SuggestedFix, iss.Rationale, iss.WCAGCriterion)
		if err != nil {
			return AuditReport{}, err
		}
	}

	if _, err := tx.Exec(ctx, `UPDATE submissions SET status = 'COMPLETED', error_message = NULL WHERE id = $1`, report.SubmissionID); err != nil {
		return AuditReport{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return AuditReport{}, err
	}
	return saved, nil
}

func (s *PostgresStore) GetAuditReportBySubmission(ctx context.Context, submissionID string) (*AuditReport, []AuditIssue, error) {
	var rep AuditReport
	err := s.pool.QueryRow(ctx, `
		SELECT id, submission_id, llm_provider_used, llm_model_used,
		       accessibility_score, best_practice_score, overall_score,
		       summary_markdown, ast_ir_json, generated_test_code, test_framework, processing_time_ms,
		       det_issue_count, det_confirmed_count, llm_extra_count, created_at
		FROM audit_reports
		WHERE submission_id = $1
	`, submissionID).Scan(
		&rep.ID, &rep.SubmissionID, &rep.LLMProviderUsed, &rep.LLMModelUsed,
		&rep.AccessibilityScore, &rep.BestPracticeScore, &rep.OverallScore,
		&rep.SummaryMarkdown, &rep.ASTIRJSON, &rep.GeneratedTestCode, &rep.TestFramework, &rep.ProcessingTimeMs,
		&rep.DetIssueCount, &rep.DetConfirmedCount, &rep.LLMExtraCount, &rep.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, report_id, category, severity, rule_code, title,
		       line_start, line_end, code_snippet, suggested_fix, rationale, wcag_criterion
		FROM audit_issues
		WHERE report_id = $1
		ORDER BY
			CASE severity
				WHEN 'critical' THEN 0
				WHEN 'high' THEN 1
				WHEN 'medium' THEN 2
				WHEN 'low' THEN 3
				ELSE 4
			END,
			COALESCE(line_start, 999999) ASC
	`, rep.ID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	issues := make([]AuditIssue, 0)
	for rows.Next() {
		var iss AuditIssue
		if err := rows.Scan(
			&iss.ID, &iss.ReportID, &iss.Category, &iss.Severity, &iss.RuleCode, &iss.Title,
			&iss.LineStart, &iss.LineEnd, &iss.CodeSnippet, &iss.SuggestedFix, &iss.Rationale, &iss.WCAGCriterion,
		); err != nil {
			return nil, nil, err
		}
		issues = append(issues, iss)
	}
	return &rep, issues, rows.Err()
}

func (s *PostgresStore) GetAnalyticsTrends(ctx context.Context, userID string) (AnalyticsTrends, error) {
	trends := AnalyticsTrends{
		ScoreTimeline:     make([]ScorePoint, 0),
		TopIssues:         make([]RecurringIssueStat, 0),
		SeverityBreakdown: map[string]int{"critical": 0, "high": 0, "medium": 0, "low": 0, "info": 0},
		ModelAgreement:    make([]ModelAgreementStat, 0),
	}

	err := s.pool.QueryRow(ctx, `
		SELECT
			COUNT(s.id) AS total_audits,
			COUNT(r.id) AS completed_audits,
			COALESCE(AVG(r.overall_score), 0),
			COALESCE(AVG(r.accessibility_score), 0),
			COALESCE(AVG(r.best_practice_score), 0)
		FROM submissions s
		LEFT JOIN audit_reports r ON r.submission_id = s.id AND s.status = 'COMPLETED'
		WHERE s.user_id = $1
	`, userID).Scan(
		&trends.TotalAudits,
		&trends.CompletedAudits,
		&trends.AvgOverallScore,
		&trends.AvgAccessibilityScore,
		&trends.AvgBestPracticeScore,
	)
	if err != nil {
		return trends, err
	}
	trends.AvgOverallScore = math.Round(trends.AvgOverallScore*10) / 10
	trends.AvgAccessibilityScore = math.Round(trends.AvgAccessibilityScore*10) / 10
	trends.AvgBestPracticeScore = math.Round(trends.AvgBestPracticeScore*10) / 10

	// Score timeline (last 30 completed audits in chronological order)
	tRows, err := s.pool.Query(ctx, `
		SELECT submission_id, component_name, overall_score, accessibility_score, best_practice_score, created_at
		FROM (
			SELECT s.id AS submission_id, s.component_name, r.overall_score, r.accessibility_score, r.best_practice_score, s.created_at
			FROM submissions s
			JOIN audit_reports r ON r.submission_id = s.id
			WHERE s.user_id = $1 AND s.status = 'COMPLETED'
			ORDER BY s.created_at DESC
			LIMIT 30
		) recent
		ORDER BY created_at ASC
	`, userID)
	if err != nil {
		return trends, err
	}
	defer tRows.Close()
	for tRows.Next() {
		var sp ScorePoint
		if err := tRows.Scan(&sp.SubmissionID, &sp.ComponentName, &sp.OverallScore, &sp.AccessibilityScore, &sp.BestPracticeScore, &sp.CreatedAt); err != nil {
			return trends, err
		}
		trends.ScoreTimeline = append(trends.ScoreTimeline, sp)
	}

	// Severity breakdown
	sRows, err := s.pool.Query(ctx, `
		SELECT ai.severity, COUNT(*)
		FROM audit_issues ai
		JOIN audit_reports r ON r.id = ai.report_id
		JOIN submissions s ON s.id = r.submission_id
		WHERE s.user_id = $1
		GROUP BY ai.severity
	`, userID)
	if err != nil {
		return trends, err
	}
	defer sRows.Close()
	for sRows.Next() {
		var sev string
		var cnt int
		if err := sRows.Scan(&sev, &cnt); err != nil {
			return trends, err
		}
		trends.SeverityBreakdown[sev] = cnt
	}

	// Agreement with the deterministic tree, per LLM model (audits that recorded tracking data)
	mRows, err := s.pool.Query(ctx, `
		SELECT r.llm_provider_used, r.llm_model_used,
		       COUNT(*),
		       COALESCE(SUM(r.det_issue_count), 0),
		       COALESCE(SUM(r.det_confirmed_count), 0),
		       COALESCE(AVG(r.llm_extra_count), 0)
		FROM audit_reports r
		JOIN submissions s ON s.id = r.submission_id
		WHERE s.user_id = $1 AND s.status = 'COMPLETED'
		  AND r.det_issue_count IS NOT NULL AND r.det_issue_count > 0
		GROUP BY r.llm_provider_used, r.llm_model_used
		ORDER BY COUNT(*) DESC, r.llm_model_used ASC
	`, userID)
	if err != nil {
		return trends, err
	}
	defer mRows.Close()
	for mRows.Next() {
		var st ModelAgreementStat
		if err := mRows.Scan(&st.Provider, &st.Model, &st.Audits, &st.TreeRuleTypes, &st.ConfirmedRuleTypes, &st.AvgExtraFindings); err != nil {
			return trends, err
		}
		if st.TreeRuleTypes > 0 {
			st.AgreementPct = math.Round(float64(st.ConfirmedRuleTypes)/float64(st.TreeRuleTypes)*1000) / 10
		}
		st.AvgExtraFindings = math.Round(st.AvgExtraFindings*10) / 10
		trends.ModelAgreement = append(trends.ModelAgreement, st)
	}

	// Top recurring rule violations
	iRows, err := s.pool.Query(ctx, `
		SELECT ai.rule_code, MAX(ai.title), MAX(ai.category), MAX(ai.severity), COUNT(*) AS cnt
		FROM audit_issues ai
		JOIN audit_reports r ON r.id = ai.report_id
		JOIN submissions s ON s.id = r.submission_id
		WHERE s.user_id = $1
		GROUP BY ai.rule_code
		ORDER BY cnt DESC, ai.rule_code ASC
		LIMIT 8
	`, userID)
	if err != nil {
		return trends, err
	}
	defer iRows.Close()
	for iRows.Next() {
		var st RecurringIssueStat
		if err := iRows.Scan(&st.RuleCode, &st.Title, &st.Category, &st.Severity, &st.Count); err != nil {
			return trends, err
		}
		trends.TopIssues = append(trends.TopIssues, st)
	}

	return trends, nil
}
