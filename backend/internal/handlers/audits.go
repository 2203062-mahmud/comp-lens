package handlers

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/comp-lens/backend/internal/crypto"
	"github.com/comp-lens/backend/internal/database"
	"github.com/comp-lens/backend/internal/middleware"
	"github.com/comp-lens/backend/internal/services"
	"github.com/gin-gonic/gin"
)

const maxSourceSizeBytes = 512 * 1024 // 512 KB

type ephemeralLLMInput struct {
	ProviderType string `json:"provider_type"`
	ProviderName string `json:"provider_name"`
	BaseURL      string `json:"base_url"`
	ModelName    string `json:"model_name"`
	APIKey       string `json:"api_key"`
}

type submitAuditJSONRequest struct {
	ComponentName string             `json:"component_name"`
	FileType      string             `json:"file_type"`
	SourceCode    string             `json:"source_code"`
	RuleProfileID string             `json:"rule_profile_id"`
	LLMConfigID   string             `json:"llm_config_id"`
	EphemeralLLM  *ephemeralLLMInput `json:"ephemeral_llm"`
}

func inferFileType(filename, explicit string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(explicit)) {
	case "vue_sfc", "vue":
		return "vue_sfc", nil
	case "typescript", "ts":
		return "typescript", nil
	case "scss", "css":
		return "scss", nil
	}

	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
	switch ext {
	case ".vue":
		return "vue_sfc", nil
	case ".ts":
		return "typescript", nil
	case ".scss", ".css":
		return "scss", nil
	default:
		return "", errors.New("unsupported file extension: only .vue, .ts, and .scss are supported")
	}
}

