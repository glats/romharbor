package web

import (
	"time"

	"app.ddd/internal/domain/rom/catalog"
	"app.ddd/internal/domain/rom/compatibility"
	"app.ddd/internal/domain/rom/install"
)

type catalogPlatformResponse struct {
	Slug       string   `json:"slug"`
	Dir        string   `json:"dir"`
	Name       string   `json:"name"`
	Cores      []string `json:"cores"`
	Extensions []string `json:"extensions"`
	Queries    []string `json:"queries"`
	Thumbnails string   `json:"thumbnails"`
	Count      int      `json:"count"`
}

type catalogFileResponse struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	MD5     string `json:"md5"`
	SHA1    string `json:"sha1"`
	SHA256  string `json:"sha256"`
	URL     string `json:"url"`
	Archive bool   `json:"archive"`
}

type catalogGameResponse struct {
	ID          string                `json:"id"`
	Source      string                `json:"source"`
	Platform    string                `json:"platform"`
	Title       string                `json:"title"`
	Region      string                `json:"region"`
	Size        int64                 `json:"size"`
	Cover       string                `json:"cover"`
	Screenshots []string              `json:"screenshots"`
	PageURL     string                `json:"page_url"`
	Files       []catalogFileResponse `json:"files"`
}

type catalogGamesResponse struct {
	Games         []catalogGameResponse `json:"games"`
	FailedSources []string              `json:"failed_sources,omitempty"`
}

type jobResponse struct {
	ID         string    `json:"id"`
	GameID     string    `json:"game_id"`
	Title      string    `json:"title"`
	Status     string    `json:"status"`
	Downloaded int64     `json:"downloaded"`
	Total      int64     `json:"total"`
	Error      string    `json:"error,omitempty"`
	Path       string    `json:"path,omitempty"`
	Started    time.Time `json:"started"`
	Finished   time.Time `json:"finished,omitempty"`
}

type destinationCompatibilityResponse struct {
	Destination      string `json:"destination"`
	Status           string `json:"status"`
	Reason           string `json:"reason"`
	Evidence         string `json:"evidence"`
	GameplayVerified bool   `json:"gameplay_verified"`
}

type gameReadinessResponse struct {
	Status        string                             `json:"status"`
	EntryPoint    string                             `json:"entry_point,omitempty"`
	Files         []string                           `json:"files,omitempty"`
	MissingFiles  []string                           `json:"missing_files,omitempty"`
	MissingDiscs  []int                              `json:"missing_discs,omitempty"`
	Reason        string                             `json:"reason,omitempty"`
	BundleReady   bool                               `json:"bundle_ready"`
	Compatibility []destinationCompatibilityResponse `json:"compatibility,omitempty"`
}

func newCatalogPlatformResponse(p catalog.PlatformCount) catalogPlatformResponse {
	pl := p.Platform()
	return catalogPlatformResponse{
		Slug:       pl.Slug(),
		Dir:        pl.Dir(),
		Name:       pl.Name(),
		Cores:      pl.Cores(),
		Extensions: pl.Extensions(),
		Queries:    pl.Queries(),
		Thumbnails: pl.Thumbnails(),
		Count:      p.Count(),
	}
}

func newCatalogFileResponses(files []catalog.File) []catalogFileResponse {
	if files == nil {
		return nil
	}
	out := make([]catalogFileResponse, 0, len(files))
	for _, f := range files {
		out = append(out, catalogFileResponse{
			Name:    f.Name(),
			Size:    f.Size(),
			MD5:     f.MD5(),
			SHA1:    f.SHA1(),
			SHA256:  f.SHA256(),
			URL:     f.URL(),
			Archive: f.Archive(),
		})
	}
	return out
}

func newCatalogGameResponse(g catalog.Game) catalogGameResponse {
	return catalogGameResponse{
		ID:          g.ID(),
		Source:      g.Source(),
		Platform:    g.Platform(),
		Title:       g.Title(),
		Region:      g.Region(),
		Size:        g.Size(),
		Cover:       g.Cover(),
		Screenshots: g.Screenshots(),
		PageURL:     g.PageURL(),
		Files:       newCatalogFileResponses(g.Files()),
	}
}

func newCatalogGameResponses(games []catalog.Game) []catalogGameResponse {
	if games == nil {
		return nil
	}
	out := make([]catalogGameResponse, 0, len(games))
	for _, g := range games {
		out = append(out, newCatalogGameResponse(g))
	}
	return out
}

func newJobResponse(j install.Job) jobResponse {
	return jobResponse{
		ID:         j.ID(),
		GameID:     j.GameID(),
		Title:      j.Title(),
		Status:     j.Status().String(),
		Downloaded: j.Downloaded(),
		Total:      j.Total(),
		Error:      j.ErrorMessage(),
		Path:       j.Path(),
		Started:    j.Started(),
		Finished:   j.Finished(),
	}
}

func newJobResponses(jobs []install.Job) []jobResponse {
	out := make([]jobResponse, 0, len(jobs))
	for _, j := range jobs {
		out = append(out, newJobResponse(j))
	}
	return out
}

func newGameReadinessResponse(r compatibility.GameReadiness) gameReadinessResponse {
	var destinations []destinationCompatibilityResponse
	if len(r.Compatibility()) > 0 {
		destinations = make([]destinationCompatibilityResponse, 0, len(r.Compatibility()))
		for _, c := range r.Compatibility() {
			destinations = append(destinations, destinationCompatibilityResponse{
				Destination:      c.Destination(),
				Status:           c.Status(),
				Reason:           c.Reason(),
				Evidence:         c.Evidence(),
				GameplayVerified: c.GameplayVerified(),
			})
		}
	}
	return gameReadinessResponse{
		Status:        r.Status().String(),
		EntryPoint:    r.EntryPoint(),
		Files:         r.Files(),
		MissingFiles:  r.MissingFiles(),
		MissingDiscs:  r.MissingDiscs(),
		Reason:        r.Reason(),
		BundleReady:   r.BundleReady(),
		Compatibility: destinations,
	}
}
