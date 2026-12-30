package tools

import (
	"context"
	"fmt"
	"strings"

	"body/internal/termux"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type NotifyInput struct {
	Title   string `json:"title" jsonschema:"Notification title"`
	Message string `json:"message" jsonschema:"Notification body text"`
	ID      string `json:"id,omitempty" jsonschema:"Optional notification ID to replace an existing notification"`
}

func registerNotify(s *mcp.Server, deps Deps) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "notify",
		Description: "Show a notification on the Android device via termux-notification.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in NotifyInput) (*mcp.CallToolResult, OKOutput, error) {
		title := strings.TrimSpace(in.Title)
		message := strings.TrimSpace(in.Message)
		if title == "" {
			return nil, OKOutput{}, fmt.Errorf("title is required")
		}
		if message == "" {
			return nil, OKOutput{}, fmt.Errorf("message is required")
		}

		args := []string{"--title", title, "--content", message}
		if id := strings.TrimSpace(in.ID); id != "" {
			args = append(args, "--id", id)
		}

		if err := deps.Locks.Notification.Lock(ctx); err != nil {
			return nil, OKOutput{}, err
		}
		defer deps.Locks.Notification.Unlock()

		stdout, err := deps.Runner.Run(ctx, "", "termux-notification", args...)
		if err != nil {
			return nil, OKOutput{}, err
		}
		if err := termux.CheckOutputError("termux-notification", stdout); err != nil {
			return nil, OKOutput{}, err
		}

		return nil, OKOutput{OK: true}, nil
	})
}
