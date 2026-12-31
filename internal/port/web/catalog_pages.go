package web

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"app.ddd/internal/app/query"
	"app.ddd/internal/domain/rom"
)

const (
	defaultCatalogLimit = 50
	maxCatalogLimit     = 200
	searchGroupLimit    = 24
	maxCoverTitleBytes  = 300
)

type catalogPageData struct {
	Title         string
	Platforms     []rom.Platform
	Platform      *rom.Platform
	Listing       bool
	Searching     bool
	Groups        []searchGroupView
	Games         []gameView
	FailedSources []string
	Total         int
	Query         string
	Game          *gameView
	Jobs          []jobView
	ActiveJobs    int
	Error         string
	Destination   string
	Limit         int
	Offset        int
	HasPrev       bool
	HasNext       bool
	PrevOffset    int
	NextOffset    int
}

type searchGroupView struct {
	Platform rom.Platform
	Games    []gameView
}

func (h *Handler) catalogHome(w http.ResponseWriter, r *http.Request) {
	jobs, err := h.app.Query.ListJobs.Handle(r.Context(), query.ListJobs{})
	if err != nil {
		h.catalogFail(w, r, err, http.StatusInternalServerError, catalogPageData{Title: "ROM catalog"})
		return
	}
	platforms, err := h.app.Query.ListCatalogPlatforms.Handle(r.Context(), query.ListCatalogPlatforms{})
	if err != nil {
		h.catalogFail(w, r, err, http.StatusInternalServerError, catalogPageData{Title: "ROM catalog"})
		return
	}
	h.catalogRender(w, http.StatusOK, catalogPageData{
		Title:      "ROM catalog",
		Platforms:  platforms,
		Jobs:       newJobViews(jobs),
		ActiveJobs: activeJobs(jobs),
	})
}

func (h *Handler) catalogSearch(w http.ResponseWriter, r *http.Request) {
	text := strings.TrimSpace(r.URL.Query().Get("q"))
	jobs, err := h.app.Query.ListJobs.Handle(r.Context(), query.ListJobs{})
	if err != nil {
		h.catalogFail(w, r, err, http.StatusInternalServerError, catalogPageData{Title: "Search"})
		return
	}
	data := catalogPageData{Title: "Search", Searching: true, Query: text, Jobs: newJobViews(jobs), ActiveJobs: activeJobs(jobs)}
	if text != "" {
		result, err := h.app.Query.SearchAllGames.Handle(r.Context(), query.SearchAllGames{Text: text, Limit: searchGroupLimit})
		if err != nil {
			h.catalogFail(w, r, err, http.StatusBadGateway, data)
			return
		}
		data.FailedSources = append(data.FailedSources, result.FailedPlatforms...)
		for _, group := range result.Platforms {
			data.Groups = append(data.Groups, searchGroupView{Platform: group.Platform, Games: h.newGameViews(r.Context(), group.Games)})
			data.FailedSources = append(data.FailedSources, group.FailedSources...)
		}
	}
	h.catalogRender(w, http.StatusOK, data)
}

