package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/comp-lens/backend/internal/database"
)

type Exporter struct {
	gotenbergURL string
	httpClient   *http.Client
	tmpl         *template.Template
}

type reportTemplateData struct {
	Submission  database.Submission
	Report      database.AuditReport
	Issues      []database.AuditIssue
	GeneratedAt string

	Groups         []issueGroup
	SeverityCounts []severityCount
	Notes          []string
	DoesNotCompile bool
}

type numberedIssue struct {
	database.AuditIssue
	Number int
}

type issueGroup struct {
	Label  string
	Issues []numberedIssue
}

type severityCount struct {
	Name  string
	Count int
}

var severityOrder = []string{"critical", "high", "medium", "low", "info"}

// groupIssues orders findings by category and then severity, numbering them across groups
// so the overview table and the detail cards can refer to the same item.
func groupIssues(issues []database.AuditIssue) []issueGroup {
	categories := []struct{ id, label string }{
		{"compilation_error", "Compilation errors"},
		{"accessibility", "Accessibility"},
		{"best_practice", "Vue & TypeScript"},
		{"style", "Styles"},
	}
	groups := make([]issueGroup, 0, len(categories))
	number := 0
	for _, c := range categories {
		group := issueGroup{Label: c.label}
		for _, severity := range severityOrder {
			for _, issue := range issues {
				if issue.Category == c.id && issue.Severity == severity {
					number++
					group.Issues = append(group.Issues, numberedIssue{AuditIssue: issue, Number: number})
				}
			}
		}
		if len(group.Issues) > 0 {
			groups = append(groups, group)
		}
	}
	return groups
}

func countSeverities(issues []database.AuditIssue) []severityCount {
	counts := make([]severityCount, 0, len(severityOrder))
	for _, severity := range severityOrder {
		n := 0
		for _, issue := range issues {
			if issue.Severity == severity {
				n++
			}
		}
		counts = append(counts, severityCount{Name: severity, Count: n})
	}
	return counts
}

// reviewerNotes returns free-form model commentary. Generated summaries only repeat the
// scores already shown in the report, so they are dropped.
func reviewerNotes(summary string) []string {
	var lines []string
	for _, line := range strings.Split(summary, "\n") {
		if !strings.HasPrefix(line, ">") {
			lines = append(lines, strings.TrimLeft(line, "# "))
		}
	}
	body := strings.Join(lines, "\n")
	if strings.Contains(body, "**Quality Gate Status:**") || strings.Contains(body, "Compilation Failed") {
		return nil
	}
	body = strings.NewReplacer("**", "", "`", "").Replace(body)
	var notes []string
	for _, paragraph := range strings.Split(body, "\n\n") {
		if p := strings.TrimSpace(paragraph); p != "" {
			notes = append(notes, p)
		}
	}
	return notes
}

func NewExporter(gotenbergURL string, templatePath string) (*Exporter, error) {
	funcMap := template.FuncMap{
		"plain": func(text string) string { return strings.ReplaceAll(text, "`", "") },
		"scoreClass": func(score int) string {
			if score >= 85 {
				return "score-pass"
			}
			if score >= 60 {
				return "score-warn"
			}
			return "score-fail"
		},
		"derefInt": func(p *int) int {
			if p == nil {
				return 0
			}
			return *p
		},
		"derefStr": func(p *string) string {
			if p == nil {
				return ""
			}
			return *p
		},
	}

	candidates := []string{
		templatePath,
		"internal/templates/report.html",
		filepath.Join("..", "templates", "report.html"),
		filepath.Join("..", "..", "internal", "templates", "report.html"),
	}

	var rawHTML []byte
	var readErr error
	for _, path := range candidates {
		if path == "" {
			continue
		}
		rawHTML, readErr = os.ReadFile(path)
		if readErr == nil {
			break
		}
	}
	if len(rawHTML) == 0 {
		return nil, fmt.Errorf("load report.html template: %w", readErr)
	}

	tmpl, err := template.New("report.html").Funcs(funcMap).Parse(string(rawHTML))
	if err != nil {
		return nil, fmt.Errorf("parse report.html template: %w", err)
	}

	transport := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   3 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
	}

	return &Exporter{
		gotenbergURL: strings.TrimRight(gotenbergURL, "/"),
		httpClient: &http.Client{
			Timeout:   45 * time.Second,
			Transport: transport,
		},
		tmpl: tmpl,
	}, nil
}

func (e *Exporter) RenderHTML(sub database.Submission, rep database.AuditReport, issues []database.AuditIssue) ([]byte, error) {
	var buf bytes.Buffer
	data := reportTemplateData{
		Submission:  sub,
		Report:      rep,
		Issues:      issues,
		GeneratedAt: time.Now().UTC().Format("2006-01-02 15:04 UTC"),

		Groups:         groupIssues(issues),
		SeverityCounts: countSeverities(issues),
		Notes:          reviewerNotes(rep.SummaryMarkdown),
	}
	for _, issue := range issues {
		if issue.Category == "compilation_error" {
			data.DoesNotCompile = true
		}
	}
	if err := e.tmpl.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("execute report template: %w", err)
	}
	return buf.Bytes(), nil
}

