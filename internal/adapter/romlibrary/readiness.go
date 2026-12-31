package romlibrary

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"

	"app.ddd/internal/domain/rom/catalog"
	"app.ddd/internal/domain/rom/compatibility"
	"app.ddd/internal/domain/rom/install"
)

const undeclaredDiscCount = "The source did not declare how many discs this release has."

func installedPlayStationJob(job install.Job) bool {
	return job.Status() == install.JobDone && job.IsPlayStation() && containedReference(job.Path()) && fs.ValidPath(job.Path())
}

func (l *Library) InspectGame(ctx context.Context, job install.Job) compatibility.GameReadiness {
	if !installedPlayStationJob(job) {
		return compatibility.NewGameReadiness(
			compatibility.WithReadinessStatus(compatibility.ReadinessUnknown),
			compatibility.WithReadinessReason("Installed PlayStation game not available for inspection."),
		)
	}
	root, err := os.OpenRoot(l.Root)
	if err != nil {
		return compatibility.NewGameReadiness(
			compatibility.WithReadinessStatus(compatibility.ReadinessUnknown),
			compatibility.WithReadinessReason("The library cannot be read."),
		)
	}
	defer func() { _ = root.Close() }()
	return inspectInstalledGame(ctx, root, job, nil)
}

func inspectInstalledGame(ctx context.Context, root *os.Root, job install.Job, indexes map[string][sha256.Size]byte) compatibility.GameReadiness {
	status := compatibility.ReadinessComplete
	entryPoint := job.Path()
	artifact := path.Base(job.Path())
	group, disc, numbered := catalog.DiscOf(strings.TrimSuffix(artifact, path.Ext(artifact)))
	if numbered {
		playlist := path.Join(path.Dir(job.Path()), group+".m3u")
		if _, err := root.Stat(playlist); !errors.Is(err, fs.ErrNotExist) {
			entryPoint = playlist
		}
	}
	if info, err := root.Stat(entryPoint); err == nil && info.IsDir() {
		entry, err := discDirectoryEntry(root, entryPoint)
		if err != nil || entry == "" {
			return compatibility.NewGameReadiness(
				compatibility.WithReadinessStatus(compatibility.ReadinessUnknown),
				compatibility.WithReadinessReason("No disc entry point could be identified."),
			)
		}
		entryPoint = entry
	}

	walk := bundleInspection{
		ctx: ctx, root: root, indexes: indexes,
		seen: map[string]bool{}, visiting: map[string]bool{}, discs: map[int]bool{},
	}
	walk.inspect(entryPoint, 0)
	playlist := strings.EqualFold(path.Ext(entryPoint), ".m3u")
	_, sourceDisc, sourceNumbered := catalog.DiscOf(job.Title())
	if !playlist && len(walk.files) > 0 {
		if numbered {
			walk.discs[disc] = true
		} else if sourceNumbered {
			walk.discs[sourceDisc] = true
		}
	}
	if playlist || numbered || sourceNumbered {
		total := catalog.DeclaredDiscCount(job.Title())
		switch {
		case total == 0 && walk.reason == "":
			walk.reason = undeclaredDiscCount
		case total > 0 && !walk.unnumberedEntry:
			for number := 1; number <= total; number++ {
				if !walk.discs[number] {
					walk.missingDiscs = append(walk.missingDiscs, number)
				}
			}
		case total > 0 && walk.reason == "":
			walk.reason = "The playlist does not identify every disc by number."
		}
	}
	sort.Strings(walk.missingFiles)
	switch {
	case len(walk.missingFiles) > 0 || len(walk.missingDiscs) > 0:
		status = compatibility.ReadinessIncomplete
	case walk.reason != "":
		status = compatibility.ReadinessUnknown
	}
	return compatibility.NewGameReadiness(
		compatibility.WithReadinessStatus(status),
		compatibility.WithReadinessEntryPoint(entryPoint),
		compatibility.WithReadinessFiles(walk.files),
		compatibility.WithReadinessMissingFiles(walk.missingFiles),
		compatibility.WithReadinessMissingDiscs(walk.missingDiscs),
		compatibility.WithReadinessReason(walk.reason),
	)
}

