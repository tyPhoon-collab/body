package termux

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

// Runner executes termux-* commands without invoking a shell.
type Runner interface {
	Run(ctx context.Context, stdin string, name string, args ...string) ([]byte, error)
}

// ExecRunner executes commands via os/exec with a default timeout.
type ExecRunner struct {
	DefaultTimeout time.Duration
}

// NewExecRunner creates an ExecRunner with the given default timeout.
func NewExecRunner(defaultTimeout time.Duration) *ExecRunner {
	if defaultTimeout <= 0 {
		defaultTimeout = 15 * time.Second
	}
	return &ExecRunner{DefaultTimeout: defaultTimeout}
}

// Run executes name with args directly (no shell) and returns stdout.
func (r *ExecRunner) Run(ctx context.Context, stdin string, name string, args ...string) ([]byte, error) {
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, r.DefaultTimeout)
		defer cancel()
	}

	cmd := exec.CommandContext(ctx, name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}

	err := cmd.Run()
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("%s timed out: %w", name, ctx.Err())
		}
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg == "" {
			errMsg = strings.TrimSpace(stdout.String())
		}
		if errMsg != "" {
			return nil, fmt.Errorf("%s failed: %w: %s", name, err, errMsg)
		}
		return nil, fmt.Errorf("%s failed: %w", name, err)
	}

	return stdout.Bytes(), nil
}

// RunChecked executes a command and checks stdout for Termux:API's exit-0 JSON error pattern.
func RunChecked(ctx context.Context, runner Runner, stdin string, name string, args ...string) error {
	stdout, err := runner.Run(ctx, stdin, name, args...)
	if err != nil {
		return err
	}
	return CheckOutputError(name, stdout)
}

// RunJSON executes a command that returns a single JSON value and validates that no "error" key is present.
func RunJSON(ctx context.Context, runner Runner, name string, args ...string) (any, error) {
	items, err := RunJSONStream(ctx, runner, name, args...)
	if err != nil {
		return nil, err
	}
	if len(items) != 1 {
		return nil, fmt.Errorf("%s returned %d JSON values, expected 1", name, len(items))
	}
	return items[0], nil
}

// RunJSONStream executes a command that outputs one or more concatenated JSON values
// (such as `termux-sensor -n 2`) and validates that no value contains an "error" key.
func RunJSONStream(ctx context.Context, runner Runner, name string, args ...string) ([]any, error) {
	out, err := runner.Run(ctx, "", name, args...)
	if err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(out)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("%s returned empty output", name)
	}

	dec := json.NewDecoder(bytes.NewReader(trimmed))
	var items []any
	for {
		var parsed any
		err := dec.Decode(&parsed)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%s returned invalid JSON: %w", name, err)
		}
		if errMsg := extractJSONError(parsed); errMsg != "" {
			return nil, fmt.Errorf("%s error: %s", name, errMsg)
		}
		items = append(items, parsed)
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("%s returned empty output", name)
	}
	return items, nil
}

// CheckOutputError inspects stdout for Termux:API's exit-0 JSON error pattern ({"error": "..."}).
func CheckOutputError(name string, stdout []byte) error {
	trimmed := bytes.TrimSpace(stdout)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil
	}
	var obj map[string]any
	if err := json.Unmarshal(trimmed, &obj); err != nil {
		return nil
	}
	if errMsg := extractJSONError(obj); errMsg != "" {
		return fmt.Errorf("%s error: %s", name, errMsg)
	}
	return nil
}

func extractJSONError(v any) string {
	obj, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	raw, exists := obj["error"]
	if !exists || raw == nil {
		return ""
	}
	switch val := raw.(type) {
	case string:
		return strings.TrimSpace(val)
	default:
		b, err := json.Marshal(val)
		if err != nil {
			return fmt.Sprintf("%v", val)
		}
		return string(b)
	}
}
