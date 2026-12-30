package tools

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"body/internal/termux"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const maxSpeakRunes = 1000

type SpeakInput struct {
	Text string `json:"text" jsonschema:"Text to speak aloud on the Android device (max 1000 characters)"`
}

func registerSpeak(s *mcp.Server, deps Deps) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "speak",
		Description: "Speak text aloud on the Android device using text-to-speech (termux-tts-speak).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in SpeakInput) (*mcp.CallToolResult, OKOutput, error) {
		text := strings.TrimSpace(in.Text)
		if text == "" {
			return nil, OKOutput{}, fmt.Errorf("text is required")
		}
		if utf8.RuneCountInString(text) > maxSpeakRunes {
			return nil, OKOutput{}, fmt.Errorf("text exceeds maximum length of %d characters", maxSpeakRunes)
		}

		if err := deps.Locks.TTS.Lock(ctx); err != nil {
			return nil, OKOutput{}, err
		}
		defer deps.Locks.TTS.Unlock()

		// Pass text via stdin to avoid flag parsing issues when text starts with '-'.
		stdout, err := deps.Runner.Run(ctx, text, "termux-tts-speak")
		if err != nil {
			return nil, OKOutput{}, err
		}
		if err := termux.CheckOutputError("termux-tts-speak", stdout); err != nil {
			return nil, OKOutput{}, err
		}

		return nil, OKOutput{OK: true}, nil
	})
}