func (e *Exporter) RenderPDF(ctx context.Context, htmlBytes []byte) ([]byte, error) {
	pdfBytes, gotenbergErr := e.renderViaGotenberg(ctx, htmlBytes)
	if gotenbergErr == nil {
		return pdfBytes, nil
	}

	// When running locally without Docker (Gotenberg sidecar offline), fall back to local Headless Chromium / Edge
	localPDF, localErr := renderViaLocalChromium(ctx, htmlBytes)
	if localErr == nil {
		log.Printf("[exporter] Gotenberg unreachable (%v); rendered A4 PDF via local headless Chromium", gotenbergErr)
		return localPDF, nil
	}

	return nil, fmt.Errorf("gotenberg error (%v); local headless browser fallback error (%v)", gotenbergErr, localErr)
}

func (e *Exporter) renderViaGotenberg(ctx context.Context, htmlBytes []byte) ([]byte, error) {
	if e.gotenbergURL == "" {
		return nil, errors.New("gotenberg URL is empty")
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	part, err := writer.CreateFormFile("files", "index.html")
	if err != nil {
		return nil, fmt.Errorf("create multipart index.html: %w", err)
	}
	if _, err := part.Write(htmlBytes); err != nil {
		return nil, err
	}
	_ = writer.WriteField("printBackground", "true")
	_ = writer.WriteField("preferCssPageSize", "true")
	if err := writer.Close(); err != nil {
		return nil, err
	}

	endpoint := e.gotenbergURL + "/forms/chromium/convert/html"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := e.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("call gotenberg (%s): %w", endpoint, err)
	}
	defer resp.Body.Close()

	pdfBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("gotenberg HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(pdfBytes)))
	}
	return pdfBytes, nil
}

func discoverChromiumBinary() (string, error) {
	pathNames := []string{
		"google-chrome",
		"google-chrome-stable",
		"chromium",
		"chromium-browser",
		"chrome",
		"msedge",
	}
	for _, name := range pathNames {
		if p, err := exec.LookPath(name); err == nil && p != "" {
			return p, nil
		}
	}

	var osCandidates []string
	switch runtime.GOOS {
	case "windows":
		osCandidates = []string{
			filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(os.Getenv("ProgramFiles(x86)"), "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(os.Getenv("LOCALAPPDATA"), "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
		}
	case "darwin":
		osCandidates = []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
		}
	default:
		osCandidates = []string{
			"/usr/bin/google-chrome",
			"/usr/bin/chromium",
			"/usr/bin/chromium-browser",
		}
	}

	for _, candidate := range osCandidates {
		if candidate == "" {
			continue
		}
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
	}

	return "", errors.New("no Chromium/Chrome/Edge binary found; start Gotenberg container (`docker compose up gotenberg`) or install Chrome/Edge")
}

func filePathToFileURL(absPath string) string {
	slashed := filepath.ToSlash(absPath)
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	u := url.URL{
		Scheme: "file",
		Path:   slashed,
	}
	return u.String()
}

func renderViaLocalChromium(ctx context.Context, htmlBytes []byte) ([]byte, error) {
	binPath, err := discoverChromiumBinary()
	if err != nil {
		return nil, err
	}

	tmpDir, err := os.MkdirTemp("", "complens-pdf-*")
	if err != nil {
		return nil, fmt.Errorf("create temp pdf dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	htmlPath := filepath.Join(tmpDir, "report.html")
	pdfPath := filepath.Join(tmpDir, "report.pdf")
	profileDir := filepath.Join(tmpDir, "profile")

	if err := os.WriteFile(htmlPath, htmlBytes, 0o600); err != nil {
		return nil, fmt.Errorf("write temp html: %w", err)
	}

	cmdCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	args := []string{
		"--headless",
		"--disable-gpu",
		"--no-sandbox",
		"--no-first-run",
		"--no-default-browser-check",
		"--no-pdf-header-footer",
		"--user-data-dir=" + profileDir,
		"--print-to-pdf=" + pdfPath,
		filePathToFileURL(htmlPath),
	}

	cmd := exec.CommandContext(cmdCtx, binPath, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if runErr := cmd.Run(); runErr != nil {
		// Chromium sometimes exits non-zero on minor GPU warnings even after writing valid PDF; check output file first
		if _, statErr := os.Stat(pdfPath); statErr != nil {
			return nil, fmt.Errorf("chromium headless print failed (%v): %s", runErr, strings.TrimSpace(stderr.String()))
		}
	}

	pdfBytes, err := os.ReadFile(pdfPath)
	if err != nil || len(pdfBytes) == 0 {
		return nil, fmt.Errorf("read generated pdf failed: %w", err)
	}
	return pdfBytes, nil
}
