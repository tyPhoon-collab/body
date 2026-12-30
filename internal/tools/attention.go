package tools

import (
	"context"
	"fmt"
	"strconv"

	"body/internal/termux"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	defaultVibrateMs = 300
	maxVibrateMs     = 5000
)

type AttentionInput struct {
	VibrateMs *int  `json:"vibrate_ms,omitempty" jsonschema:"Vibration duration in milliseconds (0-5000). Defaults to 300 when torch is omitted; set 0 to skip vibration."`
	Torch     *bool `json:"torch,omitempty" jsonschema:"Optional flashlight control: true turns torch on, false turns torch off, omitted leaves torch unchanged."`
}

func registerAttention(s *mcp.Server, deps Deps) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "attention",
		Description: "Get the user's attention on the Android device by vibrating and/or toggling the flashlight (torch).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in AttentionInput) (*mcp.CallToolResult, OKOutput, error) {
		vibrateMs := 0
		if in.VibrateMs != nil {
			vibrateMs = *in.VibrateMs
		} else if in.Torch == nil {
			vibrateMs = defaultVibrateMs
		}

		if vibrateMs < 0 || vibrateMs > maxVibrateMs {
			return nil, OKOutput{}, fmt.Errorf("vibrate_ms must be between 0 and %d, got %d", maxVibrateMs, vibrateMs)
		}
		if vibrateMs == 0 && in.Torch == nil {
			return nil, OKOutput{}, fmt.Errorf("nothing to do: specify vibrate_ms > 0 or torch")
		}

		if err := deps.Locks.Attention.Lock(ctx); err != nil {
			return nil, OKOutput{}, err
		}
		defer deps.Locks.Attention.Unlock()

		if vibrateMs > 0 {
			stdout, err := deps.Runner.Run(ctx, "", "termux-vibrate", "-d", strconv.Itoa(vibrateMs))
			if err != nil {
				return nil, OKOutput{}, err
			}
			if err := termux.CheckOutputError("termux-vibrate", stdout); err != nil {
				return nil, OKOutput{}, err
			}
		}

		if in.Torch != nil {
			state := "off"
			if *in.Torch {
				state = "on"
			}
			stdout, err := deps.Runner.Run(ctx, "", "termux-torch", state)
			if err != nil {
				return nil, OKOutput{}, err
			}
			if err := termux.CheckOutputError("termux-torch", stdout); err != nil {
				return nil, OKOutput{}, err
			}
		}

		return nil, OKOutput{OK: true}, nil
	})
}