// CheckSource detects the language of the code and returns any compile-level errors.
func (h *APIHandler) CheckSource(c *gin.Context) {
	var req services.SourceCheckPayload
	// JSON escaping can grow the body well past the source size, so allow headroom.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4*maxSourceSizeBytes)
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.SourceCode) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "source_code is required"})
		return
	}
	if len(req.SourceCode) > maxSourceSizeBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "source_code exceeds 512 KB limit"})
		return
	}
	checker, ok := h.deps.Analyzer.(services.SourceChecker)
	if !ok {
		c.JSON(http.StatusNotImplemented, gin.H{"error": "code checking is not available"})
		return
	}
	result, err := checker.CheckSource(c.Request.Context(), req)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "code check service is unreachable"})
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *APIHandler) SubmitAudit(c *gin.Context) {
	userID := c.GetString(middleware.ContextUserIDKey)

	var componentName, rawFileType, sourceCode, ruleProfileID, llmConfigID string
	var ephLLM *ephemeralLLMInput

	contentType := c.ContentType()
	if strings.HasPrefix(contentType, "multipart/form-data") {
		fileHeader, err := c.FormFile("file")
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "missing 'file' upload field"})
			return
		}
		if fileHeader.Size > maxSourceSizeBytes {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "component file exceeds 512 KB limit"})
			return
		}
		f, err := fileHeader.Open()
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "failed to read uploaded file"})
			return
		}
		defer f.Close()
		rawBytes, err := io.ReadAll(io.LimitReader(f, maxSourceSizeBytes+1))
		if err != nil || len(rawBytes) > maxSourceSizeBytes {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "component file exceeds 512 KB limit"})
			return
		}
		componentName = filepath.Base(fileHeader.Filename)
		if customName := strings.TrimSpace(c.PostForm("component_name")); customName != "" {
			componentName = customName
		}
		rawFileType = c.PostForm("file_type")
		sourceCode = string(rawBytes)
		ruleProfileID = strings.TrimSpace(c.PostForm("rule_profile_id"))
		llmConfigID = strings.TrimSpace(c.PostForm("llm_config_id"))
		if provType := strings.TrimSpace(c.PostForm("provider_type")); provType != "" {
			ephLLM = &ephemeralLLMInput{
				ProviderType: provType,
				ProviderName: c.PostForm("provider_name"),
				BaseURL:      c.PostForm("base_url"),
				ModelName:    c.PostForm("model_name"),
				APIKey:       c.PostForm("api_key"),
			}
		}
	} else {
		var req submitAuditJSONRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid audit submission payload"})
			return
		}
		componentName = strings.TrimSpace(req.ComponentName)
		rawFileType = req.FileType
		sourceCode = req.SourceCode
		ruleProfileID = strings.TrimSpace(req.RuleProfileID)
		llmConfigID = strings.TrimSpace(req.LLMConfigID)
		ephLLM = req.EphemeralLLM
	}

	if componentName == "" {
		componentName = "UntitledComponent.vue"
	}
	if strings.TrimSpace(sourceCode) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "source_code cannot be empty"})
		return
	}
	if len(sourceCode) > maxSourceSizeBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "source_code exceeds 512 KB limit"})
		return
	}

	fileType, err := inferFileType(componentName, rawFileType)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Resolve Rule Profile (fallback to built-in Strict Vue 3 + WCAG AA)
	var resolvedProfile database.RuleProfile
	var profileIDPtr *string
	if ruleProfileID != "" {
		prof, pErr := h.deps.Store.GetRuleProfile(c.Request.Context(), userID, ruleProfileID)
		if pErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "selected rule_profile_id not found"})
			return
		}
		resolvedProfile = prof
		profileIDPtr = &prof.ID
	} else {
		builtins := database.DefaultSystemRuleProfiles()
		resolvedProfile = builtins[0]
		allProfiles, _ := h.deps.Store.ListRuleProfiles(c.Request.Context(), userID)
		if len(allProfiles) > 0 {
			resolvedProfile = allProfiles[0]
			profileIDPtr = &resolvedProfile.ID
		}
	}

	// Resolve Runtime LLM Configuration (ephemeral -> explicit config ID -> user's default -> offline_ast engine)
	var runtimeLLM services.LLMRuntimeConfigPayload
	if ephLLM != nil && strings.TrimSpace(ephLLM.ProviderType) != "" {
		pName := strings.TrimSpace(ephLLM.ProviderName)
		if pName == "" {
			pName = ephLLM.ProviderType
		}
		mName := strings.TrimSpace(ephLLM.ModelName)
		if mName == "" {
			mName = "complens-ast-engine"
		}
		runtimeLLM = services.LLMRuntimeConfigPayload{
			ProviderType: ephLLM.ProviderType,
			ProviderName: pName,
			BaseURL:      defaultBaseURLForProvider(ephLLM.ProviderType, pName, ephLLM.BaseURL),
			ModelName:    mName,
			APIKey:       strings.TrimSpace(ephLLM.APIKey),
		}
	} else if llmConfigID != "" && llmConfigID != "offline_ast" {
		savedCfg, cErr := h.deps.Store.GetLLMConfig(c.Request.Context(), userID, llmConfigID)
		if cErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "selected llm_config_id not found"})
			return
		}
		plainKey := ""
		if len(savedCfg.EncryptedAPIKey) > 0 && len(savedCfg.KeyNonce) > 0 {
			plain, decErr := crypto.DecryptAESGCM(h.deps.Config.AppEncryptionKey, savedCfg.EncryptedAPIKey, savedCfg.KeyNonce)
			if decErr != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to decrypt saved LLM API key"})
				return
			}
			plainKey = string(plain)
		}
		runtimeLLM = services.LLMRuntimeConfigPayload{
			ProviderType: savedCfg.ProviderType,
			ProviderName: savedCfg.ProviderName,
			BaseURL:      savedCfg.BaseURL,
			ModelName:    savedCfg.ModelName,
			APIKey:       plainKey,
		}
	} else if llmConfigID == "offline_ast" {
		runtimeLLM = services.LLMRuntimeConfigPayload{
			ProviderType: "offline_ast",
			ProviderName: "complens-ast",
			BaseURL:      "builtin://ast",
			ModelName:    "complens-ast-engine",
		}
	} else {
		defCfg, _ := h.deps.Store.GetDefaultLLMConfig(c.Request.Context(), userID)
		if defCfg != nil {
			plainKey := ""
			if len(defCfg.EncryptedAPIKey) > 0 && len(defCfg.KeyNonce) > 0 {
				if plain, decErr := crypto.DecryptAESGCM(h.deps.Config.AppEncryptionKey, defCfg.EncryptedAPIKey, defCfg.KeyNonce); decErr == nil {
					plainKey = string(plain)
				}
			}
			runtimeLLM = services.LLMRuntimeConfigPayload{
				ProviderType: defCfg.ProviderType,
				ProviderName: defCfg.ProviderName,
				BaseURL:      defCfg.BaseURL,
				ModelName:    defCfg.ModelName,
				APIKey:       plainKey,
			}
		} else {
			runtimeLLM = services.LLMRuntimeConfigPayload{
				ProviderType: "offline_ast",
				ProviderName: "complens-ast",
				BaseURL:      "builtin://ast",
				ModelName:    "complens-ast-engine",
			}
		}
	}

	hashSum := sha256.Sum256([]byte(sourceCode))
	sourceHash := hex.EncodeToString(hashSum[:])

	sub, err := h.deps.Store.CreateSubmission(c.Request.Context(), database.Submission{
		UserID:        userID,
		RuleProfileID: profileIDPtr,
		ComponentName: componentName,
		FileType:      fileType,
		SourceCode:    sourceCode,
		SourceHash:    sourceHash,
		Status:        "PENDING",
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create submission"})
		return
	}

	h.deps.Runner.Enqueue(services.AuditJob{
		Submission: sub,
		RuleProfile: services.RuleProfilePayload{
			Name:       resolvedProfile.Name,
			WCAGLevel:  resolvedProfile.WCAGLevel,
			TestRunner: resolvedProfile.TestRunner,
			RulesJSON:  resolvedProfile.RulesJSON,
		},
		LLMConfig: runtimeLLM,
	})

	c.JSON(http.StatusAccepted, gin.H{
		"submission": sub,
	})
}

