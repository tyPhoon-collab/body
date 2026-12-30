package termux

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"

	"golang.org/x/image/draw"
)

const DefaultJPEGQuality = 80

// ResizeJPEG decodes an image and scales it down so its longest edge is at most maxWidth.
// If the image already fits within maxWidth, it is re-encoded or returned as JPEG without upscaling.
func ResizeJPEG(raw []byte, maxWidth int, quality int) ([]byte, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("empty image data")
	}
	if maxWidth <= 0 {
		return nil, fmt.Errorf("maxWidth must be positive, got %d", maxWidth)
	}
	if quality <= 0 || quality > 100 {
		quality = DefaultJPEGQuality
	}

	src, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}

	bounds := src.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("invalid image dimensions: %dx%d", w, h)
	}

	longest := max(w, h)
	if longest <= maxWidth && format == "jpeg" {
		return raw, nil
	}

	var dst image.Image = src
	if longest > maxWidth {
		var newW, newH int
		if w >= h {
			newW = maxWidth
			newH = max(1, (h*maxWidth+w/2)/w)
		} else {
			newH = maxWidth
			newW = max(1, (w*maxWidth+h/2)/h)
		}
		scaled := image.NewRGBA(image.Rect(0, 0, newW, newH))
		draw.BiLinear.Scale(scaled, scaled.Bounds(), src, bounds, draw.Over, nil)
		dst = scaled
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: quality}); err != nil {
		return nil, fmt.Errorf("encode jpeg: %w", err)
	}
	return buf.Bytes(), nil
}
