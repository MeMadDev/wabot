// Package imgutil is the single, shared image-normalisation path for both
// import-supplied and merchant-uploaded images: decode (stdlib jpeg/png/gif),
// enforce a decompression-bomb guard, downscale to a bounded longest edge, and
// re-encode.
//
// It exists so the product-import re-host path (internal/importer) and the
// merchant/section upload path (internal/httpapi) share ONE decode + guard +
// resize implementation — including the decompression-bomb protection — instead
// of each hand-rolling its own (a second, drifting guard is exactly how a bomb
// slips through). Leaf package: stdlib only, no project imports.
package imgutil

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/gif" // register decoder
	"image/jpeg"  // register decoder + the JPEG encoder we emit
	"image/png"   // register decoder + the PNG encoder we emit (transparency)
)

const (
	// MaxDim is the longest-edge cap (px). A storefront rendered on a 360px phone
	// never needs more; capping here is the LCP/bandwidth win on 4G.
	MaxDim = 1024

	// JPEGQuality is the re-encode quality for photographic output.
	JPEGQuality = 82

	// MaxPixels bounds the DECODED pixel count, which the byte cap does NOT: a
	// tiny file can advertise 50000×50000 and force a multi-GB RGBA allocation —
	// a decompression bomb that would OOM the shared instance (taking the live
	// bot down with it). 25 MP covers any real photo (5000×5000, above Shopify's
	// 20 MP product limit). Enforced via image.DecodeConfig (a cheap header read)
	// BEFORE image.Decode ever allocates.
	MaxPixels = 25_000_000
)

// ToJPEG decodes, guards, downscales to ≤MaxDim, and always re-encodes JPEG.
// Used for product photos (import re-host), where lossy JPEG is the right size
// trade-off and transparency is irrelevant.
func ToJPEG(data []byte) ([]byte, string, error) {
	return ToJPEGBounded(data, MaxDim)
}

// ToJPEGBounded is ToJPEG with a caller-chosen longest-edge cap. The catalogue
// photo scan (internal/importer) uses a larger cap (~1600px) than a storefront
// thumbnail so the vision model can read a printed price list, while still
// cutting a multi-MB phone photo to a fraction of its size before it is sent to
// Gemini (token/payload frugality). Same decode + decompression-bomb guard.
func ToJPEGBounded(data []byte, maxDim int) ([]byte, string, error) {
	img, _, err := decode(data)
	if err != nil {
		return nil, "", err
	}
	return encodeJPEG(ScaleDown(img, maxDim))
}

// Normalize decodes, guards, downscales to ≤MaxDim, and re-encodes — preserving
// transparency: a PNG source that actually carries a non-opaque pixel (a logo)
// is re-encoded as PNG so it is not flattened onto a black background; everything
// else (photos, opaque PNGs) becomes JPEG for size. Used for merchant/section
// uploads, which include logos as well as photos.
func Normalize(data []byte) ([]byte, string, error) {
	img, format, err := decode(data)
	if err != nil {
		return nil, "", err
	}
	keepPNG := format == "png" && hasAlpha(img)
	img = ScaleDown(img, MaxDim)
	if keepPNG {
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return nil, "", err
		}
		return buf.Bytes(), "image/png", nil
	}
	return encodeJPEG(img)
}

// decode reads the header first (image.DecodeConfig, no pixel allocation) and
// rejects anything over MaxPixels — the decompression-bomb guard — then decodes.
// Formats stdlib cannot decode (webp/svg/heic) are rejected outright: we never
// pass attacker bytes through un-decoded onto the shared storefront domain.
func decode(data []byte) (image.Image, string, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, "", fmt.Errorf("unsupported or unreadable image format")
	}
	if pixels := int64(cfg.Width) * int64(cfg.Height); pixels > MaxPixels {
		return nil, "", fmt.Errorf("image dimensions %dx%d exceed the %d megapixel limit",
			cfg.Width, cfg.Height, MaxPixels/1_000_000)
	}
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", fmt.Errorf("could not decode image: %w", err)
	}
	return img, format, nil
}

func encodeJPEG(img image.Image) ([]byte, string, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: JPEGQuality}); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), "image/jpeg", nil
}

// hasAlpha reports whether img carries any non-opaque pixel. Colour models with
// no alpha channel short-circuit to false (the common opaque case); otherwise it
// scans, returning true on the first transparent pixel. Called only for PNG
// sources on the upload path, so the scan is bounded by MaxPixels and off the
// hot path.
func hasAlpha(img image.Image) bool {
	switch img.ColorModel() {
	case color.GrayModel, color.Gray16Model, color.YCbCrModel, color.CMYKModel:
		return false
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a < 0xffff {
				return true
			}
		}
	}
	return false
}

// ScaleDown resizes img so max(width,height) ≤ maxDim, preserving aspect ratio
// via a box-sample average (stdlib has no scaler; this stays dep-free and looks
// fine for product photos). The alpha channel is averaged too, so transparency
// survives a downscale. No-op when already small enough.
func ScaleDown(img image.Image, maxDim int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxDim && h <= maxDim {
		return img
	}
	scale := float64(maxDim) / float64(w)
	if h > w {
		scale = float64(maxDim) / float64(h)
	}
	nw, nh := int(float64(w)*scale), int(float64(h)*scale)
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	for y := 0; y < nh; y++ {
		sy0 := y * h / nh
		sy1 := (y + 1) * h / nh
		if sy1 <= sy0 {
			sy1 = sy0 + 1
		}
		for x := 0; x < nw; x++ {
			sx0 := x * w / nw
			sx1 := (x + 1) * w / nw
			if sx1 <= sx0 {
				sx1 = sx0 + 1
			}
			var rs, gs, bs, as, n uint64
			for sy := sy0; sy < sy1; sy++ {
				for sx := sx0; sx < sx1; sx++ {
					cr, cg, cb, ca := img.At(b.Min.X+sx, b.Min.Y+sy).RGBA()
					rs += uint64(cr)
					gs += uint64(cg)
					bs += uint64(cb)
					as += uint64(ca)
					n++
				}
			}
			dst.Set(x, y, color.RGBA64{R: uint16(rs / n), G: uint16(gs / n), B: uint16(bs / n), A: uint16(as / n)})
		}
	}
	return dst
}
