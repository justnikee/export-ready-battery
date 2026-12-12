package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds all configuration for the application
type Config struct {
	Port        string
	DatabaseURL string
	BaseURL     string // For QR code URLs (e.g., https://app.com)
	BackendURL  string // Backend public URL for OAuth callbacks
	Environment string // development, staging, production

	// JWT Configuration
	JWTSecret     string
	JWTExpiry     time.Duration
	RefreshExpiry time.Duration

	// Razorpay Payment Gateway
	RazorpayKeyID     string
	RazorpayKeySecret string

	// OAuth Configuration
	GoogleClientID        string
	GoogleClientSecret    string
	MicrosoftClientID     string
	MicrosoftClientSecret string
	FrontendURL           string // For OAuth callback redirects to frontend

	// CORS - Allowed Origins (comma-separated).
	// In production, set CORS_ORIGINS env var to your frontend domain (e.g., https://myapp.com)
	CORSOrigins []string

	// Art 78 Regulator Access (EU Battery Regulation).
	// Optional bootstrap/global key. Prefer DB-backed scoped keys (S-12)
	// via POST /api/v1/admin/regulator-keys. Env key remains for local/emergency.
	RegulatorAPIKey string

	// Platform Admin — cross-tenant operator actions (document verification, etc.).
	// Sent as X-Admin-API-Key. Never use tenant OWNER JWT for these endpoints.
	AdminAPIKey string

	// Deployment opt-in for direct, server-side Tally connections.
	TallyLiveSyncEnabled bool

	// AI / LLM Configuration
	GroqAPIKey   string // Free tier LLM for datasheet parsing & NL batch creation
	GeminiAPIKey string // Free tier LLM fallback provider

	// Registry Integration Configuration
	BISBaseURL             string
	CPCBBaseURL            string
	EUNANDOBaseURL         string
	UN38BaseURL            string
	RegistryHTTPTimeout    time.Duration
	RegistryWorkerCount    int
	RegistryWorkerInterval time.Duration
	RegistryAsyncEnabled   bool
}

