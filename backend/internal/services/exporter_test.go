package services_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/comp-lens/backend/internal/database"
	"github.com/comp-lens/backend/internal/services"
)

func TestExporterLocalFallbackWhenGotenbergOffline(t *testing.T) {
	// Point to an unused local port so Gotenberg fails immediately and triggers local Chromium fallback
	exp, err := services.NewExporter("http://127.0.0.1:19999", "")
	if err != nil {
		t.Fatalf("NewExporter failed: %v", err)
	}

	htmlBytes, err := exp.RenderHTML(
		database.Submission{
			ComponentName: "CheckoutCard.vue",
			FileType:      "vue_sfc",
		},
		database.AuditReport{
			ID:                 "rep-test-1",
			LLMProviderUsed:    "ollama",
			LLMModelUsed:       "qwen2.5-coder:7b",
			OverallScore:       74,
			AccessibilityScore: 68,
			BestPracticeScore:  82,
			SummaryMarkdown:    "### Summary\nVerified PDF fallback.",
			GeneratedTestCode:  "describe('CheckoutCard', () => {})",
			TestFramework:      "vitest",
			ProcessingTimeMs:   120,
		},
		nil,
	)
	if err != nil {
		t.Fatalf("RenderHTML failed: %v", err)
	}

	pdfBytes, err := exp.RenderPDF(context.Background(), htmlBytes)
	if err != nil {
		t.Skipf("Skipping local Chromium PDF assertion if no browser installed: %v", err)
	}
	if !bytes.HasPrefix(pdfBytes, []byte("%PDF-")) {
		t.Fatalf("expected valid %%PDF- header, got %q", pdfBytes[:min(16, len(pdfBytes))])
	}
}
