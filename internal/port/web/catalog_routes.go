package web

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"strconv"

	"app.ddd/internal/app/query"
	"app.ddd/internal/domain/rom"
)

func (h *Handler) mountCatalog(mux *http.ServeMux) {
	mux.HandleFunc("GET /{$}", h.catalogHome)
	mux.HandleFunc("GET /platform/{slug}", h.catalogPlatform)
	mux.HandleFunc("GET /search", h.catalogSearch)
	mux.HandleFunc("GET /cover", h.catalogCover)
	mux.HandleFunc("GET /game/{id}", h.catalogGame)
	mux.HandleFunc("GET /api/platforms", h.catalogAPIPlatforms)
	mux.HandleFunc("GET /api/games", h.catalogAPIGames)
	mux.HandleFunc("GET /api/game", h.catalogAPIGame)
	mux.HandleFunc("GET /api/jobs", h.catalogAPIJobs)
	mux.HandleFunc("GET /api/job", h.catalogAPIJob)
	if h.app.Query.ObtainGameReadiness != nil {
		mux.HandleFunc("GET /api/job/readiness", h.catalogAPIJobReadiness)
	}
	if h.app.Query.ObtainGameBundle != nil {
		mux.HandleFunc("GET /api/job/bundle", h.catalogAPIJobBundle)
	}
	mux.HandleFunc("POST /api/download", h.catalogAPIDownload)
}

func (h *Handler) catalogGames(ctx context.Context, platform, text string, offset, limit int) (rom.GamePage, error) {
	if text == "" {
		return h.app.Query.BrowsePlatformGames.Handle(ctx, query.BrowsePlatformGames{Platform: platform, Offset: offset, Limit: limit})
	}
	return h.app.Query.SearchGames.Handle(ctx, query.SearchGames{Text: text, Platform: platform, Offset: offset, Limit: limit})
}

func catalogPagingInt(raw string, fallback int) (int, bool) {
	if raw == "" {
		return fallback, true
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return 0, false
	}
	if value == 0 {
		return fallback, true
	}
	return value, true
}

func latestJobForGame(jobs []rom.Job, gameID string) (rom.Job, bool) {
	var latest rom.Job
	found := false
	for _, j := range jobs {
		if j.GameID() != gameID {
			continue
		}
		if !found || jobNumber(j.ID()) > jobNumber(latest.ID()) {
			latest = j
			found = true
		}
	}
	return latest, found
}

// jobNumber reads the creation order of a job from its identifier.
func jobNumber(id string) int64 {
	number, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return 0
	}
	return number
}

func encodeID(id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(id))
}

func decodeID(encoded string) (string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("bad game id: %w", err)
	}
	return string(raw), nil
}
