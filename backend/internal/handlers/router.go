package handlers

import (
	"net/http"

	"github.com/comp-lens/backend/internal/config"
	"github.com/comp-lens/backend/internal/database"
	"github.com/comp-lens/backend/internal/middleware"
	"github.com/comp-lens/backend/internal/services"
	"github.com/gin-gonic/gin"
)

type ServerDeps struct {
	Config       config.Config
	Store        database.Store
	TokenManager *middleware.TokenManager
	Analyzer     services.AnalyzerClient
	Runner       *services.AuditRunner
	Exporter     *services.Exporter
}

type APIHandler struct {
	deps ServerDeps
}

func SetupRouter(deps ServerDeps) *gin.Engine {
	if deps.Config.Env == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery())
	r.Use(middleware.CORSMiddleware(deps.Config.CORSOrigins))

	limiter := middleware.NewRateLimiter(240, 80)
	r.Use(limiter.Middleware())

	h := &APIHandler{deps: deps}

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":  "ok",
			"service": "comp-lens-go-api",
			"env":     deps.Config.Env,
		})
	})

	api := r.Group("/api/v1")
	{
		api.GET("/health", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{
				"status":  "ok",
				"service": "comp-lens-go-api",
			})
		})

		auth := api.Group("/auth")
		{
			auth.POST("/register", h.Register)
			auth.POST("/login", h.Login)
			auth.POST("/refresh", h.RefreshToken)
		}

		protected := api.Group("")
		protected.Use(middleware.AuthRequired(deps.TokenManager))
		{
			protected.GET("/auth/me", h.Me)

			protected.GET("/settings/llm", h.ListLLMConfigs)
			protected.GET("/settings/llm/status", h.CheckAllLLMStatuses)
			protected.POST("/settings/llm", h.CreateLLMConfig)
			protected.PUT("/settings/llm/:id/default", h.SetDefaultLLMConfig)
			protected.POST("/settings/llm/test", h.TestLLMConnection)
			protected.DELETE("/settings/llm/:id", h.DeleteLLMConfig)

			protected.GET("/rules", h.ListRules)
			protected.POST("/rules", h.CreateRule)
			protected.DELETE("/rules/:id", h.DeleteRule)

			protected.POST("/audits", h.SubmitAudit)
			protected.POST("/audits/check", h.CheckSource)
			protected.GET("/audits", h.ListAudits)
			protected.GET("/audits/:id", h.GetAudit)
			protected.GET("/audits/:id/stream", h.StreamAuditProgress)
			protected.GET("/audits/:id/export", h.ExportAuditReport)

			protected.GET("/analytics/trends", h.GetAnalyticsTrends)
		}
	}

	return r
}
