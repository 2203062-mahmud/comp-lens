package handlers

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/comp-lens/backend/internal/crypto"
	"github.com/comp-lens/backend/internal/database"
	"github.com/comp-lens/backend/internal/middleware"
	"github.com/comp-lens/backend/internal/services"
	"github.com/gin-gonic/gin"
)

type createLLMConfigRequest struct {
	Label        string `json:"label" binding:"required,min=1,max=80"`
	ProviderType string `json:"provider_type" binding:"required,oneof=remote_api local_ollama offline_ast"`
	ProviderName string `json:"provider_name" binding:"required,min=1,max=40"`
	BaseURL      string `json:"base_url"`
	ModelName    string `json:"model_name" binding:"required,min=1,max=120"`
	APIKey       string `json:"api_key"`
	IsDefault    bool   `json:"is_default"`
}

type testLLMConfigRequest struct {
	ConfigID     string `json:"config_id"`
	ProviderType string `json:"provider_type"`
	ProviderName string `json:"provider_name"`
	BaseURL      string `json:"base_url"`
	ModelName    string `json:"model_name"`
	APIKey       string `json:"api_key"`
}

func defaultBaseURLForProvider(providerType, providerName, given string) string {
	if trimmed := strings.TrimSpace(given); trimmed != "" {
		return trimmed
	}
	if providerType == "local_ollama" {
		return "http://host.docker.internal:11434/v1"
	}
	if providerType == "offline_ast" {
		return "builtin://ast"
	}
	switch strings.ToLower(strings.TrimSpace(providerName)) {
	case "gemini":
		return "https://generativelanguage.googleapis.com/v1beta/openai"
	case "openai":
		return "https://api.openai.com/v1"
	case "deepseek":
		return "https://api.deepseek.com/v1"
	case "groq":
		return "https://api.groq.com/openai/v1"
	default:
		return "https://api.openai.com/v1"
	}
}

func (h *APIHandler) ListLLMConfigs(c *gin.Context) {
	userID := c.GetString(middleware.ContextUserIDKey)
	configs, err := h.deps.Store.ListLLMConfigs(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list LLM configurations"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": configs})
}

func (h *APIHandler) CreateLLMConfig(c *gin.Context) {
	userID := c.GetString(middleware.ContextUserIDKey)
	var req createLLMConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid LLM config payload: " + err.Error()})
		return
	}

	rawKey := strings.TrimSpace(req.APIKey)
	if req.ProviderType == "remote_api" && rawKey == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "api_key is required for remote_api provider"})
		return
	}

	var encKey, nonce []byte
	var keyHint *string
	if rawKey != "" {
		var err error
		encKey, nonce, err = crypto.EncryptAESGCM(h.deps.Config.AppEncryptionKey, []byte(rawKey))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to encrypt API key"})
			return
		}
		masked := crypto.MaskAPIKey(rawKey)
		keyHint = &masked
	}

	cfg := database.UserLLMConfig{
		UserID:          userID,
		Label:           strings.TrimSpace(req.Label),
		ProviderType:    req.ProviderType,
		ProviderName:    strings.TrimSpace(req.ProviderName),
		BaseURL:         defaultBaseURLForProvider(req.ProviderType, req.ProviderName, req.BaseURL),
		ModelName:       strings.TrimSpace(req.ModelName),
		EncryptedAPIKey: encKey,
		KeyNonce:        nonce,
		KeyHint:         keyHint,
		IsDefault:       req.IsDefault,
	}

	saved, err := h.deps.Store.CreateLLMConfig(c.Request.Context(), cfg)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save LLM configuration"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"config": saved})
}

func (h *APIHandler) SetDefaultLLMConfig(c *gin.Context) {
	userID := c.GetString(middleware.ContextUserIDKey)
	configID := c.Param("id")
	if err := h.deps.Store.SetDefaultLLMConfig(c.Request.Context(), userID, configID); err != nil {
		if errors.Is(err, database.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "LLM configuration not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update default LLM configuration"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "updated"})
}

