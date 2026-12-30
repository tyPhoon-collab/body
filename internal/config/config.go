package config

import (
	"fmt"
	"os"
	"strings"
	"time"
)

const (
	DefaultAddr           = "127.0.0.1:8080"
	DefaultCommandTimeout = 15 * time.Second
)

// Config holds runtime settings loaded from environment variables.
type Config struct {
	Addr           string
	AuthToken      string
	CommandTimeout time.Duration
	TempDir        string
}

// Load reads configuration from environment variables with safe defaults.
func Load() (Config, error) {
	cfg := Config{
		Addr:           DefaultAddr,
		CommandTimeout: DefaultCommandTimeout,
	}

	if v, ok := os.LookupEnv("ADDR"); ok && strings.TrimSpace(v) != "" {
		cfg.Addr = strings.TrimSpace(v)
	}
	if v, ok := os.LookupEnv("AUTH_TOKEN"); ok {
		cfg.AuthToken = strings.TrimSpace(v)
	}
	if v, ok := os.LookupEnv("COMMAND_TIMEOUT"); ok && strings.TrimSpace(v) != "" {
		d, err := time.ParseDuration(strings.TrimSpace(v))
		if err != nil || d <= 0 {
			return Config{}, fmt.Errorf("invalid COMMAND_TIMEOUT %q: must be a positive duration", v)
		}
		cfg.CommandTimeout = d
	}
	if v, ok := os.LookupEnv("TMPDIR"); ok && strings.TrimSpace(v) != "" {
		cfg.TempDir = strings.TrimSpace(v)
	}

	return cfg, nil
}
