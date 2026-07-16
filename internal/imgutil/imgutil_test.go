package imgutil

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

// encodeTestJPEG builds an opaque w×h JPEG for the resize tests.
func encodeTestJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 120, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestNormalize_Downscale: an oversized upload is scaled to ≤MaxDim, aspect kept.
func TestNormalize_Downscale(t *testing.T) {
	out, ct, err := Normalize(encodeTestJPEG(t, 2000, 1500))
	if err != nil {
		t.Fatal(err)
	}
	if ct != "image/jpeg" {
		t.Errorf("opaque photo should re-encode JPEG, got %q", ct)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != MaxDim || cfg.Height != 768 { // 2000x1500 → 1024x768
		t.Errorf("downscale wrong: %dx%d, want %dx768", cfg.Width, cfg.Height, MaxDim)
	}
}

// TestToJPEGBounded: a caller-chosen larger cap (the catalogue scan uses ~1600px)
// downscales to that edge and always yields JPEG; the default ToJPEG still caps at
// MaxDim; an already-small image is left at its size.
func TestToJPEGBounded(t *testing.T) {
	src := encodeTestJPEG(t, 3200, 2400)
	out, ct, err := ToJPEGBounded(src, 1600)
	if err != nil {
		t.Fatal(err)
	}
	if ct != "image/jpeg" {
		t.Errorf("scan downscale must emit JPEG, got %q", ct)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != 1600 || cfg.Height != 1200 { // 3200x2400 → 1600x1200
		t.Errorf("bounded downscale wrong: %dx%d, want 1600x1200", cfg.Width, cfg.Height)
	}
	if len(out) >= len(src) {
		t.Error("downscaled payload should be smaller than the source")
	}

	// ToJPEG keeps the MaxDim default.
	def, _, err := ToJPEG(encodeTestJPEG(t, 2048, 2048))
	if err != nil {
		t.Fatal(err)
	}
	dc, _, _ := image.DecodeConfig(bytes.NewReader(def))
	if dc.Width != MaxDim || dc.Height != MaxDim {
		t.Errorf("ToJPEG default cap wrong: %dx%d, want %dx%d", dc.Width, dc.Height, MaxDim, MaxDim)
	}
}

// TestNormalize_SmallUnchangedDims: an already-small image keeps its dimensions.
func TestNormalize_SmallUnchangedDims(t *testing.T) {
	out, _, err := Normalize(encodeTestJPEG(t, 400, 300))
	if err != nil {
		t.Fatal(err)
	}
	cfg, _, _ := image.DecodeConfig(bytes.NewReader(out))
	if cfg.Width != 400 || cfg.Height != 300 {
		t.Errorf("small image resized: %dx%d, want 400x300", cfg.Width, cfg.Height)
	}
}

// TestNormalize_PreservesTransparency: a PNG with a transparent pixel stays PNG (a logo is
// never flattened onto black); an opaque PNG becomes JPEG for size.
func TestNormalize_PreservesTransparency(t *testing.T) {
	transparent := image.NewRGBA(image.Rect(0, 0, 50, 50))
	transparent.Set(0, 0, color.RGBA{0, 0, 0, 0}) // one transparent pixel
	var tb bytes.Buffer
	if err := png.Encode(&tb, transparent); err != nil {
		t.Fatal(err)
	}
	if _, ct, err := Normalize(tb.Bytes()); err != nil || ct != "image/png" {
		t.Errorf("transparent PNG should stay PNG, got ct=%q err=%v", ct, err)
	}

	opaque := image.NewRGBA(image.Rect(0, 0, 50, 50))
	for y := 0; y < 50; y++ {
		for x := 0; x < 50; x++ {
			opaque.Set(x, y, color.RGBA{200, 100, 50, 255})
		}
	}
	var ob bytes.Buffer
	if err := png.Encode(&ob, opaque); err != nil {
		t.Fatal(err)
	}
	if _, ct, err := Normalize(ob.Bytes()); err != nil || ct != "image/jpeg" {
		t.Errorf("opaque PNG should become JPEG, got ct=%q err=%v", ct, err)
	}
}

// TestDecode_RejectsBombAndGarbage: the decompression-bomb header guard rejects an
// oversized-dimension image BEFORE decode allocates, and undecodable bytes are refused.
func TestDecode_RejectsBombAndGarbage(t *testing.T) {
	// A valid PNG header advertising > MaxPixels must be rejected on the DecodeConfig read.
	big := image.NewRGBA(image.Rect(0, 0, 6000, 5000)) // 30 MP > 25 MP cap
	var bb bytes.Buffer
	if err := png.Encode(&bb, big); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Normalize(bb.Bytes()); err == nil {
		t.Error("a >25MP image must be rejected by the bomb guard")
	}
	if _, _, err := Normalize([]byte("not an image")); err == nil {
		t.Error("undecodable bytes must be rejected")
	}
}