func (h *APIHandler) DeleteLLMConfig(c *gin.Context) {
	userID := c.GetString(middleware.ContextUserIDKey)
	configID := c.Param("id")
	if err := h.deps.Store.DeleteLLMConfig(c.Request.Context(), userID, configID); err != nil {
		if errors.Is(err, database.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "LLM configuration not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete LLM configuration"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func (h *APIHandler) TestLLMConnection(c *gin.Context) {
	userID := c.GetString(middleware.ContextUserIDKey)
	var req testLLMConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid test payload"})
		return
	}

	payload := services.LLMTestRequestPayload{
		ProviderType: req.ProviderType,
		ProviderName: req.ProviderName,
		BaseURL:      req.BaseURL,
		ModelName:    req.ModelName,
		APIKey:       strings.TrimSpace(req.APIKey),
	}

	if strings.TrimSpace(req.ConfigID) != "" {
		saved, err := h.deps.Store.GetLLMConfig(c.Request.Context(), userID, req.ConfigID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "saved LLM configuration not found"})
			return
		}
		payload.ProviderType = saved.ProviderType
		payload.ProviderName = saved.ProviderName
		payload.BaseURL = saved.BaseURL
		payload.ModelName = saved.ModelName
		if len(saved.EncryptedAPIKey) > 0 && len(saved.KeyNonce) > 0 {
			plain, decErr := crypto.DecryptAESGCM(h.deps.Config.AppEncryptionKey, saved.EncryptedAPIKey, saved.KeyNonce)
			if decErr != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to decrypt saved API key"})
				return
			}
			payload.APIKey = string(plain)
		}
	}

	if payload.ProviderType == "" {
		payload.ProviderType = "local_ollama"
	}
	payload.BaseURL = defaultBaseURLForProvider(payload.ProviderType, payload.ProviderName, payload.BaseURL)

	res, err := h.deps.Analyzer.TestConnection(c.Request.Context(), payload)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{
			"ok":              false,
			"model_available": false,
			"status":          "inactive",
			"message":         err.Error(),
			"models":          []string{},
		})
		return
	}
	c.JSON(http.StatusOK, res)
}

type providerStatusItem struct {
	ID             string   `json:"id"`
	ConfigID       *string  `json:"config_id"`
	Label          string   `json:"label"`
	ProviderType   string   `json:"provider_type"`
	ProviderName   string   `json:"provider_name"`
	ModelName      string   `json:"model_name"`
	KeyHint        *string  `json:"key_hint,omitempty"`
	IsDefault      bool     `json:"is_default"`
	Configured     bool     `json:"configured"`
	Status         string   `json:"status"` // "active" | "inactive" | "unconfigured"
	Reason         string   `json:"reason"`
	LatencyMs      int      `json:"latency_ms"`
	AvailableModels []string `json:"available_models,omitempty"`
}

