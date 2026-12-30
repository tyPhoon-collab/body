package tools

import (
	"context"
	"fmt"
	"os"
	"strings"

	"body/internal/termux"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	defaultLookMaxWidth = 1024
	minLookMaxWidth     = 128
	maxLookMaxWidth     = 2048
)

type LookInput struct {
	Camera   string `json:"camera,omitempty" jsonschema:"Camera to use: 'back' or 'front' (default 'back')"`
	MaxWidth int    `json:"max_width,omitempty" jsonschema:"Maximum longest edge in pixels for the returned JPEG, 128-2048 (default 1024)"`
}

func registerLook(s *mcp.Server, deps Deps) {
	mcp.AddTool[LookInput, any](s, &mcp.Tool{
		Name:        "look",
		Description: "Capture a photo with the Android back or front camera and return a resized JPEG image.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in LookInput) (*mcp.CallToolResult, any, error) {
		cam := strings.ToLower(strings.TrimSpace(in.Camera))
		if cam == "" {
			cam = "back"
		}
		var camID string
		switch cam {
		case "back":
			camID = "0"
		case "front":
			camID = "1"
		default:
			return nil, nil, fmt.Errorf("camera must be 'back' or 'front', got %q", in.Camera)
		}

		maxWidth := in.MaxWidth
		if maxWidth == 0 {
			maxWidth = defaultLookMaxWidth
		}
		if maxWidth < minLookMaxWidth || maxWidth > maxLookMaxWidth {
			return nil, nil, fmt.Errorf("max_width must be between %d and %d, got %d", minLookMaxWidth, maxLookMaxWidth, maxWidth)
		}

		if err := deps.Locks.Camera.Lock(ctx); err != nil {
			return nil, nil, err
		}
		defer deps.Locks.Camera.Unlock()

		tmpFile, err := os.CreateTemp(deps.Options.TempDir, "body-look-*.jpg")
		if err != nil {
			return nil, nil, fmt.Errorf("create temp photo file: %w", err)
		}
		tmpPath := tmpFile.Name()
		if err := tmpFile.Close(); err != nil {
			_ = os.Remove(tmpPath)
			return nil, nil, fmt.Errorf("close temp photo file: %w", err)
		}
		defer os.Remove(tmpPath)

		stdout, err := deps.Runner.Run(ctx, "", "termux-camera-photo", "-c", camID, tmpPath)
		if err != nil {
			return nil, nil, err
		}
		if err := termux.CheckOutputError("termux-camera-photo", stdout); err != nil {
			return nil, nil, err
		}

		info, err := os.Stat(tmpPath)
		if err != nil {
			return nil, nil, fmt.Errorf("stat captured photo: %w", err)
		}
		if info.Size() == 0 {
			return nil, nil, fmt.Errorf("termux-camera-photo produced an empty file (camera may be unavailable or denied)")
		}

		raw, err := os.ReadFile(tmpPath)
		if err != nil {
			return nil, nil, fmt.Errorf("read captured photo: %w", err)
		}

		resized, err := termux.ResizeJPEG(raw, maxWidth, termux.DefaultJPEGQuality)
		if err != nil {
			return nil, nil, fmt.Errorf("resize captured photo: %w", err)
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.ImageContent{
					Data:     resized,
					MIMEType: "image/jpeg",
				},
			},
		}, nil, nil
	})
}
