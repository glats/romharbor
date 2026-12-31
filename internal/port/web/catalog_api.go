package web

import (
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"time"

	"app.ddd/internal/app/command"
	"app.ddd/internal/app/query"
	"app.ddd/internal/domain/rom/catalog"
	"app.ddd/internal/domain/rom/install"
)

func (h *Handler) catalogAPIPlatforms(w http.ResponseWriter, r *http.Request) {
	counts, err := h.app.Query.ListPlatforms.Handle(r.Context(), query.ListPlatforms{})
	if err != nil {
		h.failJSON(w, r, http.StatusInternalServerError, err)
		return
	}
	out := []catalogPlatformResponse{}
	for _, p := range counts {
		out = append(out, newCatalogPlatformResponse(p))
	}
	writeJSON(w, http.StatusOK, map[string]any{"platforms": out})
}

func (h *Handler) catalogAPIGames(w http.ResponseWriter, r *http.Request) {
	params := r.URL.Query()
	offset, ok := catalogPagingInt(params.Get("offset"), 0)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid offset"})
		return
	}
	limit, ok := catalogPagingInt(params.Get("limit"), defaultCatalogLimit)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid limit"})
		return
	}
	if limit > maxCatalogLimit {
		limit = maxCatalogLimit
	}
	games, err := h.catalogGames(r.Context(), params.Get("platform"), params.Get("q"), offset, limit)
	if errors.Is(err, catalog.ErrUnknownPlatform) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown platform"})
		return
	}
	if err != nil {
		h.failJSON(w, r, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, catalogGamesResponse{Games: newCatalogGameResponses(games.Page.Items), FailedSources: games.FailedSources})
}

func (h *Handler) catalogAPIGame(w http.ResponseWriter, r *http.Request) {
	game, err := h.app.Query.ObtainGame.Handle(r.Context(), query.ObtainGame{ID: r.URL.Query().Get("id")})
	if errors.Is(err, catalog.ErrGameNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "game not found"})
		return
	}
	if err != nil {
		h.failJSON(w, r, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"game": newCatalogGameResponse(game)})
}

func (h *Handler) catalogAPIJobs(w http.ResponseWriter, r *http.Request) {
	jobs, err := h.app.Query.ListJobs.Handle(r.Context(), query.ListJobs{})
	if err != nil {
		h.failJSON(w, r, http.StatusInternalServerError, err)
		return
	}
	writeConditionalJSON(w, r, map[string]any{"jobs": newJobResponses(jobs)})
}

func (h *Handler) catalogAPIJob(w http.ResponseWriter, r *http.Request) {
	job, err := h.app.Query.ObtainJob.Handle(r.Context(), query.ObtainJob{ID: r.URL.Query().Get("id")})
	if errors.Is(err, install.ErrJobNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "job not found"})
		return
	}
	if err != nil {
		h.failJSON(w, r, http.StatusInternalServerError, err)
		return
	}
	writeConditionalJSON(w, r, newJobResponse(job))
}

func (h *Handler) catalogAPIJobReadiness(w http.ResponseWriter, r *http.Request) {
	report, err := h.app.Query.ObtainGameReadiness.Handle(r.Context(), query.ObtainGameReadiness{ID: r.URL.Query().Get("id")})
	if errors.Is(err, install.ErrJobNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "job not found"})
		return
	}
	if err != nil {
		h.failJSON(w, r, http.StatusInternalServerError, err)
		return
	}
	writeConditionalJSON(w, r, newGameReadinessResponse(report))
}

func (h *Handler) catalogAPIJobBundle(w http.ResponseWriter, r *http.Request) {
	bundle, err := h.app.Query.ObtainGameBundle.Handle(r.Context(), query.ObtainGameBundle{ID: r.URL.Query().Get("id")})
	switch {
	case errors.Is(err, install.ErrJobNotFound):
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "job not found"})
	case errors.Is(err, install.ErrBundleUnavailable):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "portable bundle unavailable; inspect job readiness"})
	case err != nil:
		h.failJSON(w, r, http.StatusInternalServerError, err)
	default:
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": bundle.Name}))
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodHead {
			return
		}
		rc := http.NewResponseController(w)
		if err := rc.SetWriteDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
			h.logFailure(r, err)
		}
		if err := bundle.WriteZIP(r.Context(), w); err != nil {
			h.logFailure(r, err)
			panic(http.ErrAbortHandler)
		}
	}
}

func (h *Handler) catalogAPIDownload(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.logFailure(r, err)
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid request body"})
		return
	}
	err := h.app.Command.StartDownload.Handle(r.Context(), command.StartDownload{
		GameID: body.ID,
	})
	switch {
	case errors.Is(err, catalog.ErrGameNotFound):
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "game not found"})
	case errors.Is(err, catalog.ErrNoDownloadFile):
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "game has no file"})
	case errors.Is(err, catalog.ErrUnknownPlatform):
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown platform"})
	case errors.Is(err, catalog.ErrShuttingDown):
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "service is shutting down"})
	case err != nil:
		h.failJSON(w, r, http.StatusInternalServerError, err)
	default:
		jobs, err := h.app.Query.ListJobs.Handle(r.Context(), query.ListJobs{})
		if err != nil {
			h.failJSON(w, r, http.StatusInternalServerError, err)
			return
		}
		job, ok := latestJobForGame(jobs, body.ID)
		if !ok {
			h.failJSON(w, r, http.StatusInternalServerError, install.ErrJobNotFound)
			return
		}
		writeJSON(w, http.StatusAccepted, newJobResponse(job))
	}
}