func (h *APIHandler) CheckAllLLMStatuses(c *gin.Context) {
	userID := c.GetString(middleware.ContextUserIDKey)
	saved, err := h.deps.Store.ListLLMConfigs(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load LLM configurations"})
		return
	}

	probeCtx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()

	// 1. Always-active Built-in Deterministic AST Engine
	items := []providerStatusItem{
		{
			ID:           "offline_ast",
			ConfigID:     nil,
			Label:        "Deterministic Tree-sitter AST Engine",
			ProviderType: "offline_ast",
			ProviderName: "complens-ast",
			ModelName:    "complens-ast-engine",
			Configured:   true,
			Status:       "active",
			Reason:       "Built-in static AST & WCAG luminance engine — always active (0 credits).",
			LatencyMs:    1,
		},
	}

	// 2. Probe all user-saved configurations concurrently (zero-credit metadata checks)
	savedResults := make([]providerStatusItem, len(saved))
	configuredProviders := make(map[string]bool)
	hasSavedOllama := false

	var wg sync.WaitGroup
	for idx, cfg := range saved {
		pKey := strings.ToLower(strings.TrimSpace(cfg.ProviderName))
		configuredProviders[pKey] = true
		if cfg.ProviderType == "local_ollama" {
			hasSavedOllama = true
		}

		wg.Add(1)
		go func(i int, sc database.UserLLMConfig) {
			defer wg.Done()
			cid := sc.ID
			plainKey := ""
			if len(sc.EncryptedAPIKey) > 0 && len(sc.KeyNonce) > 0 {
				if plain, decErr := crypto.DecryptAESGCM(h.deps.Config.AppEncryptionKey, sc.EncryptedAPIKey, sc.KeyNonce); decErr == nil {
					plainKey = string(plain)
				}
			}

			res, pErr := h.deps.Analyzer.TestConnection(probeCtx, services.LLMTestRequestPayload{
				ProviderType: sc.ProviderType,
				ProviderName: sc.ProviderName,
				BaseURL:      sc.BaseURL,
				ModelName:    sc.ModelName,
				APIKey:       plainKey,
			})
			st := "inactive"
			reason := "Provider health check failed."
			lat := 0
			var models []string
			if pErr == nil && res != nil {
				if res.OK && res.ModelAvailable {
					st = "active"
				}
				reason = res.Message
				lat = res.LatencyMs
				models = res.Models
			} else if pErr != nil {
				reason = pErr.Error()
			}

			savedResults[i] = providerStatusItem{
				ID:              sc.ID,
				ConfigID:        &cid,
				Label:           sc.Label,
				ProviderType:    sc.ProviderType,
				ProviderName:    sc.ProviderName,
				ModelName:       sc.ModelName,
				KeyHint:         sc.KeyHint,
				IsDefault:       sc.IsDefault,
				Configured:      true,
				Status:          st,
				Reason:          reason,
				LatencyMs:       lat,
				AvailableModels: models,
			}
		}(idx, cfg)
	}

	// 3. Also probe built-in Local Ollama slot if user hasn't saved a dedicated Ollama config
	var quickOllamaItem *providerStatusItem
	if !hasSavedOllama {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, pErr := h.deps.Analyzer.TestConnection(probeCtx, services.LLMTestRequestPayload{
				ProviderType: "local_ollama",
				ProviderName: "ollama",
				BaseURL:      "http://127.0.0.1:11434/v1",
				ModelName:    "qwen2.5-coder:7b",
			})
			st := "inactive"
			reason := "Local Ollama daemon is offline (run `ollama serve`)."
			lat := 0
			modelName := "qwen2.5-coder:7b"
			var models []string
			if pErr == nil && res != nil {
				if res.OK && len(res.Models) > 0 {
					models = res.Models
					if res.ModelAvailable {
						st = "active"
					} else {
						// Auto-adapt quick slot to first installed local model if qwen2.5-coder:7b isn't the one pulled
						modelName = res.Models[0]
						st = "active"
					}
				}
				reason = res.Message
				lat = res.LatencyMs
			}
			quickOllamaItem = &providerStatusItem{
				ID:              "local_ollama_quick",
				ConfigID:        nil,
				Label:           "Local Ollama (Private / Offline AI)",
				ProviderType:    "local_ollama",
				ProviderName:    "ollama",
				ModelName:       modelName,
				Configured:      true,
				Status:          st,
				Reason:          reason,
				LatencyMs:       lat,
				AvailableModels: models,
			}
		}()
	}

	wg.Wait()

	items = append(items, savedResults...)
	if quickOllamaItem != nil {
		items = append(items, *quickOllamaItem)
	}

	// 4. Append unconfigured standard Remote BYOK catalog entries so user sees all providers in dropdown
	catalog := []struct {
		key   string
		label string
		model string
	}{
		{"gemini", "Google Gemini (Cloud API)", "gemini-2.5-flash"},
		{"openai", "OpenAI (Cloud API)", "gpt-4o-mini"},
		{"deepseek", "DeepSeek (Cloud API)", "deepseek-chat"},
		{"groq", "Groq Cloud (LPU API)", "llama-3.3-70b-versatile"},
	}
	for _, entry := range catalog {
		if configuredProviders[entry.key] {
			continue
		}
		items = append(items, providerStatusItem{
			ID:           "unconfigured:" + entry.key,
			ConfigID:     nil,
			Label:        entry.label,
			ProviderType: "remote_api",
			ProviderName: entry.key,
			ModelName:    entry.model,
			Configured:   false,
			Status:       "unconfigured",
			Reason:       entry.label + " has no API key saved yet. Configure an API key in Settings to activate this model.",
			LatencyMs:    0,
		})
	}

	c.JSON(http.StatusOK, gin.H{"items": items})
}
