package server

import (
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strings"

	"body/internal/config"
	"body/internal/tools"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const Version = "0.1.0"

// NewHandler constructs the HTTP handler serving /healthz and /mcp.
func NewHandler(cfg config.Config, deps tools.Deps, logger *slog.Logger) http.Handler {
	mcpServer := mcp.NewServer(&mcp.Implementation{
		Name:    "body",
		Version: Version,
	}, nil)
	tools.Register(mcpServer, deps)

	// Stateless mode avoids session-loss errors across device/process restarts.
	// DisableLocalhostProtection is required because cloudflared forwards requests
	// to 127.0.0.1 while preserving the public Host header.
	var mcpHandler http.Handler = mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return mcpServer },
		&mcp.StreamableHTTPOptions{
			Stateless:                  true,
			DisableLocalhostProtection: true,
			Logger:                     logger,
		},
	)

	if cfg.AuthToken != "" {
		mcpHandler = bearerAuthMiddleware(cfg.AuthToken, mcpHandler)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}` + "\n"))
	})
	mux.Handle("/mcp", mcpHandler)

	return mux
}

func bearerAuthMiddleware(expectedToken string, next http.Handler) http.Handler {
	expected := []byte(expectedToken)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		token, ok := strings.CutPrefix(auth, "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(token), expected) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="body"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