// Load reads configuration from environment variables.
// It returns an error if required values are missing or invalid.
func Load() (*Config, error) {
	env := getEnv("APP_ENV", "development")

	validEnvs := map[string]bool{"development": true, "staging": true, "production": true}
	if !validEnvs[env] {
		return nil, fmt.Errorf("invalid APP_ENV=%q: must be one of development, staging, production", env)
	}

	isProd := env == "production"

	// --- JWT Secret: required in production ---
	jwtSecret := getEnv("JWT_SECRET", "")
	if isProd && jwtSecret == "" {
		return nil, fmt.Errorf("JWT_SECRET environment variable must be set in production")
	}
	if jwtSecret == "" {
		jwtSecret = "dev-only-insecure-key-do-not-use-in-prod"
		slog.Warn("Using insecure default JWT secret (development only)")
	}

	// --- CORS Origins: required in production ---
	defaultCORS := "http://localhost:3000,http://localhost:5173"
	if isProd {
		defaultCORS = "" // Must be explicitly set in production
	}
	corsOrigins := getEnv("CORS_ORIGINS", defaultCORS)
	if isProd && corsOrigins == "" {
		return nil, fmt.Errorf("CORS_ORIGINS environment variable must be set in production")
	}

	port := getEnv("PORT", "8080")

	// --- Database URL ---
	databaseURL := getEnv("DATABASE_URL", "")
	if isProd {
		if databaseURL == "" {
			return nil, fmt.Errorf("DATABASE_URL environment variable must be set in production")
		}
		if strings.Contains(databaseURL, "localhost") || strings.Contains(databaseURL, "127.0.0.1") {
			return nil, fmt.Errorf("DATABASE_URL must not point to localhost in production")
		}
	}
	if databaseURL == "" {
		databaseURL = "postgres://postgres:postgres@localhost:5432/anvayalabs?sslmode=disable"
		slog.Warn("Using default local database (development only)")
	}

	// --- Backend URL ---
	backendURL := getEnv("BACKEND_URL", "")
	if isProd && backendURL == "" {
		return nil, fmt.Errorf("BACKEND_URL environment variable must be set in production")
	}
	if backendURL == "" {
		backendURL = fmt.Sprintf("http://localhost:%s", port)
	}

	// --- Warn about optional but critical production secrets ---
	if isProd {
		if getEnv("RAZORPAY_KEY_ID", "") == "" || getEnv("RAZORPAY_KEY_SECRET", "") == "" {
			slog.Warn("Razorpay credentials are empty in production: payments will fail")
		}
		if getEnv("REGULATOR_API_KEY", "") != "" {
			slog.Warn("REGULATOR_API_KEY is set in production: prefer DB-scoped regulator keys (S-12); env key is global bootstrap")
		}
		if getEnv("ADMIN_API_KEY", "") == "" {
			slog.Warn("ADMIN_API_KEY is empty in production: platform admin endpoints (e.g. document verification) are unavailable")
		}
	}

	return &Config{
		Port:              port,
		DatabaseURL:       databaseURL,
		BaseURL:           getEnv("BASE_URL", "http://localhost:3000"),
		BackendURL:        backendURL,
		Environment:       env,
		JWTSecret:         jwtSecret,
		JWTExpiry:         parseDuration(getEnv("JWT_EXPIRY", "15m")),
		RefreshExpiry:     parseDuration(getEnv("REFRESH_EXPIRY", "168h")), // 7 days
		RazorpayKeyID:     getEnv("RAZORPAY_KEY_ID", ""),
		RazorpayKeySecret: getEnv("RAZORPAY_KEY_SECRET", ""),
		// OAuth
		GoogleClientID:         getEnv("GOOGLE_CLIENT_ID", ""),
		GoogleClientSecret:     getEnv("GOOGLE_CLIENT_SECRET", ""),
		MicrosoftClientID:      getEnv("MICROSOFT_CLIENT_ID", ""),
		MicrosoftClientSecret:  getEnv("MICROSOFT_CLIENT_SECRET", ""),
		FrontendURL:            getEnv("FRONTEND_URL", getEnv("BASE_URL", "http://localhost:3000")),
		CORSOrigins:            parseOrigins(corsOrigins),
		RegulatorAPIKey:        getEnv("REGULATOR_API_KEY", ""),
		AdminAPIKey:            getEnv("ADMIN_API_KEY", ""),
		GroqAPIKey:             getEnv("GROQ_API_KEY", ""),
		GeminiAPIKey:           getEnv("GEMINI_API_KEY", ""),
		BISBaseURL:             getEnv("BIS_BASE_URL", "https://www.bis.gov.in"),
		CPCBBaseURL:            getEnv("CPCB_BASE_URL", "https://eprbatterycpcb.in"),
		EUNANDOBaseURL:         getEnv("EU_NANDO_BASE_URL", "https://webgate.ec.europa.eu/single-market-compliance-space/notified-bodies"),
		UN38BaseURL:            getEnv("UN38_BASE_URL", ""),
		RegistryHTTPTimeout:    parseDuration(getEnv("REGISTRY_HTTP_TIMEOUT", "15s")),
		RegistryWorkerCount:    parseInt(getEnv("REGISTRY_WORKER_COUNT", "3")),
		RegistryWorkerInterval: parseDuration(getEnv("REGISTRY_WORKER_INTERVAL", "30s")),
		RegistryAsyncEnabled:   getEnv("REGISTRY_ASYNC_ENABLED", "true") == "true",

		TallyLiveSyncEnabled: getEnv("TALLY_LIVE_SYNC_ENABLED", "false") == "true",
	}, nil
}

// getEnv reads an environment variable or returns a default value
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// parseDuration parses a duration string, returns default on error
func parseDuration(s string) time.Duration {
	d, err := time.ParseDuration(s)
	if err != nil {
		return 15 * time.Minute // default
	}
	return d
}

// parseInt parses an int string, returns default on error
func parseInt(s string) int {
	i, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return i
}

// parseOrigins splits comma-separated CORS origins into a slice
func parseOrigins(s string) []string {
	if s == "" {
		return []string{}
	}
	origins := strings.Split(s, ",")
	// Trim whitespace from each origin
	for i, o := range origins {
		origins[i] = strings.TrimSpace(o)
	}
	return origins
}
