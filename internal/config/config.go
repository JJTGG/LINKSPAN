package config

import (
	"fmt"
	"os"
	"strings"
)

const defaultHTTPAddr = ":8080"

// Config contains process-level configuration.
type Config struct {
	HTTPAddr string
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

	return Config{HTTPAddr: addr}, nil
}
