package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"body/internal/config"
	"body/internal/server"
	"body/internal/termux"
	"body/internal/tools"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	cfg, err := config.Load()
	if err != nil {
		logger.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	if cfg.AuthToken == "" && !isLoopbackAddr(cfg.Addr) {
		logger.Warn("AUTH_TOKEN is unset on a non-loopback listen address; ensure upstream authentication is enforced", "addr", cfg.Addr)
	}

	deps := tools.Deps{
		Runner:  termux.NewExecRunner(cfg.CommandTimeout),
		Locks:   termux.NewLocks(),
		TempDir: cfg.TempDir,
	}

	httpServer := &http.Server{
		Addr:              cfg.Addr,
		Handler:           server.NewHandler(cfg, deps, logger),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("starting body MCP server",
			"addr", cfg.Addr,
			"auth_token_set", cfg.AuthToken != "",
			"command_timeout", cfg.CommandTimeout.String(),
		)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
	}()

	select {
	case err := <-serveErr:
		logger.Error("http server error", "error", err)
		os.Exit(1)
	case <-ctx.Done():
		logger.Info("shutting down body MCP server")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
		os.Exit(1)
	}
}

func isLoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
