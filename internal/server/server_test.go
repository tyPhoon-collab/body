package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"body/internal/config"
	"body/internal/server"
	"body/internal/termux"
	"body/internal/tools"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type recordedCall struct {
	Stdin string
	Name  string
	Args  []string
}

type fakeRunner struct {
	mu    sync.Mutex
	calls []recordedCall
	fn    func(ctx context.Context, stdin string, name string, args ...string) ([]byte, error)
}

func (f *fakeRunner) Run(ctx context.Context, stdin string, name string, args ...string) ([]byte, error) {
	f.mu.Lock()
	f.calls = append(f.calls, recordedCall{
		Stdin: stdin,
		Name:  name,
		Args:  slices.Clone(args),
	})
	f.mu.Unlock()
	return f.fn(ctx, stdin, name, args...)
}

func (f *fakeRunner) Calls() []recordedCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func newInMemoryHTTPClient(h http.Handler, headers http.Header) *http.Client {
	return &http.Client{
		Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
			cloned := req.Clone(req.Context())
			if cloned.RemoteAddr == "" {
				cloned.RemoteAddr = "127.0.0.1:54321"
			}
			for k, vals := range headers {
				for _, v := range vals {
					cloned.Header.Add(k, v)
				}
			}
			if host := headers.Get("Host"); host != "" {
				cloned.Host = host
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, cloned)
			return rec.Result(), nil
		}),
	}
}

func newTestClientSession(t *testing.T, h http.Handler, headers http.Header) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0.0.1"}, nil)
	transport := &mcp.StreamableClientTransport{
		Endpoint:   "http://127.0.0.1:8080/mcp",
		HTTPClient: newInMemoryHTTPClient(h, headers),
	}
	session, err := client.Connect(context.Background(), transport, nil)
	if err != nil {
		t.Fatalf("connect mcp client: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func makeSampleJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{R: 50, G: 100, B: 150, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatalf("encode sample jpeg: %v", err)
	}
	return buf.Bytes()
}

func TestHealthzAndAuth(t *testing.T) {
	cfg := config.Config{
		Addr:      "127.0.0.1:8080",
		AuthToken: "secret-token",
	}
	runner := &fakeRunner{fn: func(context.Context, string, string, ...string) ([]byte, error) {
		return []byte(`{}`), nil
	}}
	h := server.NewHandler(cfg, tools.Deps{Runner: runner, Locks: termux.NewLocks()}, nil)
	httpClient := newInMemoryHTTPClient(h, nil)

	// /healthz works without auth
	resp, err := httpClient.Get("http://127.0.0.1:8080/healthz")
	if err != nil {
		t.Fatalf("GET /healthz failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /healthz, got %d", resp.StatusCode)
	}

	// /mcp rejects missing or invalid bearer token
	req, _ := http.NewRequest(http.MethodPost, "http://127.0.0.1:8080/mcp", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	unauthResp, err := httpClient.Do(req)
	if err != nil {
		t.Fatalf("POST /mcp without auth failed: %v", err)
	}
	_ = unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without auth, got %d", unauthResp.StatusCode)
	}

	// /mcp succeeds with valid bearer token
	session := newTestClientSession(t, h, http.Header{
		"Authorization": []string{"Bearer secret-token"},
	})
	listed, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools failed: %v", err)
	}
	if len(listed.Tools) != 7 {
		t.Fatalf("expected 7 tools, got %d", len(listed.Tools))
	}
}

func TestCloudflareTunnelPublicHostHeaderAllowed(t *testing.T) {
	// Zero Trust mode: no AUTH_TOKEN, public Host header forwarded to loopback.
	cfg := config.Config{Addr: "127.0.0.1:8080"}
	runner := &fakeRunner{fn: func(context.Context, string, string, ...string) ([]byte, error) {
		return []byte(`{}`), nil
	}}
	h := server.NewHandler(cfg, tools.Deps{Runner: runner, Locks: termux.NewLocks()}, nil)

	session := newTestClientSession(t, h, http.Header{
		"Host": []string{"body.example.com"},
	})
	listed, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools via public Host header failed: %v", err)
	}
	if len(listed.Tools) != 7 {
		t.Fatalf("expected 7 tools, got %d", len(listed.Tools))
	}
}