func (h *APIHandler) ListAudits(c *gin.Context) {
	userID := c.GetString(middleware.ContextUserIDKey)
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))

	result, err := h.deps.Store.ListSubmissions(c.Request.Context(), database.AuditListFilter{
		UserID:   userID,
		FileType: strings.TrimSpace(c.Query("file_type")),
		Status:   strings.TrimSpace(c.Query("status")),
		Search:   strings.TrimSpace(c.Query("search")),
		Page:     page,
		Limit:    limit,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch audit history"})
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *APIHandler) GetAudit(c *gin.Context) {
	userID := c.GetString(middleware.ContextUserIDKey)
	subID := c.Param("id")

	sub, err := h.deps.Store.GetSubmission(c.Request.Context(), userID, subID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "audit submission not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load submission"})
		return
	}

	rep, issues, err := h.deps.Store.GetAuditReportBySubmission(c.Request.Context(), sub.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load audit report"})
		return
	}
	if issues == nil {
		issues = []database.AuditIssue{}
	}

	c.JSON(http.StatusOK, gin.H{
		"submission": sub,
		"report":     rep,
		"issues":     issues,
	})
}

func (h *APIHandler) StreamAuditProgress(c *gin.Context) {
	userID := c.GetString(middleware.ContextUserIDKey)
	subID := c.Param("id")

	sub, err := h.deps.Store.GetSubmission(c.Request.Context(), userID, subID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "audit submission not found"})
		return
	}

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	sendEvent := func(evt services.ProgressEvent) {
		data, _ := json.Marshal(evt)
		_, _ = fmt.Fprintf(c.Writer, "event: progress\ndata: %s\n\n", data)
		c.Writer.Flush()
	}

	if sub.Status == "COMPLETED" || sub.Status == "FAILED" {
		errMsg := ""
		if sub.ErrorMessage != nil {
			errMsg = *sub.ErrorMessage
		}
		sendEvent(services.ProgressEvent{
			SubmissionID: sub.ID,
			Stage:        sub.Status,
			Status:       sub.Status,
			Percent:      100,
			Message:      "Audit " + strings.ToLower(sub.Status),
			Error:        errMsg,
			Timestamp:    time.Now().UTC().Format(time.RFC3339),
		})
		return
	}

	ch, unsubscribe := h.deps.Runner.Hub().Subscribe(sub.ID)
	defer unsubscribe()

	keepAlive := time.NewTicker(15 * time.Second)
	defer keepAlive.Stop()

	ctx := c.Request.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case <-keepAlive.C:
			_, _ = fmt.Fprintf(c.Writer, ": keepalive\n\n")
			c.Writer.Flush()
		case evt, ok := <-ch:
			if !ok {
				return
			}
			sendEvent(evt)
			if evt.Status == "COMPLETED" || evt.Status == "FAILED" {
				return
			}
		}
	}
}

func (h *APIHandler) ExportAuditReport(c *gin.Context) {
	userID := c.GetString(middleware.ContextUserIDKey)
	subID := c.Param("id")
	format := strings.ToLower(strings.TrimSpace(c.DefaultQuery("format", "html")))
	if format != "html" && format != "pdf" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "format must be 'html' or 'pdf'"})
		return
	}

	sub, err := h.deps.Store.GetSubmission(c.Request.Context(), userID, subID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "audit submission not found"})
		return
	}

	rep, issues, err := h.deps.Store.GetAuditReportBySubmission(c.Request.Context(), sub.ID)
	if err != nil || rep == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "audit report is not ready for export yet"})
		return
	}

	htmlBytes, err := h.deps.Exporter.RenderHTML(sub, *rep, issues)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to render HTML report: " + err.Error()})
		return
	}

	safeStem := strings.NewReplacer("/", "_", "\\", "_", " ", "_").Replace(sub.ComponentName)
	if format == "html" {
		c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", safeStem+"-audit-report.html"))
		c.Data(http.StatusOK, "text/html; charset=utf-8", htmlBytes)
		return
	}

	pdfBytes, err := h.deps.Exporter.RenderPDF(c.Request.Context(), htmlBytes)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{
			"error": "PDF rendering via Gotenberg failed (HTML export remains available): " + err.Error(),
		})
		return
	}

	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", safeStem+"-audit-report.pdf"))
	c.Data(http.StatusOK, "application/pdf", pdfBytes)
}
