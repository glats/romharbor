package web

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"html/template"
	"log/slog"
	"net/http"
	"strings"
)

var catalogFuncs = template.FuncMap{
	"encode":        encodeID,
	"size":          humanSize,
	"join":          strings.Join,
	"compat":        compatibilityLabel,
	"hint":          labelHint,
	"platformStyle": platformStyle,
}

func parseCatalogPages() *template.Template {
	return template.Must(template.New("catalog").Funcs(catalogFuncs).ParseFS(templateFiles, "templates/catalog.html"))
}

func (h *Handler) catalogRender(w http.ResponseWriter, status int, data catalogPageData) {
	var buf bytes.Buffer
	if err := h.catalogPages.ExecuteTemplate(&buf, "catalog.html", data); err != nil {
		slog.Error("render", "error", err)
		http.Error(w, genericErrorMessage, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if _, err := w.Write(buf.Bytes()); err != nil {
		slog.Error("write html", "error", err)
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Error("write json", "error", err)
	}
}

// writeConditionalJSON answers 304 when the client already holds this exact
// body, so polling an unchanged job costs no payload.
func writeConditionalJSON(w http.ResponseWriter, r *http.Request, body any) {
	payload, err := json.Marshal(body)
	if err != nil {
		slog.Error("write json", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "encode response"})
		return
	}
	sum := sha256.Sum256(payload)
	etag := `"` + hex.EncodeToString(sum[:16]) + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "no-cache")
	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(append(payload, '\n')); err != nil {
		slog.Error("write json", "error", err)
	}
}

func etagMatches(header, etag string) bool {
	for _, candidate := range strings.Split(header, ",") {
		candidate = strings.TrimPrefix(strings.TrimSpace(candidate), "W/")
		if candidate == "*" || candidate == etag {
			return true
		}
	}
	return false
}
