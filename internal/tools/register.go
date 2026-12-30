package tools

import (
	"body/internal/termux"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Options controls runtime parameters for tools.
type Options struct {
	TempDir string
}

// OKOutput is returned by action tools that succeed without extra payload.
type OKOutput struct {
	OK bool `json:"ok"`
}

// Deps bundles dependencies shared across tool handlers.
type Deps struct {
	Runner  termux.Runner
	Locks   *termux.Locks
	Options Options
}

// Register registers all MVP tools on the given MCP server.
func Register(s *mcp.Server, deps Deps) {
	registerContext(s, deps)
	registerSense(s, deps)
	registerLook(s, deps)
	registerSpeak(s, deps)
	registerNotify(s, deps)
	registerAttention(s, deps)
}
