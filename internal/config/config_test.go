package config

import (
	"testing"
)

func TestLoadDefaultsHTTPAddress(t *testing.T) {
	t.Setenv("LINKSPAN_HTTP_ADDR", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Fatalf("HTTPAddr = %q, want %q", cfg.HTTPAddr, ":8080")
	}
}

func TestLoadUsesConfiguredHTTPAddress(t *testing.T) {
	t.Setenv("LINKSPAN_HTTP_ADDR", "127.0.0.1:9090")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.HTTPAddr != "127.0.0.1:9090" {
		t.Fatalf("HTTPAddr = %q, want %q", cfg.HTTPAddr, "127.0.0.1:9090")
	}
}

func TestLoadRejectsNewlineInHTTPAddress(t *testing.T) {
	t.Setenv("LINKSPAN_HTTP_ADDR", ":8080\nX-Injected: true")

	if _, err := Load(); err == nil {
		t.Fatal("Load() error = nil, want validation error")
	}
}
