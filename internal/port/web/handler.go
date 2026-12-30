package web

import (
	"embed"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"

	"app.ddd/internal/app"
)

//go:embed templates/*.html
var templateFiles embed.FS

//go:embed static
var staticFiles embed.FS

const genericErrorMessage = "Something went wrong. Please try again."

type Handler struct {
	app          *app.Application
	logger       *slog.Logger
	catalogPages *template.Template
}

type Option func(*Handler)

func WithLogger(logger *slog.Logger) Option {
	return func(h *Handler) { h.logger = logger }
}

func NewHandler(application *app.Application, opts ...Option) http.Handler {
	h := &Handler{
		app:          application,
		logger:       slog.Default(),
		catalogPages: parseCatalogPages(),
	}
	for _, opt := range opts {
		opt(h)
	}

	static, err := fs.Sub(staticFiles, "static")
	if err != nil {
		panic(err)
	}

	mux := http.NewServeMux()
	h.mountCatalog(mux)
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))

	return http.NewCrossOriginProtection().Handler(mux)
}

func (h *Handler) failJSON(w http.ResponseWriter, r *http.Request, status int, err error) {
	h.logFailure(r, err)
	writeJSON(w, status, map[string]any{"error": genericErrorMessage})
}

func (h *Handler) logFailure(r *http.Request, err error) {
	h.logger.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "error", err)
}
