package importer

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	_ "image/gif" // register decoder
	"image/jpeg"  // register decoder + the encoder we emit
	_ "image/png" // register decoder
	"sync"

	"github.com/memaddev/wabot/internal/safego"
	"github.com/memaddev/wabot/internal/storage"
)

// Image re-hosting (research §7 risk 3): source URLs rot when the old store
// closes (the whole point of migrating), and CDN originals run to many MB. Every
// kept image is fetched through the SafeClient (SSRF containment applies to
// image URLs too — they are attacker-influencable data), re-encoded to JPEG
// ≤1024px via stdlib, and uploaded to Supabase Storage. Failures degrade to a
// warning, never a job failure.

const (
	maxImagesPerProduct = 5
	maxImageBytes       = 5 << 20 // per-image download cap (bytes)
	imageMaxDim         = 1024
	imageJPEGQuality    = 82
	imageConcurrency    = 4
	maxImagesPerJob     = 1500 // storage guard on huge catalogues

	// maxImagePixels bounds DECODED size, which the byte cap does NOT (a tiny
	// file can advertise 50000×50000 and force a multi-GB RGBA allocation — a
	// decompression bomb that would OOM the shared Render instance and take the
	// live bot down with it). 25 MP covers any real product photo (5000×5000 —
	// above Shopify's 20 MP product limit); with the process-wide decode
	// semaphore, worst-case concurrent decode memory ≈ maxConcurrentImageDecodes
	// × 25 MP × 4 B ≈ 400 MB. Enforced via DecodeConfig (a cheap header read)
	// BEFORE image.Decode ever allocates.
	maxImagePixels = 25_000_000
)

// rehoster re-hosts one job's images with bounded concurrency and a job-wide
// image-count cap. decodeSem is the PROCESS-wide limit on simultaneous image
// decodes (shared across every workspace's job), the second guard against the
// pixel-bomb blast radius under open signup.
type rehoster struct {
	client    *SafeClient
	uploads   storage.Uploader
	sem       chan struct{}
	decodeSem chan struct{}
	mu        sync.Mutex
	left      int // images remaining in the job budget
}

func newRehoster(client *SafeClient, uploads storage.Uploader, decodeSem chan struct{}) *rehoster {
	return &rehoster{
		client:    client,
		uploads:   uploads,
		sem:       make(chan struct{}, imageConcurrency),
		decodeSem: decodeSem,
		left:      maxImagesPerJob,
	}
}

// takeSlot consumes one unit of the job image budget.
func (r *rehoster) takeSlot() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.left <= 0 {
		return false
	}
	r.left--
	return true
}

// product fetches + re-hosts all of p's images in place (concurrently, capped).
// Failed images are dropped with a per-row warning; the product still imports.
func (r *rehoster) product(ctx context.Context, workspaceID string, p *ImportedProduct) {
	if r.uploads == nil || !r.uploads.Enabled() || len(p.ImageURLs) == 0 {
		return
	}
	type result struct {
		idx int
		url string
		err error
	}
	results := make([]result, len(p.ImageURLs))
	var wg sync.WaitGroup
	for i, src := range p.ImageURLs {
		if !r.takeSlot() {
			results[i] = result{idx: i, err: errBudgetExhausted}
			continue
		}
		wg.Add(1)
		go func(i int, src string) {
			defer wg.Done()
			defer safego.Recover(nil, "import image")
			r.sem <- struct{}{}
			defer func() { <-r.sem }()
			url, err := r.one(ctx, workspaceID, src)
			results[i] = result{idx: i, url: url, err: err}
		}(i, src)
	}
	wg.Wait()

	kept := make([]string, 0, len(p.ImageURLs))
	failed := 0
	budget := false
	for _, res := range results {
		switch {
		case res.err == nil && res.url != "":
			kept = append(kept, res.url)
		case res.err == errBudgetExhausted:
			budget = true
		default:
			failed++
		}
	}
	p.ImageURLs = kept
	if failed > 0 {
		p.Warnings = append(p.Warnings, Warning{Code: WarnImages, Count: failed,
			Message: fmt.Sprintf("%d image(s) could not be copied", failed)})
	}
	if budget {
		p.Warnings = append(p.Warnings, Warning{Code: WarnImageBudget,
			Message: "job image budget reached — remaining images skipped"})
	}
}

// one downloads, re-encodes, and uploads a single image, returning its new URL.
func (r *rehoster) one(ctx context.Context, workspaceID, src string) (string, error) {
	status, data, _, err := r.client.GetCapped(ctx, src, importerUA, maxImageBytes)
	if err != nil {
		return "", err
	}
	if status != 200 {
		return "", fmt.Errorf("image fetch returned %d", status)
	}
	out, err := r.reencode(ctx, data)
	if err != nil {
		return "", err
	}
	return r.uploads.Upload(ctx, workspaceID, "import.jpg", "image/jpeg", out)
}

// reencode runs the decode+re-encode under the process-wide decode semaphore, so
// no more than maxConcurrentImageDecodes images are held decoded in memory at
// once across all jobs (bounds the pixel-bomb blast radius).
func (r *rehoster) reencode(ctx context.Context, data []byte) ([]byte, error) {
	if r.decodeSem != nil {
		select {
		case r.decodeSem <- struct{}{}:
			defer func() { <-r.decodeSem }()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	out, _, err := reencodeImage(data)
	return out, err
}

// reencodeImage decodes (jpeg/png/gif via stdlib), downscales to ≤imageMaxDim,
// and re-encodes JPEG. It reads the image header FIRST (image.DecodeConfig, no
// pixel allocation) and rejects anything over maxImagePixels — the guard against
// a decompression bomb (a tiny file advertising huge dimensions). WebP/SVG/other
// formats stdlib can't decode are rejected outright: we never pass attacker
// bytes through un-decoded onto the shared storefront domain (a rejected image
// becomes a per-row "image failed" warning; the product still imports). JPEG
// output only keeps v1 dependency-free (the ticket's "JPEG is fine v1").
func reencodeImage(data []byte) ([]byte, string, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, "", fmt.Errorf("unsupported or unreadable image format")
	}
	if pixels := int64(cfg.Width) * int64(cfg.Height); pixels > maxImagePixels {
		return nil, "", fmt.Errorf("image dimensions %dx%d exceed the %d megapixel limit",
			cfg.Width, cfg.Height, maxImagePixels/1_000_000)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", fmt.Errorf("could not decode image: %w", err)
	}
	img = scaleDown(img, imageMaxDim)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: imageJPEGQuality}); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), "image/jpeg", nil
}

// scaleDown resizes img so max(width,height) ≤ maxDim, preserving aspect ratio,
// using a small box-sample average (stdlib has no scaler; this stays dep-free
// and looks fine for product photos). No-op when already small enough.
func scaleDown(img image.Image, maxDim int) image.Image {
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
