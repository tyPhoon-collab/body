package termux

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
	"time"
)

type stubRunner struct {
	fn func(ctx context.Context, stdin string, name string, args ...string) ([]byte, error)
}

func (s stubRunner) Run(ctx context.Context, stdin string, name string, args ...string) ([]byte, error) {
	return s.fn(ctx, stdin, name, args...)
}

func TestRunJSON(t *testing.T) {
	ctx := context.Background()

	t.Run("valid json", func(t *testing.T) {
		r := stubRunner{fn: func(context.Context, string, string, ...string) ([]byte, error) {
			return []byte(`{"percentage": 85}`), nil
		}}
		got, err := RunJSON(ctx, r, "termux-battery-status")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		m, ok := got.(map[string]any)
		if !ok || m["percentage"] != float64(85) {
			t.Fatalf("unexpected parsed result: %#v", got)
		}
	})

	t.Run("exit 0 json error", func(t *testing.T) {
		r := stubRunner{fn: func(context.Context, string, string, ...string) ([]byte, error) {
			return []byte(`{"error": "Permission denied"}`), nil
		}}
		if _, err := RunJSON(ctx, r, "termux-location"); err == nil {
			t.Fatal("expected error for JSON with error key, got nil")
		}
	})

	t.Run("empty output", func(t *testing.T) {
		r := stubRunner{fn: func(context.Context, string, string, ...string) ([]byte, error) {
			return []byte("   "), nil
		}}
		if _, err := RunJSON(ctx, r, "termux-sensor"); err == nil {
			t.Fatal("expected error for empty output, got nil")
		}
	})
}

func TestRunJSONStream(t *testing.T) {
	ctx := context.Background()

	t.Run("concatenated objects", func(t *testing.T) {
		r := stubRunner{fn: func(context.Context, string, string, ...string) ([]byte, error) {
			return []byte("{\"LIGHT\":{\"values\":[16]}}\n{\"LIGHT\":{\"values\":[18]}}\n"), nil
		}}
		got, err := RunJSONStream(ctx, r, "termux-sensor")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 2 {
			t.Fatalf("expected 2 items, got %d: %#v", len(got), got)
		}
	})

	t.Run("error in stream", func(t *testing.T) {
		r := stubRunner{fn: func(context.Context, string, string, ...string) ([]byte, error) {
			return []byte("{\"LIGHT\":{\"values\":[16]}}\n{\"error\":\"sensor stopped\"}\n"), nil
		}}
		if _, err := RunJSONStream(ctx, r, "termux-sensor"); err == nil {
			t.Fatal("expected error when stream contains error object")
		}
	})
}

func TestCheckOutputError(t *testing.T) {
	if err := CheckOutputError("termux-tts-speak", []byte("")); err != nil {
		t.Fatalf("unexpected error for empty output: %v", err)
	}
	if err := CheckOutputError("termux-tts-speak", []byte("plain text")); err != nil {
		t.Fatalf("unexpected error for plain text: %v", err)
	}
	if err := CheckOutputError("termux-tts-speak", []byte(`{"error":"engine unavailable"}`)); err == nil {
		t.Fatal("expected error for JSON error object, got nil")
	}
}

func TestMutexContextCancel(t *testing.T) {
	m := NewMutex()
	if err := m.Lock(context.Background()); err != nil {
		t.Fatalf("first lock failed: %v", err)
	}
	defer m.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	if err := m.Lock(ctx); err == nil {
		t.Fatal("expected lock to fail when context times out")
	}
}

func TestResizeJPEG(t *testing.T) {
	makeJPEG := func(w, h int) []byte {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				img.Set(x, y, color.RGBA{R: 120, G: 180, B: 200, A: 255})
			}
		}
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
			t.Fatalf("encode test jpeg: %v", err)
		}
		return buf.Bytes()
	}

	t.Run("downscales preserving aspect ratio", func(t *testing.T) {
		raw := makeJPEG(2000, 1000)
		resized, err := ResizeJPEG(raw, 1024, DefaultJPEGQuality)
		if err != nil {
			t.Fatalf("ResizeJPEG failed: %v", err)
		}
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(resized))
		if err != nil {
			t.Fatalf("decode resized jpeg: %v", err)
		}
		if cfg.Width != 1024 || cfg.Height != 512 {
			t.Fatalf("expected 1024x512, got %dx%d", cfg.Width, cfg.Height)
		}
	})

	t.Run("does not upscale small image", func(t *testing.T) {
		raw := makeJPEG(400, 300)
		resized, err := ResizeJPEG(raw, 1024, DefaultJPEGQuality)
		if err != nil {
			t.Fatalf("ResizeJPEG failed: %v", err)
		}
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(resized))
		if err != nil {
			t.Fatalf("decode resized jpeg: %v", err)
		}
		if cfg.Width != 400 || cfg.Height != 300 {
			t.Fatalf("expected 400x300, got %dx%d", cfg.Width, cfg.Height)
		}
	})
}
