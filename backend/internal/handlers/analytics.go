package handlers

import (
	"net/http"

	"github.com/comp-lens/backend/internal/middleware"
	"github.com/gin-gonic/gin"
)

func (h *APIHandler) GetAnalyticsTrends(c *gin.Context) {
	userID := c.GetString(middleware.ContextUserIDKey)
	trends, err := h.deps.Store.GetAnalyticsTrends(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to compute analytics trends"})
		return
	}
	c.JSON(http.StatusOK, trends)
}
