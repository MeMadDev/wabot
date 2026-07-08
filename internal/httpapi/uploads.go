package httpapi

import (
	"errors"
	"io"
	"net/http"

	"github.com/memaddev/wabot/internal/imgutil"
)

// maxUpload caps an image upload (bytes). Big enough for phone photos, small
// enough to bound memory + abuse.
const maxUpload = 5 << 20 // 5 MB

// uploadImage accepts a multipart image, validates type/size, and stores it under
// the caller's workspace path in Supabase Storage, returning a public URL. Authed +
// workspace-scoped (the path is the server-derived workspace id, so one store can't
// write into another's). Used by the product editor + website section image pickers.
func (s *Server) uploadImage(w http.ResponseWriter, r *http.Request) {
	if s.uploads == nil || !s.uploads.Enabled() {
		writeErr(w, http.StatusNotImplemented, errors.New("image uploads are not configured"))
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
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if len(data) > maxUpload {
		writeErr(w, http.StatusRequestEntityTooLarge, errors.New("image exceeds 5MB"))
		return
	}
	// Sniff the real content type from the bytes (don't trust the client header).
	ct := http.DetectContentType(data)
	if !allowedImageType(ct) {
		writeErr(w, http.StatusUnsupportedMediaType, errors.New("only JPEG or PNG images are allowed"))
		return
	}

	// Normalise EVERY upload through the shared image path (S11 mobile-perf fix):
	// decode (with the decompression-bomb guard), downscale to ≤1024px, re-encode
	// (JPEG for photos, PNG when the source carries transparency). So a 4000px phone
	// photo is served as a ~1024px image — not raw multi-MB bytes that would wreck
	// LCP on 4G — AND un-decodable/attacker bytes are never stored on the shared
	// storefront domain. Same decode+guard as the importer (internal/imgutil).
	norm, normCT, err := imgutil.Normalize(data)
	if err != nil {
		writeErr(w, http.StatusUnsupportedMediaType, errors.New("that image couldn't be processed — please upload a JPEG or PNG"))
		return
	}

	url, err := s.uploads.Upload(r.Context(), wsID, hdr.Filename, normCT, norm)
	if err != nil {
		s.log.Warn("image upload failed", "workspace", wsID, "error", err)
		writeErr(w, http.StatusBadGateway, errors.New("upload failed"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": url})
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
