package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/comp-lens/backend/internal/config"
	"github.com/comp-lens/backend/internal/database"
	"github.com/comp-lens/backend/internal/handlers"
	"github.com/comp-lens/backend/internal/middleware"
	"github.com/comp-lens/backend/internal/services"
)

func initStore(cfg config.Config) database.Store {
	if strings.HasPrefix(cfg.DatabaseURL, "memory://") {
		log.Println("Using in-memory store (DATABASE_URL=memory://)")
		return database.NewMemoryStore()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pgStore, err := database.NewPostgresStore(ctx, cfg.DatabaseURL, "migrations/000001_init_schema.up.sql")
	if err == nil {
		log.Println("Connected to PostgreSQL and verified schema + system rule presets")
		return pgStore
	}

	if cfg.Env != "production" {
		log.Printf("[WARN] PostgreSQL unavailable (%v); falling back to in-memory store for local development", err)
		return database.NewMemoryStore()
	}

	log.Fatalf("failed to connect to PostgreSQL in production: %v", err)
	return nil
}

func main() {
	cfg := config.Load()

	store := initStore(cfg)
	defer store.Close()

	tokenMgr := middleware.NewTokenManager(cfg.JWTSecret, cfg.JWTAccessTTL, cfg.JWTRefreshTTL)
	analyzer := services.NewHTTPAnalyzerClient(cfg.AIServiceURL, cfg.AIServiceTimeout)
	hub := services.NewSSEHub()
	runner := services.NewAuditRunner(store, analyzer, hub, cfg.AIServiceTimeout)

	exporter, err := services.NewExporter(cfg.GotenbergURL, "internal/templates/report.html")
	if err != nil {
		log.Fatalf("failed to initialize report exporter: %v", err)
	}

	r := handlers.SetupRouter(handlers.ServerDeps{
		Config:       cfg,
		Store:        store,
		TokenManager: tokenMgr,
		Analyzer:     analyzer,
		Runner:       runner,
		Exporter:     exporter,
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("CompLens Go API listening on :%s (env=%s)", cfg.Port, cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("forced shutdown: %v", err)
	}
	log.Println("CompLens Go API stopped gracefully")
}
