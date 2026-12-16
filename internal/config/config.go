// Package config loads service configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Config holds runtime configuration for the service.
type Config struct {
	Port           string
	DatabaseURL    string
	BaseURL        *url.URL
	LogLevel       slog.Level
	RedirectStatus int
	MigrateOnStart bool
}

// Load reads configuration using getenv (normally os.Getenv).
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		Port:           withDefault(getenv("PORT"), "8080"),
		DatabaseURL:    getenv("DATABASE_URL"),
		RedirectStatus: http.StatusFound,
		MigrateOnStart: true,
	}

	var errs []error

	if cfg.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}

	if _, err := strconv.ParseUint(cfg.Port, 10, 16); err != nil {
		errs = append(errs, fmt.Errorf("PORT %q is not a valid port", cfg.Port))
	}

	rawBase := withDefault(getenv("BASE_URL"), "http://localhost:"+cfg.Port)
	base, err := url.Parse(strings.TrimRight(rawBase, "/"))
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" {
		errs = append(errs, fmt.Errorf("BASE_URL %q must be an absolute http(s) URL", rawBase))
	} else {
		cfg.BaseURL = base
	}

	if err := cfg.LogLevel.UnmarshalText([]byte(withDefault(getenv("LOG_LEVEL"), "info"))); err != nil {
		errs = append(errs, fmt.Errorf("LOG_LEVEL: %w", err))
	}

	switch v := getenv("REDIRECT_STATUS"); v {
	case "", "302":
	case "301":
		cfg.RedirectStatus = http.StatusMovedPermanently
	default:
		errs = append(errs, fmt.Errorf("REDIRECT_STATUS %q must be 301 or 302", v))
	}

	if v := getenv("MIGRATE_ON_START"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("MIGRATE_ON_START %q is not a boolean", v))
		}
		cfg.MigrateOnStart = b
	}

	return cfg, errors.Join(errs...)
}

func withDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
