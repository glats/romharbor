package web

import (
	"context"
	"fmt"
	"net/url"
	"sort"

	"app.ddd/internal/app/query"
	"app.ddd/internal/domain/rom/catalog"
	"app.ddd/internal/domain/rom/compatibility"
	"app.ddd/internal/domain/rom/install"
)

// humanSize renders a byte count for the gallery.
func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for size := n / unit; size >= unit; size /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

// compatibilityLabel names the compatibility state of a game, empty when the
// view model carries none.
func labelHint(label string) string {
	switch label {
	case compatibility.LabelHeavy:
		return "Demanding on a handheld. On Knulli set the core to mupen64plus-next and keep the ROM as .z64; if a menu ignores the D-pad, map the D-pad to the analog stick."
	}
	return ""
}

func compatibilityLabel(compatible *bool) string {
	if compatible == nil {
		return ""
	}
	if *compatible {
		return "compatible"
	}
	return "incompatible"
}

func coverURL(g catalog.Game) string {
	if g.Cover() == "" || g.Platform() == "" || g.Title() == "" {
		return ""
	}
	return "/cover?" + url.Values{"platform": {g.Platform()}, "title": {g.Title()}}.Encode()
}

// newGameView turns a catalog game into the view the pages render.
func (h *Handler) newGameView(ctx context.Context, g catalog.Game) gameView {
	var labels []string
	var compatible *bool
	if compat, err := h.app.Query.EvaluateCompatibility.Handle(ctx, query.EvaluateCompatibility{Game: g}); err == nil && compat.Known {
		labels = compat.Labels
		compatible = new(compat.Compatible)
	}
	return gameView{
		Labels:     labels,
		Compatible: compatible,
		ID:         g.ID(),
		Title:      g.Title(),
		Region:     g.Region(),
		Size:       g.Size(),
		Cover:      coverURL(g),
		Source:     g.Source(),
		Platform:   g.Platform(),
		PageURL:    g.PageURL(),
		Files:      g.Files(),
	}
}

// newGameViews turns the games of a listing into the views the pages render.
func (h *Handler) newGameViews(ctx context.Context, games []catalog.Game) []gameView {
	views := make([]gameView, 0, len(games))
	for _, g := range games {
		views = append(views, h.newGameView(ctx, g))
	}
	return views
}

// newJobView turns a download job into the view the panel renders.
func newJobView(j install.Job) jobView {
	return jobView{
		ID:         j.ID(),
		Title:      j.Title(),
		Status:     j.Status().String(),
		Platform:   j.PlatformFolder(),
		Downloaded: j.Downloaded(),
		Total:      j.Total(),
		Percent:    j.ProgressPercent(),
		Error:      j.ErrorMessage(),
		Path:       j.Path(),
	}
}

// newJobViews turns the download jobs into the views the panel renders, newest
// job first.
func newJobViews(jobs []install.Job) []jobView {
	views := make([]jobView, 0, len(jobs))
	for _, j := range jobs {
		views = append(views, newJobView(j))
	}
	sort.SliceStable(views, func(i, k int) bool {
		return jobNumber(views[i].ID) > jobNumber(views[k].ID)
	})
	return views
}

// activeJobs counts the downloads that are still queued or running.
func activeJobs(jobs []install.Job) int {
	count := 0
	for _, j := range jobs {
		if j.IsActive() {
			count++
		}
	}
	return count
}