func discDirectoryEntry(root *os.Root, name string) (string, error) {
	dir, err := root.Open(name)
	if err != nil {
		return "", err
	}
	defer func() { _ = dir.Close() }()
	files, err := dir.ReadDir(-1)
	if err != nil {
		return "", err
	}
	best, playlist, rank := "", "", len(discIndexes)
	for _, file := range files {
		if file.Type().IsRegular() && strings.EqualFold(path.Ext(file.Name()), ".m3u") {
			if playlist != "" {
				return "", nil
			}
			playlist = file.Name()
		}
		r := indexRank(file.Name())
		if file.Type().IsRegular() && r >= 0 && (r < rank || r == rank && file.Name() < best) {
			best, rank = file.Name(), r
		}
	}
	if playlist != "" {
		return path.Join(name, playlist), nil
	}
	if best == "" {
		return "", nil
	}
	return path.Join(name, best), nil
}

type bundleInspection struct {
	ctx             context.Context
	root            *os.Root
	files           []string
	missingFiles    []string
	missingDiscs    []int
	reason          string
	seen            map[string]bool
	visiting        map[string]bool
	discs           map[int]bool
	indexes         map[string][sha256.Size]byte
	unnumberedEntry bool
}

func (w *bundleInspection) inspect(name string, depth int) {
	if w.visiting[name] {
		w.reason = "A game index references itself through a cycle."
		return
	}
	if w.seen[name] {
		return
	}
	if w.ctx.Err() != nil || depth > 3 || len(w.seen) >= 256 {
		w.reason = "Bundle inspection did not finish."
		return
	}
	w.seen[name] = true
	w.visiting[name] = true
	defer delete(w.visiting, name)
	info, err := w.root.Stat(name)
	if errors.Is(err, fs.ErrNotExist) {
		w.missingFiles = append(w.missingFiles, name)
		return
	}
	if err != nil || !info.Mode().IsRegular() {
		w.reason = "A bundle file cannot be read safely."
		return
	}
	w.files = append(w.files, name)
	if !isIndexName(name) {
		return
	}
	file, err := w.root.Open(name)
	if err != nil {
		w.reason = "A game index cannot be read."
		return
	}
	defer func() { _ = file.Close() }()
	body, err := io.ReadAll(io.LimitReader(file, maxIndexBytes+1))
	if err != nil || len(body) > maxIndexBytes {
		w.reason = "A game index cannot be read."
		return
	}
	if w.indexes != nil {
		w.indexes[name] = sha256.Sum256(body)
	}
	refs, err := parseIndex(name, body)
	if err != nil || len(refs) == 0 {
		w.reason = "A game index has no usable file references."
		return
	}
	if strings.EqualFold(path.Ext(name), ".cue") {
		for _, line := range splitLines(string(body)) {
			fields := splitFields(line)
			if len(fields) > 0 && strings.EqualFold(fields[0], "FILE") && (len(fields) != 3 || fields[1] == "" || strings.Count(line, "\"")%2 != 0) {
				w.reason = "A cue sheet contains a malformed file directive."
				break
			}
		}
	}
	for _, ref := range refs {
		if w.indexes != nil && (!containedReference(ref) || !portableBundleName(path.Clean(ref))) {
			w.reason = "A game index contains a non-portable file reference."
			continue
		}
		ref = normalizeReference(ref)
		if !containedReference(ref) {
			w.reason = "A game index contains an unsafe file reference."
			continue
		}
		if strings.EqualFold(path.Ext(name), ".m3u") && depth == 0 {
			if _, number, ok := catalog.DiscOf(ref); ok {
				w.discs[number] = true
			} else {
				w.unnumberedEntry = true
			}
		}
		w.inspect(path.Join(path.Dir(name), ref), depth+1)
	}
}
