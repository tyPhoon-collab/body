package config

import (
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	t.Run("defaults", func(t *testing.T) {
		t.Setenv("ADDR", "")
		t.Setenv("AUTH_TOKEN", "")
		t.Setenv("COMMAND_TIMEOUT", "")
		t.Setenv("TMPDIR", "")

		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() unexpected error: %v", err)
		}
		if cfg.Addr != DefaultAddr {
			t.Fatalf("expected Addr %q, got %q", DefaultAddr, cfg.Addr)
		}
		if cfg.CommandTimeout != DefaultCommandTimeout {
			t.Fatalf("expected CommandTimeout %v, got %v", DefaultCommandTimeout, cfg.CommandTimeout)
		}
		if cfg.AuthToken != "" || cfg.TempDir != "" {
			t.Fatalf("expected empty AuthToken/TempDir, got %+v", cfg)
		}
	})

	t.Run("custom values", func(t *testing.T) {
		t.Setenv("ADDR", " 127.0.0.1:9090 ")
		t.Setenv("AUTH_TOKEN", " tok123 ")
		t.Setenv("COMMAND_TIMEOUT", "30s")
		t.Setenv("TMPDIR", "/tmp/custom")

		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() unexpected error: %v", err)
		}
		if cfg.Addr != "127.0.0.1:9090" || cfg.AuthToken != "tok123" || cfg.CommandTimeout != 30*time.Second || cfg.TempDir != "/tmp/custom" {
			t.Fatalf("unexpected config: %+v", cfg)
		}
	})

	for _, invalid := range []string{"not-a-duration", "0s", "-5s"} {
		t.Run("invalid timeout "+invalid, func(t *testing.T) {
			t.Setenv("COMMAND_TIMEOUT", invalid)
			if _, err := Load(); err == nil {
				t.Fatalf("expected error for COMMAND_TIMEOUT=%q, got nil", invalid)
			}
		})
	}
}
