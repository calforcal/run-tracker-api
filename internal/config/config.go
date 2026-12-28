package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

type Config struct {
	Port                string
	StravaAccessToken   string
	StravaClientID      string
	StravaClientSecret  string
	SpotifyClientID     string
	SpotifyClientSecret string
	DatabaseURL         string
	DBHost              string
	DBPort              string
	DBUser              string
	DBPassword          string
	DBName              string
	DBSSLMode           string
	MigrationsDir       string
	JwtSecret           string
	WebhookToken        string
	WebhookAdminToken   string
	WebhookCallbackURL  string
	SpotifyRedirectURI  string
	TokenEncryptionKey  string
	CORSAllowedOrigins  []string
}

func New() *Config {
	return &Config{
		Port:                envOrDefault("PORT", "8000"),
		StravaAccessToken:   os.Getenv("STRAVA_ACCESS_TOKEN"),
		StravaClientID:      os.Getenv("STRAVA_CLIENT_ID"),
		StravaClientSecret:  os.Getenv("STRAVA_CLIENT_SECRET"),
		SpotifyClientID:     os.Getenv("SPOTIFY_CLIENT_ID"),
		SpotifyClientSecret: os.Getenv("SPOTIFY_CLIENT_SECRET"),
		DatabaseURL:         os.Getenv("DATABASE_URL"),
		DBHost:              os.Getenv("DB_HOST"),
		DBPort:              os.Getenv("DB_PORT"),
		DBUser:              os.Getenv("DB_USER"),
		DBPassword:          os.Getenv("DB_PASSWORD"),
		DBName:              os.Getenv("DB_NAME"),
		// Default to encrypted connections; local Docker Postgres has no TLS
		// and must opt out explicitly with DB_SSLMODE=disable.
		DBSSLMode:          envOrDefault("DB_SSLMODE", "require"),
		MigrationsDir:      os.Getenv("GOOSE_MIGRATION_DIR"),
		JwtSecret:          os.Getenv("JWT_SECRET"),
		WebhookToken:       os.Getenv("WEBHOOK_TOKEN"),
		WebhookAdminToken:  os.Getenv("WEBHOOK_ADMIN_TOKEN"),
		WebhookCallbackURL: os.Getenv("WEBHOOK_CALLBACK_URL"),
		SpotifyRedirectURI: os.Getenv("SPOTIFY_REDIRECT_URI"),
		TokenEncryptionKey: os.Getenv("TOKEN_ENCRYPTION_KEY"),
		CORSAllowedOrigins: splitAndTrim(envOrDefault("CORS_ALLOWED_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173")),
	}
}

const MinJWTSecretLen = 32

func (c *Config) Validate() error {
	var errs []error
	if len(c.JwtSecret) < MinJWTSecretLen {
		errs = append(errs, fmt.Errorf("JWT_SECRET must be at least %d characters (got %d)", MinJWTSecretLen, len(c.JwtSecret)))
	}
	if c.WebhookToken == "" {
		errs = append(errs, errors.New("WEBHOOK_TOKEN must be set"))
	}
	return errors.Join(errs...)
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func splitAndTrim(csv string) []string {
	parts := strings.Split(csv, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
