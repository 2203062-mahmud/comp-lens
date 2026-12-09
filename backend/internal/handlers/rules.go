package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/comp-lens/backend/internal/database"
	"github.com/comp-lens/backend/internal/middleware"
	"github.com/gin-gonic/gin"
)

type createRuleProfileRequest struct {
	Name        string         `json:"name" binding:"required,min=2,max=100"`
	Description string         `json:"description"`
	WCAGLevel   string         `json:"wcag_level" binding:"required,oneof=A AA AAA"`
	TestRunner  string         `json:"test_runner" binding:"required,oneof=vitest jest"`
	RulesJSON   map[string]any `json:"rules_json" binding:"required"`
}

func (h *APIHandler) ListRules(c *gin.Context) {
	userID := c.GetString(middleware.ContextUserIDKey)
	profiles, err := h.deps.Store.ListRuleProfiles(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list rule profiles"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": profiles})
}

func (h *APIHandler) CreateRule(c *gin.Context) {
	userID := c.GetString(middleware.ContextUserIDKey)
	var req createRuleProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid rule profile payload: " + err.Error()})
		return
	}

	rawRules, err := json.Marshal(req.RulesJSON)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid rules_json"})
		return
	}

	profile := database.RuleProfile{
		UserID:      &userID,
		Name:        strings.TrimSpace(req.Name),
		Description: strings.TrimSpace(req.Description),
		WCAGLevel:   req.WCAGLevel,
		TestRunner:  req.TestRunner,
		RulesJSON:   rawRules,
	}

	saved, err := h.deps.Store.CreateRuleProfile(c.Request.Context(), profile)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create rule profile"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"rule_profile": saved})
}

func (h *APIHandler) DeleteRule(c *gin.Context) {
	userID := c.GetString(middleware.ContextUserIDKey)
	profileID := c.Param("id")
	err := h.deps.Store.DeleteRuleProfile(c.Request.Context(), userID, profileID)
	if err != nil {
		if errors.Is(err, database.ErrForbidden) {
			c.JSON(http.StatusForbidden, gin.H{"error": "system built-in rule profiles cannot be deleted"})
			return
		}
		if errors.Is(err, database.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "rule profile not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete rule profile"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}
