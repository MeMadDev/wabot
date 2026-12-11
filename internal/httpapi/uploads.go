package httpapi

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"path"
	"strings"
	"unicode"

	"github.com/memaddev/wabot/internal/imgutil"
	"github.com/memaddev/wabot/internal/outbound"
)

// Upload size caps (bytes). Big enough for phone photos / price lists, small enough
// to bound memory + abuse on the free-tier box.
const (
	maxUpload    = 5 << 20  // 5 MB image (JPEG/PNG)
	maxDocUpload = 16 << 20 // 16 MB document (PDF)
)

// Client-safe upload errors. Each is safe to surface verbatim — none reveals an
// internal detail (writeStoreErr maps a backend failure to a generic message).
var (
	errUploadRead  = errorString("couldn't read the file — please try again")
	errImageTooBig = errors.New("image exceeds 5MB")
	errImageType   = errors.New("only JPEG or PNG images are allowed")
	errImageDecode = errors.New("that image couldn't be processed — please upload a JPEG or PNG")
	errDocTooBig   = errors.New("PDF is too large (max 16MB)")
	errDocType     = errors.New("only PDF documents are allowed")
)

// uploadResult is what a store helper returns: the stored public URL plus
// server-authoritative metadata (never the client's hints).
type uploadResult struct {
	URL  string
	Name string
	Mime string
	Size int64
}

// uploadImage accepts a multipart image, validates type/size, and stores it under
// the caller's workspace path in Supabase Storage, returning a public URL. Authed +
// workspace-scoped (the path is the server-derived workspace id, so one store can't
// write into another's). Used by the product editor + website section image pickers.
func (s *Server) uploadImage(w http.ResponseWriter, r *http.Request) {
	if s.uploads == nil || !s.uploads.Enabled() {
		writeErr(w, http.StatusNotImplemented, errorString("image uploads are not configured"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("no workspace"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload+(1<<16))
	if err := r.ParseMultipartForm(maxUpload); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("file too large or invalid (max 5MB)"))
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("missing file"))
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxUpload+1))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, errUploadRead)
		return
	}
	if len(data) > maxUpload {
		writeErr(w, http.StatusRequestEntityTooLarge, errImageTooBig)
		return
	}
	res, err := s.storeImageBytes(r.Context(), wsID, data, hdr.Filename)
	if err != nil {
		s.writeStoreErr(w, wsID, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": res.URL})
}

// storeImageBytes validates that data really is a JPEG/PNG, normalises it (decode
// with the decompression-bomb guard → downscale ≤1024px → re-encode), and stores it,
// returning the public URL + server metadata. Sharing this (S11 mobile-perf fix) means
// a 4000px phone photo is served as ~1024px, never raw multi-MB bytes that wreck LCP,
// AND un-decodable/attacker bytes are never stored on the shared storefront domain.
// len(data) must already be ≤ maxUpload (the caller limit-reads).
func (s *Server) storeImageBytes(ctx context.Context, wsID string, data []byte, filename string) (uploadResult, error) {
	// Sniff the real content type from the bytes (don't trust the client header).
	if !allowedImageType(http.DetectContentType(data)) {
		return uploadResult{}, errImageType
	}
	norm, normCT, err := imgutil.Normalize(data)
	if err != nil {
		return uploadResult{}, errImageDecode
	}
	// The stored object's extension comes from the server-validated content type, never
	// the client filename (so x.html can't become random.html); Content-Type is forced too.
	url, err := s.uploads.Upload(ctx, wsID, "image"+imageExt(normCT), normCT, norm)
	if err != nil {
		return uploadResult{}, err
	}
	return uploadResult{URL: url, Name: sanitizeFilename(filename), Mime: normCT, Size: int64(len(norm))}, nil
}

// imageExt maps a validated image content type to its file extension.
func imageExt(ct string) string {
	if ct == "image/png" {
		return ".png"
	}
	return ".jpg"
}

// storeDocumentBytes validates that data really is a PDF (magic bytes — not just a
// .pdf name), sanitises the filename, and stores it with an application/pdf content
// type so Supabase serves it as a PDF that can NEVER be interpreted as HTML/JS. The
// stored object path is a random name under the workspace prefix, so the client's
// filename never reaches the path (no traversal). len(data) must already be ≤
// maxDocUpload (the caller limit-reads).
func (s *Server) storeDocumentBytes(ctx context.Context, wsID string, data []byte, filename string) (uploadResult, error) {
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return uploadResult{}, errDocType
	}
	name := sanitizeFilename(filename)
	if name == "" || !strings.HasSuffix(strings.ToLower(name), ".pdf") {
		name = "document.pdf"
	}
	url, err := s.uploads.Upload(ctx, wsID, name, "application/pdf", data)
	if err != nil {
		return uploadResult{}, err
	}
	return uploadResult{URL: url, Name: name, Mime: "application/pdf", Size: int64(len(data))}, nil
}

// writeStoreErr maps a store-helper error to a client-safe response: known validation
// errors pass through with the right status; anything else (an upload-backend failure)
// is logged and returned as a generic 502 so no internal detail leaks.
func (s *Server) writeStoreErr(w http.ResponseWriter, wsID string, err error) {
	switch err {
	case errImageType, errImageDecode, errDocType:
		writeErr(w, http.StatusUnsupportedMediaType, err)
	case errImageTooBig, errDocTooBig:
		writeErr(w, http.StatusRequestEntityTooLarge, err)
	default:
		s.log.Warn("media upload failed", "workspace", wsID, "error", err)
		writeErr(w, http.StatusBadGateway, errorString("upload failed"))
	}
}

// sanitizeFilename reduces an uploaded filename to a safe display basename: strips any
// directory, drops control characters and path separators, and bounds the length. It
// protects the document card + the WhatsApp document `filename` field; the stored
// object path never uses it (a random name is generated), so path traversal is moot.
func sanitizeFilename(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = path.Base(strings.TrimSpace(name)) // strip directories
	if name == "." || name == ".." || name == "/" {
		return ""
	}
	var b strings.Builder
	for _, r := range name {
		// Drop C0/C1 controls, DEL, path separators, and every Unicode format/bidi
		// control (Cf: U+200B–200F, U+202A–202E, U+2066–2069, U+FEFF, …) so a crafted
		// name can't visually spoof the document card or the WhatsApp filename.
		if r < 0x20 || r == 0x7f || r == '/' || unicode.Is(unicode.Cf, r) {
			continue
		}
		b.WriteRune(r)
	}
	name = strings.TrimSpace(b.String())
	if r := []rune(name); len(r) > outbound.MaxDocFilename {
		name = string(r[:outbound.MaxDocFilename])
	}
	return name
}

// allowedImageType is the fast pre-filter (the real gate is imgutil.Normalize, which
// decodes + guards). WebP is intentionally excluded: stdlib can't decode it, so we
// can neither downscale nor safely re-encode it — and we never store un-decoded bytes.
func allowedImageType(ct string) bool {
	switch ct {
	case "image/jpeg", "image/png":
		return true
	default:
		return false
	}
}
