package httpapi

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/3thanHead/consultancy/packages/go/storage"
)

// inline are the media types a browser may show in place: pictures and
// clips the agents made. Anything else downloads as plain bytes, so a
// stored file can never run as a page on the staff apps' origin.
var inline = map[string]bool{
	"image/png":  true,
	"image/jpeg": true,
	"image/webp": true,
	"video/mp4":  true,
	"video/webm": true,
}

// file serves a file an agent kept, such as a picture from the image agent,
// by its storage key: GET /v1/agents/files/{key...}.
func (h *handlers) file(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	if storage.ValidKey(key) != nil {
		writeError(w, http.StatusNotFound, "no such file")
		return
	}
	body, obj, err := h.files.Get(r.Context(), key)
	switch {
	case errors.Is(err, storage.ErrNotFound):
		writeError(w, http.StatusNotFound, "no such file")
		return
	case err != nil:
		h.log.WarnContext(r.Context(), "reading a stored file", "key", key, "error", err)
		writeError(w, http.StatusBadGateway, "the file can't be read now")
		return
	}
	defer body.Close()

	hdr := w.Header()
	hdr.Set("X-Content-Type-Options", "nosniff")
	hdr.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	hdr.Set("Cache-Control", "private, max-age=3600")
	if inline[obj.ContentType] {
		hdr.Set("Content-Type", obj.ContentType)
	} else {
		hdr.Set("Content-Type", "application/octet-stream")
		hdr.Set("Content-Disposition", "attachment")
	}
	hdr.Set("Content-Length", strconv.FormatInt(obj.Size, 10))
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, body); err != nil {
		h.log.InfoContext(r.Context(), "sending a stored file stopped", "key", key, "error", err)
	}
}
