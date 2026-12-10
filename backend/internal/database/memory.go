package database

import (
	"context"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

type MemoryStore struct {
	mu          sync.RWMutex
	users       map[string]User
	llmConfigs  map[string]UserLLMConfig
	rules       map[string]RuleProfile
	submissions map[string]Submission
	reports     map[string]AuditReport  // keyed by submission_id
	issues      map[string][]AuditIssue // keyed by report_id
}

func NewMemoryStore() *MemoryStore {
	s := &MemoryStore{
		users:       make(map[string]User),
		llmConfigs:  make(map[string]UserLLMConfig),
		rules:       make(map[string]RuleProfile),
		submissions: make(map[string]Submission),
		reports:     make(map[string]AuditReport),
		issues:      make(map[string][]AuditIssue),
	}
	for _, p := range DefaultSystemRuleProfiles() {
		s.rules[p.ID] = p
	}
	return s
}

func (s *MemoryStore) Close() {}

func (s *MemoryStore) CreateUser(_ context.Context, fullName, email, passwordHash string) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	normEmail := strings.ToLower(strings.TrimSpace(email))
	for _, u := range s.users {
		if strings.EqualFold(u.Email, normEmail) {
			return User{}, ErrDuplicateUser
		}
	}

	now := time.Now().UTC()
	u := User{
		ID:           uuid.NewString(),
		FullName:     strings.TrimSpace(fullName),
		Email:        normEmail,
		PasswordHash: passwordHash,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	s.users[u.ID] = u
	return u, nil
}

func (s *MemoryStore) GetUserByEmail(_ context.Context, email string) (User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	normEmail := strings.ToLower(strings.TrimSpace(email))
	for _, u := range s.users {
		if strings.EqualFold(u.Email, normEmail) {
			return u, nil
		}
	}
	return User{}, ErrNotFound
}

func (s *MemoryStore) GetUserByID(_ context.Context, id string) (User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	u, ok := s.users[id]
	if !ok {
		return User{}, ErrNotFound
	}
	return u, nil
}

func (s *MemoryStore) ListLLMConfigs(_ context.Context, userID string) ([]UserLLMConfig, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]UserLLMConfig, 0)
	for _, c := range s.llmConfigs {
		if c.UserID == userID {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDefault != out[j].IsDefault {
			return out[i].IsDefault
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

func (s *MemoryStore) GetLLMConfig(_ context.Context, userID, configID string) (UserLLMConfig, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	c, ok := s.llmConfigs[configID]
	if !ok || c.UserID != userID {
		return UserLLMConfig{}, ErrNotFound
	}
	return c, nil
}

func (s *MemoryStore) GetDefaultLLMConfig(_ context.Context, userID string) (*UserLLMConfig, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var fallback *UserLLMConfig
	for _, c := range s.llmConfigs {
		if c.UserID == userID {
			copyCfg := c
			if c.IsDefault {
				return &copyCfg, nil
			}
			if fallback == nil || c.CreatedAt.After(fallback.CreatedAt) {
				fallback = &copyCfg
			}
		}
	}
	return fallback, nil
}

func (s *MemoryStore) CreateLLMConfig(_ context.Context, cfg UserLLMConfig) (UserLLMConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	cfg.ID = uuid.NewString()
	cfg.CreatedAt = time.Now().UTC()

	hasExisting := false
	for id, existing := range s.llmConfigs {
		if existing.UserID == cfg.UserID {
			hasExisting = true
			if cfg.IsDefault && existing.IsDefault {
				existing.IsDefault = false
				s.llmConfigs[id] = existing
			}
		}
	}
	if !hasExisting {
		cfg.IsDefault = true
	}

	s.llmConfigs[cfg.ID] = cfg
	return cfg, nil
}

func (s *MemoryStore) SetDefaultLLMConfig(_ context.Context, userID, configID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	target, ok := s.llmConfigs[configID]
	if !ok || target.UserID != userID {
		return ErrNotFound
	}
	for id, existing := range s.llmConfigs {
		if existing.UserID == userID {
			existing.IsDefault = (id == configID)
			s.llmConfigs[id] = existing
		}
	}
	return nil
}

func (s *MemoryStore) DeleteLLMConfig(_ context.Context, userID, configID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	c, ok := s.llmConfigs[configID]
	if !ok || c.UserID != userID {
		return ErrNotFound
	}
	delete(s.llmConfigs, configID)
	return nil
}

func (s *MemoryStore) ListRuleProfiles(_ context.Context, userID string) ([]RuleProfile, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]RuleProfile, 0)
	for _, p := range s.rules {
		if p.UserID == nil || *p.UserID == userID {
			p.IsBuiltin = (p.UserID == nil)
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsBuiltin != out[j].IsBuiltin {
			return out[i].IsBuiltin
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (s *MemoryStore) GetRuleProfile(_ context.Context, userID, profileID string) (RuleProfile, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	p, ok := s.rules[profileID]
	if !ok {
		return RuleProfile{}, ErrNotFound
	}
	if p.UserID != nil && *p.UserID != userID {
		return RuleProfile{}, ErrNotFound
	}
	p.IsBuiltin = (p.UserID == nil)
	return p, nil
}

func (s *MemoryStore) CreateRuleProfile(_ context.Context, profile RuleProfile) (RuleProfile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	profile.ID = uuid.NewString()
	profile.CreatedAt = time.Now().UTC()
	profile.IsBuiltin = (profile.UserID == nil)
	s.rules[profile.ID] = profile
	return profile, nil
}

func (s *MemoryStore) DeleteRuleProfile(_ context.Context, userID, profileID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	p, ok := s.rules[profileID]
	if !ok {
		return ErrNotFound
	}
	if p.UserID == nil {
		return ErrForbidden
	}
	if *p.UserID != userID {
		return ErrNotFound
	}
	delete(s.rules, profileID)
	return nil
}

func (s *MemoryStore) CreateSubmission(_ context.Context, sub Submission) (Submission, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if sub.ID == "" {
		sub.ID = uuid.NewString()
	}
	if sub.Status == "" {
		sub.Status = "PENDING"
	}
	sub.CreatedAt = time.Now().UTC()
	s.submissions[sub.ID] = sub
	return sub, nil
}

func (s *MemoryStore) UpdateSubmissionStatus(_ context.Context, submissionID, status string, errMsg *string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	sub, ok := s.submissions[submissionID]
	if !ok {
		return ErrNotFound
	}
	sub.Status = status
	sub.ErrorMessage = errMsg
	s.submissions[submissionID] = sub
	return nil
}

func (s *MemoryStore) GetSubmission(_ context.Context, userID, submissionID string) (Submission, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	sub, ok := s.submissions[submissionID]
	if !ok || sub.UserID != userID {
		return Submission{}, ErrNotFound
	}
	return sub, nil
}

func (s *MemoryStore) ListSubmissions(_ context.Context, filter AuditListFilter) (PaginatedSubmissions, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	page := max(1, filter.Page)
	limit := filter.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	searchLower := strings.ToLower(strings.TrimSpace(filter.Search))

	matched := make([]SubmissionSummary, 0)
	for _, sub := range s.submissions {
		if sub.UserID != filter.UserID {
			continue
		}
		if filter.FileType != "" && sub.FileType != filter.FileType {
			continue
		}
		if filter.Status != "" && sub.Status != filter.Status {
			continue
		}
		if searchLower != "" && !strings.Contains(strings.ToLower(sub.ComponentName), searchLower) {
			continue
		}

		item := SubmissionSummary{
			ID:            sub.ID,
			ComponentName: sub.ComponentName,
			FileType:      sub.FileType,
			SourceHash:    sub.SourceHash,
			Status:        sub.Status,
			ErrorMessage:  sub.ErrorMessage,
			CreatedAt:     sub.CreatedAt,
		}
		if rep, hasRep := s.reports[sub.ID]; hasRep {
			o := rep.OverallScore
			a := rep.AccessibilityScore
			b := rep.BestPracticeScore
			prov := rep.LLMProviderUsed
			mod := rep.LLMModelUsed
			item.OverallScore = &o
			item.AccessibilityScore = &a
			item.BestPracticeScore = &b
			item.LLMProviderUsed = &prov
			item.LLMModelUsed = &mod
			item.IssuesCount = len(s.issues[rep.ID])
		}
		matched = append(matched, item)
	}

	sort.Slice(matched, func(i, j int) bool {
		return matched[i].CreatedAt.After(matched[j].CreatedAt)
	})

	total := len(matched)
	start := (page - 1) * limit
	if start >= total {
		return PaginatedSubmissions{Items: []SubmissionSummary{}, Total: total, Page: page, Limit: limit}, nil
	}
	end := min(total, start+limit)
	return PaginatedSubmissions{
		Items: matched[start:end],
		Total: total,
		Page:  page,
		Limit: limit,
	}, nil
}

func (s *MemoryStore) SaveAuditReportWithIssues(_ context.Context, report AuditReport, issues []AuditIssue) (AuditReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	sub, ok := s.submissions[report.SubmissionID]
	if !ok {
		return AuditReport{}, ErrNotFound
	}
	report.ID = uuid.NewString()
	report.CreatedAt = time.Now().UTC()
	s.reports[report.SubmissionID] = report

	savedIssues := make([]AuditIssue, 0, len(issues))
	for _, iss := range issues {
		iss.ID = uuid.NewString()
		iss.ReportID = report.ID
		savedIssues = append(savedIssues, iss)
	}
	s.issues[report.ID] = savedIssues

	sub.Status = "COMPLETED"
	sub.ErrorMessage = nil
	s.submissions[sub.ID] = sub

	return report, nil
}

func (s *MemoryStore) GetAuditReportBySubmission(_ context.Context, submissionID string) (*AuditReport, []AuditIssue, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rep, ok := s.reports[submissionID]
	if !ok {
		return nil, nil, nil
	}
	copyRep := rep
	issList := append([]AuditIssue{}, s.issues[rep.ID]...)
	return &copyRep, issList, nil
}

func (s *MemoryStore) GetAnalyticsTrends(_ context.Context, userID string) (AnalyticsTrends, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	trends := AnalyticsTrends{
		ScoreTimeline:     make([]ScorePoint, 0),
		TopIssues:         make([]RecurringIssueStat, 0),
		SeverityBreakdown: map[string]int{"critical": 0, "high": 0, "medium": 0, "low": 0, "info": 0},
		ModelAgreement:    make([]ModelAgreementStat, 0),
	}

	var sumOverall, sumA11y, sumBP int
	ruleAgg := make(map[string]*RecurringIssueStat)
	type modelKey struct{ provider, model string }
	modelAgg := make(map[modelKey]*ModelAgreementStat)
	modelExtra := make(map[modelKey]int)

	for _, sub := range s.submissions {
		if sub.UserID != userID {
			continue
		}
		trends.TotalAudits++
		if rep, ok := s.reports[sub.ID]; ok && sub.Status == "COMPLETED" {
			trends.CompletedAudits++
			sumOverall += rep.OverallScore
			sumA11y += rep.AccessibilityScore
			sumBP += rep.BestPracticeScore
			trends.ScoreTimeline = append(trends.ScoreTimeline, ScorePoint{
				SubmissionID:       sub.ID,
				ComponentName:      sub.ComponentName,
				OverallScore:       rep.OverallScore,
				AccessibilityScore: rep.AccessibilityScore,
				BestPracticeScore:  rep.BestPracticeScore,
				CreatedAt:          sub.CreatedAt,
			})
			if rep.DetIssueCount != nil && *rep.DetIssueCount > 0 {
				key := modelKey{rep.LLMProviderUsed, rep.LLMModelUsed}
				ma, exists := modelAgg[key]
				if !exists {
					ma = &ModelAgreementStat{Provider: key.provider, Model: key.model}
					modelAgg[key] = ma
				}
				ma.Audits++
				ma.TreeRuleTypes += *rep.DetIssueCount
				if rep.DetConfirmedCount != nil {
					ma.ConfirmedRuleTypes += *rep.DetConfirmedCount
				}
				if rep.LLMExtraCount != nil {
					modelExtra[key] += *rep.LLMExtraCount
				}
			}
			for _, iss := range s.issues[rep.ID] {
				trends.SeverityBreakdown[iss.Severity]++
				stat, exists := ruleAgg[iss.RuleCode]
				if !exists {
					stat = &RecurringIssueStat{
						RuleCode: iss.RuleCode,
						Title:    iss.Title,
						Category: iss.Category,
						Severity: iss.Severity,
					}
					ruleAgg[iss.RuleCode] = stat
				}
				stat.Count++
			}
		}
	}

	for key, ma := range modelAgg {
		if ma.TreeRuleTypes > 0 {
			ma.AgreementPct = math.Round(float64(ma.ConfirmedRuleTypes)/float64(ma.TreeRuleTypes)*1000) / 10
		}
		ma.AvgExtraFindings = math.Round(float64(modelExtra[key])/float64(ma.Audits)*10) / 10
		trends.ModelAgreement = append(trends.ModelAgreement, *ma)
	}
	sort.Slice(trends.ModelAgreement, func(i, j int) bool {
		if trends.ModelAgreement[i].Audits != trends.ModelAgreement[j].Audits {
			return trends.ModelAgreement[i].Audits > trends.ModelAgreement[j].Audits
		}
		return trends.ModelAgreement[i].Model < trends.ModelAgreement[j].Model
	})

	if trends.CompletedAudits > 0 {
		n := float64(trends.CompletedAudits)
		trends.AvgOverallScore = math.Round((float64(sumOverall)/n)*10) / 10
		trends.AvgAccessibilityScore = math.Round((float64(sumA11y)/n)*10) / 10
		trends.AvgBestPracticeScore = math.Round((float64(sumBP)/n)*10) / 10
	}

	sort.Slice(trends.ScoreTimeline, func(i, j int) bool {
		return trends.ScoreTimeline[i].CreatedAt.Before(trends.ScoreTimeline[j].CreatedAt)
	})
	if len(trends.ScoreTimeline) > 30 {
		trends.ScoreTimeline = trends.ScoreTimeline[len(trends.ScoreTimeline)-30:]
	}

	for _, st := range ruleAgg {
		trends.TopIssues = append(trends.TopIssues, *st)
	}
	sort.Slice(trends.TopIssues, func(i, j int) bool {
		if trends.TopIssues[i].Count != trends.TopIssues[j].Count {
			return trends.TopIssues[i].Count > trends.TopIssues[j].Count
		}
		return trends.TopIssues[i].RuleCode < trends.TopIssues[j].RuleCode
	})
	if len(trends.TopIssues) > 8 {
		trends.TopIssues = trends.TopIssues[:8]
	}

	return trends, nil
}
