package services

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/comp-lens/backend/internal/database"
)

type ProgressEvent struct {
	SubmissionID string `json:"submission_id"`
	Stage        string `json:"stage"`
	Status       string `json:"status"`
	Percent      int    `json:"percent"`
	Message      string `json:"message"`
	Error        string `json:"error,omitempty"`
	Timestamp    string `json:"timestamp"`
}

type SSEHub struct {
	mu          sync.RWMutex
	subscribers map[string]map[chan ProgressEvent]struct{}
	lastEvent   map[string]ProgressEvent
}

func NewSSEHub() *SSEHub {
	return &SSEHub{
		subscribers: make(map[string]map[chan ProgressEvent]struct{}),
		lastEvent:   make(map[string]ProgressEvent),
	}
}

func (h *SSEHub) Publish(evt ProgressEvent) {
	evt.Timestamp = time.Now().UTC().Format(time.RFC3339)

	h.mu.Lock()
	h.lastEvent[evt.SubmissionID] = evt
	subs := h.subscribers[evt.SubmissionID]
	for ch := range subs {
		select {
		case ch <- evt:
		default:
		}
	}
	h.mu.Unlock()
}

func (h *SSEHub) Subscribe(submissionID string) (chan ProgressEvent, func()) {
	ch := make(chan ProgressEvent, 128)

	h.mu.Lock()
	if _, ok := h.subscribers[submissionID]; !ok {
		h.subscribers[submissionID] = make(map[chan ProgressEvent]struct{})
	}
	h.subscribers[submissionID][ch] = struct{}{}
	if prev, hasPrev := h.lastEvent[submissionID]; hasPrev {
		ch <- prev
	}
	h.mu.Unlock()

	unsubscribe := func() {
		h.mu.Lock()
		if subs, ok := h.subscribers[submissionID]; ok {
			delete(subs, ch)
			if len(subs) == 0 {
				delete(h.subscribers, submissionID)
			}
		}
		h.mu.Unlock()
		close(ch)
	}
	return ch, unsubscribe
}

type AuditJob struct {
	Submission  database.Submission
	RuleProfile RuleProfilePayload
	LLMConfig   LLMRuntimeConfigPayload
}

type AuditRunner struct {
	store    database.Store
	analyzer AnalyzerClient
	hub      *SSEHub
	timeout  time.Duration
}

func NewAuditRunner(store database.Store, analyzer AnalyzerClient, hub *SSEHub, timeout time.Duration) *AuditRunner {
	if timeout <= 0 {
		timeout = 600 * time.Second
	}
	return &AuditRunner{
		store:    store,
		analyzer: analyzer,
		hub:      hub,
		timeout:  timeout,
	}
}

func (r *AuditRunner) Hub() *SSEHub {
	return r.hub
}

func (r *AuditRunner) Enqueue(job AuditJob) {
	r.hub.Publish(ProgressEvent{
		SubmissionID: job.Submission.ID,
		Stage:        "INITIALIZING",
		Status:       "PENDING",
		Percent:      5,
		Message:      "Audit request registered — allocating analysis worker...",
	})

	go r.runJob(job)
}

func mapStageToDBStatus(stage string) string {
	switch stage {
	case "INITIALIZING":
		return "PENDING"
	case "PARSING", "STATIC_PRECHECK":
		return "PARSING"
	default:
		return "ANALYZING"
	}
}

