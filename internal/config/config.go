package config

import (
	"fmt"
	"os"
	"strings"
)

const defaultHTTPAddr = ":8080"

// Config contains process-level configuration.
type Config struct {
	HTTPAddr    string
	DatabaseURL string
}

// Load reads and validates configuration from the environment.
func Load() (Config, error) {
	addr := strings.TrimSpace(os.Getenv("LINKSPAN_HTTP_ADDR"))
	if addr == "" {
		addr = defaultHTTPAddr
	}
	if strings.ContainsAny(addr, "\r\n") {
		return Config{}, fmt.Errorf("LINKSPAN_HTTP_ADDR must not contain newline characters")
	}

	databaseURL := strings.TrimSpace(os.Getenv("LINKSPAN_DATABASE_URL"))
	if databaseURL == "" {
		return Config{}, fmt.Errorf("LINKSPAN_DATABASE_URL is required")
	}
	if strings.ContainsAny(databaseURL, "\r\n") {
		return Config{}, fmt.Errorf("LINKSPAN_DATABASE_URL must not contain newline characters")
	}

	return Config{HTTPAddr: addr, DatabaseURL: databaseURL}, nil
}
