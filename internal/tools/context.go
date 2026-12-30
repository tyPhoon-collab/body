package tools

import (
	"context"
	"sync"

	"body/internal/termux"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type ContextInput struct {
	IncludeLocation bool `json:"include_location,omitempty" jsonschema:"Include coarse last-known network location (default false)"`
}

type ContextOutput struct {
	Battery  any `json:"battery"`
	WiFi     any `json:"wifi"`
	Volume   any `json:"volume"`
	Location any `json:"location,omitempty"`
}

func registerContext(s *mcp.Server, deps Deps) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_context",
		Description: "Get current Android device state in one call: battery status, Wi-Fi connection info, audio volumes, and optionally last-known network location. Individual failures are returned as {\"error\": \"...\"} without failing the whole call.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ContextInput) (*mcp.CallToolResult, ContextOutput, error) {
		var (
			out ContextOutput
			wg  sync.WaitGroup
		)

		wg.Go(func() { out.Battery = runJSONOrError(ctx, deps.Runner, "termux-battery-status") })
		wg.Go(func() { out.WiFi = runJSONOrError(ctx, deps.Runner, "termux-wifi-connectioninfo") })
		wg.Go(func() { out.Volume = runJSONOrError(ctx, deps.Runner, "termux-volume") })

		if in.IncludeLocation {
			wg.Go(func() {
				if err := deps.Locks.Location.Lock(ctx); err != nil {
					out.Location = map[string]string{"error": err.Error()}
					return
				}
				defer deps.Locks.Location.Unlock()
				out.Location = runJSONOrError(ctx, deps.Runner, "termux-location", "-p", "network", "-r", "last")
			})
		}

		wg.Wait()
		return nil, out, nil
	})
}

func runJSONOrError(ctx context.Context, runner termux.Runner, name string, args ...string) any {
	val, err := termux.RunJSON(ctx, runner, name, args...)
	if err != nil {
		return map[string]string{"error": err.Error()}
	}
	return val
}