func (r *AuditRunner) runJob(job AuditJob) {
	ctx, cancel := context.WithTimeout(context.Background(), r.timeout)
	defer cancel()

	subID := job.Submission.ID
	reqPayload := AnalyzeRequestPayload{
		ComponentName: job.Submission.ComponentName,
		FileType:      job.Submission.FileType,
		SourceCode:    job.Submission.SourceCode,
		RuleProfile:   job.RuleProfile,
		LLMConfig:     job.LLMConfig,
	}

	var resp *AnalyzeResponsePayload
	var err error

	if streamer, ok := r.analyzer.(StreamingAnalyzerClient); ok {
		lastDBStatus := "PENDING"
		resp, err = streamer.AnalyzeStream(ctx, reqPayload, func(stage string, percent int, message string) {
			dbStatus := mapStageToDBStatus(stage)
			if dbStatus != lastDBStatus {
				lastDBStatus = dbStatus
				_ = r.store.UpdateSubmissionStatus(ctx, subID, dbStatus, nil)
			}
			r.hub.Publish(ProgressEvent{
				SubmissionID: subID,
				Stage:        stage,
				Status:       dbStatus,
				Percent:      percent,
				Message:      message,
			})
		})
	} else {
		_ = r.store.UpdateSubmissionStatus(ctx, subID, "PARSING", nil)
		r.hub.Publish(ProgressEvent{
			SubmissionID: subID,
			Stage:        "PARSING",
			Status:       "PARSING",
			Percent:      25,
			Message:      "Splitting SFC blocks and building Tree-sitter AST Intermediate Representation...",
		})

		_ = r.store.UpdateSubmissionStatus(ctx, subID, "ANALYZING", nil)
		r.hub.Publish(ProgressEvent{
			SubmissionID: subID,
			Stage:        "WCAG_AUDIT",
			Status:       "ANALYZING",
			Percent:      55,
			Message:      "Executing WCAG 2.1 accessibility checks, best-practice rules, and unit test synthesis...",
		})
		resp, err = r.analyzer.Analyze(ctx, reqPayload)
	}

	if err != nil {
		errStr := err.Error()
		log.Printf("[audit-runner] submission %s failed: %v", subID, err)
		_ = r.store.UpdateSubmissionStatus(ctx, subID, "FAILED", &errStr)
		r.hub.Publish(ProgressEvent{
			SubmissionID: subID,
			Stage:        "FAILED",
			Status:       "FAILED",
			Percent:      100,
			Message:      "Audit execution terminated with an error.",
			Error:        errStr,
		})
		return
	}

	r.hub.Publish(ProgressEvent{
		SubmissionID: subID,
		Stage:        "FINALIZING",
		Status:       "ANALYZING",
		Percent:      96,
		Message:      "Persisting normalized audit findings and unit test specification to database...",
	})

	issues := make([]database.AuditIssue, 0, len(resp.Issues))
	for _, item := range resp.Issues {
		issues = append(issues, database.AuditIssue{
			Category:      item.Category,
			Severity:      item.Severity,
			RuleCode:      item.RuleCode,
			Title:         item.Title,
			LineStart:     item.LineStart,
			LineEnd:       item.LineEnd,
			CodeSnippet:   item.CodeSnippet,
			SuggestedFix:  item.SuggestedFix,
			Rationale:     item.Rationale,
			WCAGCriterion: item.WCAGCriterion,
		})
	}

	report := database.AuditReport{
		SubmissionID:       subID,
		LLMProviderUsed:    resp.LLMProviderUsed,
		LLMModelUsed:       resp.LLMModelUsed,
		AccessibilityScore: resp.AccessibilityScore,
		BestPracticeScore:  resp.BestPracticeScore,
		OverallScore:       resp.OverallScore,
		SummaryMarkdown:    resp.SummaryMarkdown,
		ASTIRJSON:          resp.ASTIR,
		GeneratedTestCode:  resp.GeneratedTestCode,
		TestFramework:      resp.TestFramework,
		ProcessingTimeMs:   resp.ProcessingTimeMs,
		DetIssueCount:      resp.DetIssueCount,
		DetConfirmedCount:  resp.DetConfirmedCount,
		LLMExtraCount:      resp.LLMExtraCount,
	}

	r.hub.Publish(ProgressEvent{
		SubmissionID: subID,
		Stage:        "PERSISTING",
		Status:       "ANALYZING",
		Percent:      98,
		Message:      "Saving compliance report, issues and generated test spec...",
	})
	if _, saveErr := r.store.SaveAuditReportWithIssues(ctx, report, issues); saveErr != nil {
		errStr := saveErr.Error()
		log.Printf("[audit-runner] saving report for %s failed: %v", subID, saveErr)
		_ = r.store.UpdateSubmissionStatus(ctx, subID, "FAILED", &errStr)
		r.hub.Publish(ProgressEvent{
			SubmissionID: subID,
			Stage:        "FAILED",
			Status:       "FAILED",
			Percent:      100,
			Message:      "Failed to persist audit report.",
			Error:        errStr,
		})
		return
	}

	r.hub.Publish(ProgressEvent{
		SubmissionID: subID,
		Stage:        "COMPLETED",
		Status:       "COMPLETED",
		Percent:      100,
		Message:      "Audit pipeline completed — compliance report ready.",
	})
}
