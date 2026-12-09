package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port              string
	Env               string
	DatabaseURL       string
	CORSOrigins       []string
	JWTSecret         string
	JWTAccessTTL      time.Duration
	JWTRefreshTTL     time.Duration
	AppEncryptionKey  string
	AIServiceURL      string
	AIServiceTimeout  time.Duration
	GotenbergURL      string
}

func Load() Config {
	return Config{
		Port:             getEnv("GO_API_PORT", "8080"),
		Env:              getEnv("GO_ENV", "development"),
		DatabaseURL:      getEnv("DATABASE_URL", "postgres://complens:complens_dev_password@localhost:5432/complens?sslmode=disable"),
		CORSOrigins:      splitCSV(getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:5173")),
		JWTSecret:        getEnv("JWT_SECRET", "dev-insecure-jwt-secret-change-in-production"),
		JWTAccessTTL:     time.Duration(getEnvInt("JWT_ACCESS_TTL_MINUTES", 60)) * time.Minute,
		JWTRefreshTTL:    time.Duration(getEnvInt("JWT_REFRESH_TTL_HOURS", 168)) * time.Hour,
		AppEncryptionKey: getEnv("APP_ENCRYPTION_KEY", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"),
		AIServiceURL:     getEnv("AI_SERVICE_URL", "http://localhost:8000"),
		AIServiceTimeout: time.Duration(getEnvInt("AI_SERVICE_TIMEOUT_SECONDS", 600)) * time.Second,
		GotenbergURL:     getEnv("GOTENBERG_URL", "http://localhost:3000"),
	}
}

func getEnv(key, fallback string) string {
	if val := strings.TrimSpace(os.Getenv(key)); val != "" {
		return val
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	val := strings.TrimSpace(os.Getenv(key))
	if val == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(val)
	if err != nil {
		return fallback
	}
	return parsed
}

func splitCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
