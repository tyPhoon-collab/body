package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"body/internal/termux"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	defaultListenDurationSec = 5
	minListenDurationSec     = 1
	maxListenDurationSec     = 30

	listenSampleRate      = "16000"
	listenPollInterval    = 200 * time.Millisecond
	listenMaxPollAttempts = 25 // up to 5s after nominal duration
	listenCleanupTimeout  = 5 * time.Second
)

type ListenInput struct {
	DurationSec int `json:"duration_sec,omitempty" jsonschema:"Recording duration in seconds, 1-30 (default 5)"`
}

func registerListen(s *mcp.Server, deps Deps) {
	mcp.AddTool[ListenInput, any](s, &mcp.Tool{
		Name:        "listen",
		Description: "Record ambient audio with the Android microphone for a limited duration (1-30 seconds) and return AAC audio (audio/mp4).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ListenInput) (*mcp.CallToolResult, any, error) {
		durationSec := in.DurationSec
		if durationSec == 0 {
			durationSec = defaultListenDurationSec
		}
		if durationSec < minListenDurationSec || durationSec > maxListenDurationSec {
			return nil, nil, fmt.Errorf("duration_sec must be between %d and %d, got %d", minListenDurationSec, maxListenDurationSec, durationSec)
		}

		if err := deps.Locks.Microphone.Lock(ctx); err != nil {
			return nil, nil, err
		}
		defer deps.Locks.Microphone.Unlock()

		tmpDir, err := os.MkdirTemp(deps.TempDir, "body-listen-*")
		if err != nil {
			return nil, nil, fmt.Errorf("create temp audio dir: %w", err)
		}
		defer os.RemoveAll(tmpDir)

		outPath := filepath.Join(tmpDir, "audio.m4a")
		if err := termux.RunChecked(
			ctx,
			deps.Runner,
			"",
			"termux-microphone-record",
			"-f", outPath,
			"-l", strconv.Itoa(durationSec),
			"-e", "aac",
			"-r", listenSampleRate,
			"-c", "1",
		); err != nil {
			return nil, nil, err
		}

		stopped := false
		defer func() {
			if !stopped {
				cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), listenCleanupTimeout)
				defer cancel()
				_, _ = deps.Runner.Run(cleanupCtx, "", "termux-microphone-record", "-q")
			}
		}()

		sleepFn := deps.Sleep
		if sleepFn == nil {
			sleepFn = sleepWithContext
		}

		if err := sleepFn(ctx, time.Duration(durationSec)*time.Second); err != nil {
			return nil, nil, err
		}

		for range listenMaxPollAttempts {
			info, err := termux.RunJSON(ctx, deps.Runner, "termux-microphone-record", "-i")
			if err != nil {
				return nil, nil, err
			}
			isRec, err := isMicrophoneRecording(info)
			if err != nil {
				return nil, nil, err
			}
			if !isRec {
				stopped = true
				break
			}
			if err := sleepFn(ctx, listenPollInterval); err != nil {
				return nil, nil, err
			}
		}
		if !stopped {
			return nil, nil, fmt.Errorf("termux-microphone-record did not stop after %ds", durationSec)
		}

		stat, err := os.Stat(outPath)
		if err != nil {
			return nil, nil, fmt.Errorf("stat recorded audio: %w", err)
		}
		if stat.Size() == 0 {
			return nil, nil, fmt.Errorf("termux-microphone-record produced an empty file (microphone may be unavailable or denied)")
		}

		raw, err := os.ReadFile(outPath)
		if err != nil {
			return nil, nil, fmt.Errorf("read recorded audio: %w", err)
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.AudioContent{
					Data:     raw,
					MIMEType: "audio/mp4",
				},
			},
		}, nil, nil
	})
}

func isMicrophoneRecording(v any) (bool, error) {
	obj, ok := v.(map[string]any)
	if !ok {
		return false, fmt.Errorf("unexpected termux-microphone-record -i response type %T", v)
	}
	raw, exists := obj["isRecording"]
	if !exists {
		return false, fmt.Errorf("termux-microphone-record -i response missing isRecording field")
	}
	b, ok := raw.(bool)
	if !ok {
		return false, fmt.Errorf("termux-microphone-record -i isRecording has unexpected type %T", raw)
	}
	return b, nil
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
