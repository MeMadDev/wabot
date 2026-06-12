package httpapi

import (
	"errors"
	"io"
	"net/http"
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
		writeErr(w, http.StatusUnsupportedMediaType, errors.New("only JPEG, PNG or WebP images are allowed"))
		return
	}

	url, err := s.uploads.Upload(r.Context(), wsID, hdr.Filename, ct, data)
	if err != nil {
		s.log.Warn("image upload failed", "workspace", wsID, "error", err)
		writeErr(w, http.StatusBadGateway, errors.New("upload failed"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": url})
}

func allowedImageType(ct string) bool {
	switch ct {
	case "image/jpeg", "image/png", "image/webp":
		return true
	default:
		return false
	}
}
