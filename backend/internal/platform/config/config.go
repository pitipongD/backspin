// Package config loads process configuration from the environment.
// DatabaseURL is a secret: Config never prints it, and nothing should log a Config value field by field.
package config

import (
	"fmt"
	"strings"
)

// Config holds the API process settings.
type Config struct {
	// AppEnv is one of local, test, staging, production.
	AppEnv string
	// APIAddr is the listen address, for example 127.0.0.1:8080.
	APIAddr string
	// DatabaseURL is the runtime-role connection URL. It contains a password and must never be logged.
	DatabaseURL string
}

// String returns a safe summary without secrets (used by %v and %s).
func (c Config) String() string {
	return fmt.Sprintf("Config{AppEnv:%s APIAddr:%s DatabaseURL:%s}", c.AppEnv, c.APIAddr, redacted(c.DatabaseURL))
}

// GoString keeps %#v from exposing the database URL.
func (c Config) GoString() string { return c.String() }

func redacted(v string) string {
	if v == "" {
		return "(unset)"
	}
	return "(set, redacted)"
}

var validEnvs = map[string]bool{"local": true, "test": true, "staging": true, "production": true}

// Load reads settings through getenv (os.Getenv in production) so tests need no real environment.
// DATABASE_URL is required outside APP_ENV=test.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		AppEnv:      valueOr(getenv("APP_ENV"), "local"),
		APIAddr:     valueOr(getenv("API_ADDR"), "127.0.0.1:8080"),
		DatabaseURL: strings.TrimSpace(getenv("DATABASE_URL")),
	}
	if !validEnvs[cfg.AppEnv] {
		return Config{}, fmt.Errorf("APP_ENV must be one of local, test, staging, production (got %q)", cfg.AppEnv)
	}
	if !strings.Contains(cfg.APIAddr, ":") {
		return Config{}, fmt.Errorf("API_ADDR must be host:port (got %q)", cfg.APIAddr)
	}
	if cfg.DatabaseURL == "" && cfg.AppEnv != "test" {
		return Config{}, fmt.Errorf("DATABASE_URL is required when APP_ENV is %s", cfg.AppEnv)
	}
	return cfg, nil
}

func valueOr(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return strings.TrimSpace(v)
}
