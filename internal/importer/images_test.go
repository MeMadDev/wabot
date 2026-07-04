package importer

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

// testDecodeSem is a standalone process-wide decode semaphore for rehoster tests.
func testDecodeSem() chan struct{} { return make(chan struct{}, imageConcurrency) }

func testJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestReencodeImage(t *testing.T) {
	t.Run("large jpeg is downscaled", func(t *testing.T) {
		out, ct, err := reencodeImage(testJPEG(t, 2048, 512))
		if err != nil || ct != "image/jpeg" {
			t.Fatalf("reencode: %v (%s)", err, ct)
		}
		img, _, err := image.Decode(bytes.NewReader(out))
		if err != nil {
			t.Fatalf("output not decodable: %v", err)
		}
		if img.Bounds().Dx() != imageMaxDim || img.Bounds().Dy() != 256 {
			t.Fatalf("dims = %dx%d, want %dx256", img.Bounds().Dx(), img.Bounds().Dy(), imageMaxDim)
		}
	})
	t.Run("png becomes jpeg", func(t *testing.T) {
		out, ct, err := reencodeImage(testPNG(t, 100, 100))
		if err != nil || ct != "image/jpeg" {
			t.Fatalf("reencode png: %v (%s)", err, ct)
		}
		if _, err := jpeg.Decode(bytes.NewReader(out)); err != nil {
			t.Fatalf("not jpeg: %v", err)
		}
	})
	t.Run("small image passes untouched dims", func(t *testing.T) {
		out, _, err := reencodeImage(testJPEG(t, 300, 200))
		if err != nil {
			t.Fatal(err)
		}
		img, _, _ := image.Decode(bytes.NewReader(out))
		if img.Bounds().Dx() != 300 {
			t.Fatalf("small image was scaled: %d", img.Bounds().Dx())
		}
	})
	t.Run("webp rejected (no stdlib decoder, never passed through raw)", func(t *testing.T) {
		webp := append([]byte("RIFF\x28\x00\x00\x00WEBPVP8 "), make([]byte, 32)...)
		if _, _, err := reencodeImage(webp); err == nil {
			t.Fatal("webp was accepted — attacker bytes must not reach storage un-decoded")
		}
	})
	t.Run("garbage rejected", func(t *testing.T) {
		if _, _, err := reencodeImage([]byte("<html>not an image</html>")); err == nil {
			t.Fatal("garbage accepted")
		}
	})
}

func TestScaleDownPortrait(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 512, 2048))
	out := scaleDown(img, imageMaxDim)
	if out.Bounds().Dy() != imageMaxDim || out.Bounds().Dx() != 256 {
		t.Fatalf("dims = %dx%d", out.Bounds().Dx(), out.Bounds().Dy())
	}
}

type fakeUploader struct {
	mu sync.Mutex
	n  int
}

func (f *fakeUploader) Enabled() bool { return true }
func (f *fakeUploader) Upload(_ context.Context, ws, _, _ string, _ []byte) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n++
	return fmt.Sprintf("https://cdn.test/%s/%d.jpg", ws, f.n), nil
}

// The rehoster replaces source URLs with re-hosted ones; a failing image
// downgrades to a warning and the product keeps its good images.
func TestRehosterProduct(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "bad") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(testJPEG(t, 64, 64))
	}))
	defer srv.Close()

	c := NewSafeClient(maxPageBytes, nil)
	u, _ := url.Parse(srv.URL)
	c.allowHosts = map[string]bool{u.Host: true}
	up := &fakeUploader{}
	re := newRehoster(c, up, testDecodeSem())

	p := &ImportedProduct{ImageURLs: []string{srv.URL + "/good1.jpg", srv.URL + "/bad.jpg", srv.URL + "/good2.jpg"}}
	re.product(context.Background(), "ws1", p)

	if len(p.ImageURLs) != 2 {
		t.Fatalf("kept images = %+v", p.ImageURLs)
	}
	for _, u := range p.ImageURLs {
		if !strings.HasPrefix(u, "https://cdn.test/ws1/") {
			t.Fatalf("image not re-hosted: %s", u)
		}
	}
	if !hasWarnCode(p.Warnings, WarnImages) {
		t.Fatalf("expected an images warning: %+v", p.Warnings)
	}
	if up.n != 2 {
		t.Fatalf("uploads = %d", up.n)
	}
}

// Uploads disabled (file mode / unconfigured storage) → source URLs are kept
// untouched rather than dropped.
func TestRehosterNoopWhenDisabled(t *testing.T) {
	re := newRehoster(NewSafeClient(maxPageBytes, nil), nil, testDecodeSem())
	p := &ImportedProduct{ImageURLs: []string{"https://cdn.shopify.com/x.jpg"}}
	re.product(context.Background(), "ws1", p)
	if len(p.ImageURLs) != 1 || len(p.Warnings) != 0 {
		t.Fatalf("disabled uploader mutated the product: %+v", p)
	}
}

// The job image budget stops further fetches with a budget warning.
func TestRehosterJobImageBudget(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(testJPEG(t, 32, 32))
	}))
	defer srv.Close()
	c := NewSafeClient(maxPageBytes, nil)
	u, _ := url.Parse(srv.URL)
	c.allowHosts = map[string]bool{u.Host: true}
	re := newRehoster(c, &fakeUploader{}, testDecodeSem())
	re.left = 1 // pretend the job has one slot left

	p := &ImportedProduct{ImageURLs: []string{srv.URL + "/a.jpg", srv.URL + "/b.jpg"}}
	re.product(context.Background(), "ws1", p)
	if len(p.ImageURLs) != 1 {
		t.Fatalf("kept = %+v, want 1", p.ImageURLs)
	}
	if !hasWarnCode(p.Warnings, WarnImageBudget) {
		t.Fatalf("expected budget warning: %+v", p.Warnings)
	}
}