func (h *Handler) catalogPlatform(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	detail, err := h.app.Query.ObtainPlatform.Handle(r.Context(), query.ObtainPlatform{Slug: slug})
	if errors.Is(err, rom.ErrUnknownPlatform) {
		h.catalogRender(w, http.StatusNotFound, catalogPageData{Title: "Unknown platform", Error: "unknown platform " + slug})
		return
	}
	if err != nil {
		h.catalogFail(w, r, err, http.StatusInternalServerError, catalogPageData{Title: slug})
		return
	}
	platform := detail.Platform
	text := r.URL.Query().Get("q")
	offset, _ := catalogPagingInt(r.URL.Query().Get("offset"), 0)
	limit, ok := catalogPagingInt(r.URL.Query().Get("limit"), defaultCatalogLimit)
	if !ok {
		limit = defaultCatalogLimit
	}
	if limit > maxCatalogLimit {
		limit = maxCatalogLimit
	}
	games, err := h.catalogGames(r.Context(), platform.Slug(), text, offset, limit+1)
	if err != nil {
		h.catalogFail(w, r, err, http.StatusBadGateway, catalogPageData{Title: platform.Name(), Platform: &platform})
		return
	}
	gamesList := games.Games()
	hasNext := len(gamesList) > limit
	if hasNext {
		gamesList = gamesList[:limit]
	}
	jobs, err := h.app.Query.ListJobs.Handle(r.Context(), query.ListJobs{})
	if err != nil {
		h.catalogFail(w, r, err, http.StatusInternalServerError, catalogPageData{Title: platform.Name()})
		return
	}
	h.catalogRender(w, http.StatusOK, catalogPageData{
		Title:         platform.Name(),
		Platform:      &platform,
		Listing:       true,
		Games:         h.newGameViews(r.Context(), gamesList),
		FailedSources: games.FailedSources(),
		Query:         text,
		Total:         len(gamesList),
		Jobs:          newJobViews(jobs),
		ActiveJobs:    activeJobs(jobs),
		Destination:   detail.Destination,
		Limit:         limit,
		Offset:        offset,
		HasPrev:       offset > 0,
		HasNext:       hasNext,
		PrevOffset:    max(0, offset-limit),
		NextOffset:    offset + limit,
	})
}

func (h *Handler) catalogGame(w http.ResponseWriter, r *http.Request) {
	id, err := decodeID(r.PathValue("id"))
	if err != nil {
		h.catalogRender(w, http.StatusBadRequest, catalogPageData{Title: "Bad game", Error: "bad game id"})
		return
	}
	game, err := h.app.Query.ObtainGame.Handle(r.Context(), query.ObtainGame{ID: id})
	if errors.Is(err, rom.ErrGameNotFound) {
		h.catalogRender(w, http.StatusNotFound, catalogPageData{Title: "Unknown game", Error: "game not found"})
		return
	}
	if err != nil {
		h.catalogFail(w, r, err, http.StatusInternalServerError, catalogPageData{Title: "Game"})
		return
	}
	detail, err := h.app.Query.ObtainPlatform.Handle(r.Context(), query.ObtainPlatform{Slug: game.Platform()})
	if err != nil {
		h.catalogFail(w, r, err, http.StatusInternalServerError, catalogPageData{Title: game.Title()})
		return
	}
	jobs, err := h.app.Query.ListJobs.Handle(r.Context(), query.ListJobs{})
	if err != nil {
		h.catalogFail(w, r, err, http.StatusInternalServerError, catalogPageData{Title: game.Title()})
		return
	}
	platform := detail.Platform
	view := h.newGameView(r.Context(), game)
	h.catalogRender(w, http.StatusOK, catalogPageData{
		Title:       game.Title(),
		Platform:    &platform,
		Game:        &view,
		Jobs:        newJobViews(jobs),
		ActiveJobs:  activeJobs(jobs),
		Destination: detail.Destination,
	})
}

func (h *Handler) catalogFail(w http.ResponseWriter, r *http.Request, err error, status int, data catalogPageData) {
	h.logFailure(r, err)
	data.Error = genericErrorMessage
	h.catalogRender(w, status, data)
}

func (h *Handler) catalogCover(w http.ResponseWriter, r *http.Request) {
	params := r.URL.Query()
	platform, title := params.Get("platform"), params.Get("title")
	if platform == "" || title == "" || len(title) > maxCoverTitleBytes {
		http.Error(w, "bad cover request", http.StatusBadRequest)
		return
	}
	if h.app.Query.ObtainCover == nil {
		http.NotFound(w, r)
		return
	}
	cover, err := h.app.Query.ObtainCover.Handle(r.Context(), query.ObtainCover{Platform: platform, Title: title})
	switch {
	case errors.Is(err, rom.ErrCoverNotFound), errors.Is(err, rom.ErrUnknownPlatform):
		w.Header().Set("Cache-Control", "public, max-age=3600")
		http.NotFound(w, r)
		return
	case err != nil:
		slog.Warn("cover unavailable", "platform", platform, "title", title, "error", err)
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, "cover unavailable", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", cover.ContentType())
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=604800, immutable")
	_, _ = w.Write(cover.Data())
}
