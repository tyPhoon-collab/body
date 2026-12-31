package tools

import (
	"context"
	"time"

	"body/internal/termux"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// OKOutput is returned by action tools that succeed without extra payload.
type OKOutput struct {
	OK bool `json:"ok"`
}

// Deps bundles dependencies shared across tool handlers.
type Deps struct {
	Runner  termux.Runner
	Locks   *termux.Locks
	TempDir string
	Sleep   func(context.Context, time.Duration) error
}

// Register registers all tools on the given MCP server.
func Register(s *mcp.Server, deps Deps) {
	registerContext(s, deps)
	registerSense(s, deps)
	registerLook(s, deps)
	registerListen(s, deps)
	registerSpeak(s, deps)
	registerNotify(s, deps)
	registerAttention(s, deps)
}