func TestToolsEndToEnd(t *testing.T) {
	tmpDir := t.TempDir()
	sampleJPEG := makeSampleJPEG(t, 1600, 1200)
	sampleAudio := []byte("fake-m4a-audio-bytes")
	var lookEmptyFile bool
	var listenEmptyFile bool
	var listenStuckRecording bool
	var listenInfoCalls int

	runner := &fakeRunner{
		fn: func(_ context.Context, _ string, name string, args ...string) ([]byte, error) {
			switch name {
			case "termux-battery-status":
				return []byte(`{"percentage":72,"status":"DISCHARGING"}`), nil
			case "termux-wifi-connectioninfo":
				return nil, errors.New("wifi disabled")
			case "termux-volume":
				return []byte(`[{"stream":"music","volume":5,"max_volume":15}]`), nil
			case "termux-location":
				return []byte(`{"latitude":35.68,"longitude":139.76}`), nil
			case "termux-sensor":
				if slices.Contains(args, "INVALID") {
					return []byte(`{"error":"sensor not found"}`), nil
				}
				if slices.Contains(args, "2") {
					return []byte("{\"LIGHT\":{\"values\":[123.4]}}\n{\"LIGHT\":{\"values\":[124.0]}}\n"), nil
				}
				return []byte(`{"LIGHT":{"values":[123.4]}}`), nil
			case "termux-camera-photo":
				outPath := args[len(args)-1]
				if lookEmptyFile {
					return nil, os.WriteFile(outPath, nil, 0o600)
				}
				return nil, os.WriteFile(outPath, sampleJPEG, 0o600)
			case "termux-microphone-record":
				if slices.Contains(args, "-i") {
					listenInfoCalls++
					if listenStuckRecording || listenInfoCalls == 1 {
						return []byte(`{"isRecording":true}`), nil
					}
					return []byte(`{"isRecording":false}`), nil
				}
				if slices.Contains(args, "-q") {
					return []byte(`Recording stopped`), nil
				}
				idx := slices.Index(args, "-f")
				if idx < 0 || idx+1 >= len(args) {
					return nil, errors.New("missing -f path")
				}
				outPath := args[idx+1]
				if listenEmptyFile {
					return []byte(`Recording started`), os.WriteFile(outPath, nil, 0o600)
				}
				return []byte(`Recording started`), os.WriteFile(outPath, sampleAudio, 0o600)
			case "termux-tts-speak", "termux-notification", "termux-vibrate", "termux-torch":
				return nil, nil
			default:
				return nil, errors.New("unexpected command: " + name)
			}
		},
	}

	cfg := config.Config{
		Addr:    "127.0.0.1:8080",
		TempDir: tmpDir,
	}
	deps := tools.Deps{
		Runner:  runner,
		Locks:   termux.NewLocks(),
		TempDir: tmpDir,
		Sleep:   func(context.Context, time.Duration) error { return nil },
	}
	h := server.NewHandler(cfg, deps, nil)
	session := newTestClientSession(t, h, nil)
	ctx := context.Background()

	// All 7 tools registered
	listed, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(listed.Tools) != 7 {
		t.Fatalf("expected 7 tools, got %d", len(listed.Tools))
	}

	// get_context: partial error in wifi, location included
	res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_context",
		Arguments: map[string]any{"include_location": true},
	})
	if err != nil || res.IsError {
		t.Fatalf("get_context failed: err=%v res=%#v", err, res)
	}
	textContent := res.Content[0].(*mcp.TextContent).Text
	var ctxOut map[string]any
	if err := json.Unmarshal([]byte(textContent), &ctxOut); err != nil {
		t.Fatalf("unmarshal get_context output: %v", err)
	}
	if _, hasErr := ctxOut["wifi"].(map[string]any)["error"]; !hasErr {
		t.Fatalf("expected wifi partial error, got %#v", ctxOut["wifi"])
	}
	if ctxOut["location"] == nil {
		t.Fatalf("expected location in output, got %#v", ctxOut)
	}

	// sense: multi-sample concatenated JSON and exit-0 error
	res, err = session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "sense",
		Arguments: map[string]any{"sensor": "LIGHT", "samples": 2},
	})
	if err != nil || res.IsError {
		t.Fatalf("sense failed: err=%v res=%#v", err, res)
	}
	var senseOut map[string]any
	if err := json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &senseOut); err != nil {
		t.Fatalf("unmarshal sense output: %v", err)
	}
	if samples, ok := senseOut["data"].([]any); !ok || len(samples) != 2 {
		t.Fatalf("expected 2 sensor samples, got %#v", senseOut["data"])
	}
	errRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "sense",
		Arguments: map[string]any{"sensor": "INVALID"},
	})
	if err != nil || !errRes.IsError {
		t.Fatalf("expected IsError=true for invalid sensor, got err=%v res=%#v", err, errRes)
	}

	// look: returns resized JPEG and cleans up temp file
	res, err = session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "look",
		Arguments: map[string]any{"camera": "front", "max_width": 800},
	})
	if err != nil || res.IsError {
		t.Fatalf("look failed: err=%v res=%#v", err, res)
	}
	imgContent, ok := res.Content[0].(*mcp.ImageContent)
	if !ok || imgContent.MIMEType != "image/jpeg" {
		t.Fatalf("expected image/jpeg content, got %#v", res.Content)
	}
	imgCfg, err := jpeg.DecodeConfig(bytes.NewReader(imgContent.Data))
	if err != nil {
		t.Fatalf("decode returned jpeg: %v", err)
	}
	if imgCfg.Width != 800 || imgCfg.Height != 600 {
		t.Fatalf("expected 800x600 resized image, got %dx%d", imgCfg.Width, imgCfg.Height)
	}

	// look: 0-byte file produces IsError=true
	lookEmptyFile = true
	errRes, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "look"})
	if err != nil || !errRes.IsError {
		t.Fatalf("expected IsError=true for empty camera file, got err=%v res=%#v", err, errRes)
	}
	lookEmptyFile = false

	// listen: returns audio/mp4 content and cleans up temp dir
	listenInfoCalls = 0
	res, err = session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "listen",
		Arguments: map[string]any{"duration_sec": 3},
	})
	if err != nil || res.IsError {
		t.Fatalf("listen failed: err=%v res=%#v", err, res)
	}
	audioContent, ok := res.Content[0].(*mcp.AudioContent)
	if !ok || audioContent.MIMEType != "audio/mp4" {
		t.Fatalf("expected audio/mp4 content, got %#v", res.Content)
	}
	if !bytes.Equal(audioContent.Data, sampleAudio) {
		t.Fatalf("unexpected audio bytes: got %q, want %q", audioContent.Data, sampleAudio)
	}

	// listen: invalid duration produces IsError=true
	errRes, err = session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "listen",
		Arguments: map[string]any{"duration_sec": 60},
	})
	if err != nil || !errRes.IsError {
		t.Fatalf("expected IsError=true for out-of-range duration_sec, got err=%v res=%#v", err, errRes)
	}

	// listen: 0-byte file produces IsError=true
	listenInfoCalls = 0
	listenEmptyFile = true
	errRes, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "listen"})
	if err != nil || !errRes.IsError {
		t.Fatalf("expected IsError=true for empty audio file, got err=%v res=%#v", err, errRes)
	}
	listenEmptyFile = false

	// listen: stuck recording returns IsError=true and calls -q cleanup
	listenStuckRecording = true
	errRes, err = session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "listen",
		Arguments: map[string]any{"duration_sec": 1},
	})
	if err != nil || !errRes.IsError {
		t.Fatalf("expected IsError=true for stuck recording, got err=%v res=%#v", err, errRes)
	}
	listenStuckRecording = false

	// Temp dir must have no leftover files
	entries, err := os.ReadDir(tmpDir)
	if err != nil {
		t.Fatalf("read temp dir: %v", err)
	}
	if len(entries) != 0 {
		var names []string
		for _, e := range entries {
			names = append(names, filepath.Base(e.Name()))
		}
		t.Fatalf("expected temp dir to be empty, found: %v", names)
	}

	// speak: text starting with '-' passed safely via stdin
	res, err = session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "speak",
		Arguments: map[string]any{"text": "-hello world"},
	})
	if err != nil || res.IsError {
		t.Fatalf("speak failed: err=%v res=%#v", err, res)
	}

	// notify
	res, err = session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "notify",
		Arguments: map[string]any{"title": "Body", "message": "Hello", "id": "n1"},
	})
	if err != nil || res.IsError {
		t.Fatalf("notify failed: err=%v res=%#v", err, res)
	}

	// attention: default vibrate + torch off
	res, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "attention"})
	if err != nil || res.IsError {
		t.Fatalf("attention default failed: err=%v res=%#v", err, res)
	}
	res, err = session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "attention",
		Arguments: map[string]any{"vibrate_ms": 0, "torch": false},
	})
	if err != nil || res.IsError {
		t.Fatalf("attention torch off failed: err=%v res=%#v", err, res)
	}

	// Verify speak received stdin, torch off, and listen -q cleanup
	calls := runner.Calls()
	var sawSpeak, sawTorchOff, sawMicQuit bool
	for _, c := range calls {
		if c.Name == "termux-tts-speak" && c.Stdin == "-hello world" && len(c.Args) == 0 {
			sawSpeak = true
		}
		if c.Name == "termux-torch" && slices.Equal(c.Args, []string{"off"}) {
			sawTorchOff = true
		}
		if c.Name == "termux-microphone-record" && slices.Equal(c.Args, []string{"-q"}) {
			sawMicQuit = true
		}
	}
	if !sawSpeak {
		t.Fatalf("expected termux-tts-speak with stdin '-hello world', calls=%#v", calls)
	}
	if !sawTorchOff {
		t.Fatalf("expected termux-torch off, calls=%#v", calls)
	}
	if !sawMicQuit {
		t.Fatalf("expected termux-microphone-record -q cleanup, calls=%#v", calls)
	}
}
