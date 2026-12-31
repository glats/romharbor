package romlibrary

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"app.ddd/internal/adapter"
	"app.ddd/internal/domain/rom/catalog"
	"app.ddd/internal/domain/rom/install"
)

const (
	statusBadRequest     = 400
	statusUnauthorized   = 401
	statusForbidden      = 403
	statusNotFound       = 404
	statusGone           = 410
	defaultMaxConcurrent = 4
)

// errRestart asks for the download to start again from its first byte.
var errRestart = errors.New("restart the download")

type keyGate struct {
	ch   chan struct{}
	refs int
}

type Library struct {
	installOnce   sync.Once
	installGate   chan struct{}
	destMu        sync.Mutex
	destLocks     map[string]*keyGate
	maxConcurrent int
	limits        extractLimits
	Root          string
	Fetcher       adapter.RomFetcher
}

type Option func(*Library)

func WithFetcher(fetcher adapter.RomFetcher) Option {
	return func(l *Library) { l.Fetcher = fetcher }
}

func WithMaxConcurrent(n int) Option {
	return func(l *Library) { l.maxConcurrent = n }
}

func New(root string, options ...Option) *Library {
	l := &Library{Root: root}
	for _, option := range options {
		option(l)
	}
	return l
}

var (
	_ adapter.RomLibrary       = (*Library)(nil)
	_ adapter.RomGameInspector = (*Library)(nil)
)

// Install downloads the file into the library and reports where it landed as a
// slash-separated path relative to the library root.
func (l *Library) Install(ctx context.Context, req install.InstallRequest, progress func(downloaded, total int64)) (install.InstallResult, error) {
	return l.install(ctx, req, progress)
}

func (l *Library) install(ctx context.Context, req install.InstallRequest, progress func(downloaded, total int64)) (install.InstallResult, error) {
	l.installOnce.Do(func() {
		concurrency := l.maxConcurrent
		if concurrency <= 0 {
			concurrency = defaultMaxConcurrent
		}
		l.installGate = make(chan struct{}, concurrency)
		l.destLocks = map[string]*keyGate{}
		if l.limits == (extractLimits{}) {
			l.limits = defaultExtractLimits
		}
	})
	if err := ctx.Err(); err != nil {
		return install.InstallResult{}, err
	}
	if l.Root == "" {
		return install.InstallResult{}, errors.New("library root is not set")
	}
	file := req.File()
	platform := req.Platform()
	if file.URL() == "" {
		return install.InstallResult{}, fmt.Errorf("%s has no download URL", file.Name())
	}
	plan, err := install.PlanInstall(platform, file)
	if err != nil {
		return install.InstallResult{}, err
	}
	releaseDest, err := l.acquireDestination(ctx, installLockKey(plan))
	if err != nil {
		return install.InstallResult{}, err
	}
	defer releaseDest()
	select {
	case l.installGate <- struct{}{}:
		defer func() { <-l.installGate }()
	case <-ctx.Done():
		return install.InstallResult{}, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return install.InstallResult{}, err
	}
	result, err := l.installLocked(ctx, file, platform, plan, progress)
	if err != nil {
		return result, err
	}
	relative, err := filepath.Rel(filepath.Clean(l.Root), result.Path())
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return install.InstallResult{}, notRetryable(fmt.Errorf("installed path %q is outside the library root %q", result.Path(), l.Root))
	}
	if err := writePlaylist(result.Path()); err != nil {
		slog.Warn("refresh disc playlist", "path", result.Path(), "error", err)
	}
	return result.WithPath(filepath.ToSlash(relative)), nil
}

func (l *Library) installLocked(ctx context.Context, file catalog.File, platform catalog.Platform, plan install.InstallPlan, progress func(downloaded, total int64)) (install.InstallResult, error) {
	dir := filepath.Join(l.Root, plan.Folder())
	target, err := l.targetPath(plan.Folder(), plan.Base()+plan.Ext())
	if err != nil {
		return install.InstallResult{}, err
	}
	if install.SkipInstall(plan, existingFile(target)) {
		return install.NewInstallResult(target, plan.Size(), true, false), nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return install.InstallResult{}, fmt.Errorf("create %s: %w", dir, err)
	}
	part := target + ".part"
	if progress == nil {
		progress = func(int64, int64) {}
	}
	sums, err := l.fetch(ctx, file, part, progress)
	if err != nil {
		if errors.Is(err, install.ErrNotRetryable) {
			discard(part)
		}
		return install.InstallResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return install.InstallResult{}, err
	}
	if err := checkSize(part, file); err != nil {
		discard(part)
		return install.InstallResult{}, err
	}
	if err := sums.verify(); err != nil {
		discard(part)
		return install.InstallResult{}, err
	}
	if plan.Archive() {
		return l.installArchive(ctx, plan, dir, part, platform.Extensions())
	}
	if err := commitInstall(part, tempPath(dir, filepath.Base(target)), target, dir); err != nil {
		return install.InstallResult{}, err
	}
	discard(part)
	return installedResult(target, false)
}

func (l *Library) installArchive(ctx context.Context, plan install.InstallPlan, dir, archivePath string, exts []string) (install.InstallResult, error) {
	workDir, err := os.MkdirTemp(dir, ".extract-")
	if err != nil {
		discard(archivePath)
		return install.InstallResult{}, fmt.Errorf("create extraction directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(workDir) }()

	if err := ctx.Err(); err != nil {
		return install.InstallResult{}, err
	}
	entries, closeArchive, err := openArchive(l.limits, plan.Ext(), archivePath)
	if err != nil {
		if errors.Is(err, install.ErrNotRetryable) {
			discard(archivePath)
		}
		return install.InstallResult{}, err
	}
	defer closeArchive()

	if index, ok := findIndex(entries, exts); ok {
		return l.installSet(ctx, plan, dir, index, entries, workDir, archivePath)
	}
	romPath, romExt, err := extractEntry(ctx, l.limits, entries, workDir, exts)
	if err != nil {
		if errors.Is(err, install.ErrNotRetryable) {
			discard(archivePath)
		}
		return install.InstallResult{}, err
	}
	target, err := l.targetPath(plan.Folder(), plan.Base()+romExt)
	if err != nil {
		return install.InstallResult{}, err
	}
	if err := commitInstall(romPath, tempPath(dir, plan.Base()+romExt), target, dir); err != nil {
		return install.InstallResult{}, err
	}
	discard(archivePath)
	return installedResult(target, true)
}

// installSet installs the index of a set and every piece it references into one
// folder of the library.
func (l *Library) installSet(ctx context.Context, plan install.InstallPlan, dir string, index archiveEntry, entries []archiveEntry, workDir, archivePath string) (install.InstallResult, error) {
	folder, err := l.targetPath(plan.Folder(), plan.Base())
	if err != nil {
		return install.InstallResult{}, err
	}
	switch info, statErr := os.Stat(folder); {
	case statErr == nil && info.IsDir():
		if install.SkipSet(existingFile(filepath.Join(folder, path.Base(index.name)))) {
			discard(archivePath)
			return installedSetResult(folder, true, true)
		}
		discard(archivePath)
		return install.InstallResult{}, notRetryable(fmt.Errorf("%s already holds a folder that is not a set", folder))
	case statErr == nil:
		discard(archivePath)
		return install.InstallResult{}, notRetryable(fmt.Errorf("%s already holds a file", folder))
	case !os.IsNotExist(statErr):
		discard(archivePath)
		return install.InstallResult{}, fmt.Errorf("stat %s: %w", folder, statErr)
	}
	pieces, err := resolveSet(entries, index)
	if err != nil {
		if errors.Is(err, install.ErrNotRetryable) {
			discard(archivePath)
		}
		return install.InstallResult{}, err
	}
	staged := filepath.Join(workDir, plan.Base())
	if err := writeSet(ctx, l.limits, pieces, staged); err != nil {
		if errors.Is(err, install.ErrNotRetryable) {
			discard(archivePath)
		}
		return install.InstallResult{}, err
	}
	if err := commitInstall(staged, tempPath(dir, plan.Base()), folder, dir); err != nil {
		return install.InstallResult{}, err
	}
	discard(archivePath)
	return installedSetResult(folder, false, true)
}

func installLockKey(plan install.InstallPlan) string {
	if group, _, ok := catalog.DiscOf(plan.Base()); ok {
		return plan.Folder() + "/" + group
	}
	return plan.Folder() + "/" + plan.Base()
}

func (l *Library) acquireDestination(ctx context.Context, key string) (func(), error) {
	l.destMu.Lock()
	gate, ok := l.destLocks[key]
	if !ok {
		gate = &keyGate{ch: make(chan struct{}, 1)}
		l.destLocks[key] = gate
	}
	gate.refs++
	l.destMu.Unlock()

	select {
	case gate.ch <- struct{}{}:
		return func() {
			<-gate.ch
			l.releaseDestination(key, gate)
		}, nil
	case <-ctx.Done():
		l.releaseDestination(key, gate)
		return nil, ctx.Err()
	}
}

func (l *Library) releaseDestination(key string, gate *keyGate) {
	l.destMu.Lock()
	gate.refs--
	if gate.refs == 0 && l.destLocks[key] == gate {
		delete(l.destLocks, key)
	}
	l.destMu.Unlock()
}

// targetPath returns the path a file takes inside the library and refuses a
// path that would leave the root.
func (l *Library) targetPath(folder, name string) (string, error) {
	rel, err := install.LibraryPath(folder, name)
	if err != nil {
		return "", notRetryable(err)
	}
	return filepath.Join(l.Root, filepath.FromSlash(rel)), nil
}

func tempPath(dir, name string) string {
	return filepath.Join(dir, "."+name+".tmp")
}

// existingFile reports what the library holds at the path.
func existingFile(target string) install.ExistingFile {
	info, err := os.Stat(target)
	if err != nil {
		return install.ExistingFile{}
	}
	return install.NewExistingFile(true, info.Mode().IsRegular(), info.Size())
}

func installedResult(path string, extracted bool) (install.InstallResult, error) {
	info, err := os.Stat(path)
	if err != nil {
		return install.InstallResult{}, fmt.Errorf("stat installed ROM: %w", err)
	}
	return install.NewInstallResult(path, info.Size(), false, extracted), nil
}

// installedSetResult reports the folder that holds a set and the bytes it holds.
func installedSetResult(folder string, skipped, extracted bool) (install.InstallResult, error) {
	size, err := folderSize(folder)
	if err != nil {
		return install.InstallResult{}, fmt.Errorf("measure %s: %w", folder, err)
	}
	return install.NewInstallResult(folder, size, skipped, extracted), nil
}

// folderSize returns the bytes the files of a folder hold.
func folderSize(folder string) (int64, error) {
	var total int64
	err := filepath.WalkDir(folder, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		return nil
	})
	if err != nil {
		return 0, err
	}
	return total, nil
}

// fetch downloads the file into part and returns the digests of the whole
// file. A part that the server cannot resume is dropped and downloaded again.
func (l *Library) fetch(ctx context.Context, file catalog.File, part string, progress func(downloaded, total int64)) (*checksums, error) {
	sums, err := l.fetchFrom(ctx, file, part, partSize(part), progress)
	if !errors.Is(err, errRestart) {
		return sums, err
	}
	discard(part)
	return l.fetchFrom(ctx, file, part, 0, progress)
}

// fetchFrom downloads the file into part, resuming at offset when the server
// honors it, and returns the digests of the whole file.
func (l *Library) fetchFrom(ctx context.Context, file catalog.File, part string, offset int64, progress func(downloaded, total int64)) (*checksums, error) {
	if l.Fetcher == nil {
		return nil, errors.New("download fetcher is not configured")
	}
	sums := newChecksums(file)
	ifRange := ""
	if offset > 0 {
		ifRange = readValidator(part)
	}
	stream, err := l.Fetcher.Fetch(ctx, file.URL(), offset, ifRange)
	if err != nil {
		var urlErr adapter.InvalidURLError
		var statusErr adapter.HTTPStatusError
		var rangeErr adapter.RangeNotSatisfiableError
		switch {
		case errors.As(err, &urlErr) && urlErr.IsInvalidURL():
			return nil, notRetryable(fmt.Errorf("build request for %s: %w", file.Name(), err))
		case errors.As(err, &rangeErr) && rangeErr.IsRangeNotSatisfiable():
			return completePart(ctx, file, part)
		case errors.As(err, &statusErr):
			wrapped := fmt.Errorf("download %s: %w", file.Name(), err)
			if permanentStatus(statusErr.HTTPStatusCode()) {
				return nil, notRetryable(wrapped)
			}
			return nil, wrapped
		case err != nil:
			return nil, fmt.Errorf("download %s: %w", file.Name(), err)
		}
	}
	defer func() { _ = stream.Close() }()

	var done int64
	if stream.IsPartial() {
		if err := sums.hashFile(ctx, part); err != nil {
			return nil, err
		}
		if err := checkContentRange(stream.RangeHeader(), offset, file.Size(), stream.ContentLength()); err != nil {
			return nil, fmt.Errorf("%w: %w", errRestart, err)
		}
		done = offset
	}
	flags := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	if stream.IsPartial() {
		flags = os.O_WRONLY | os.O_CREATE | os.O_APPEND
	} else if err := writeValidator(part, stream.EntityValidator()); err != nil {
		return nil, err
	}
	out, err := os.OpenFile(part, flags, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", part, err)
	}
	total := file.Size()
	if stream.ContentLength() >= 0 {
		total = done + stream.ContentLength()
	}
	if total < 0 {
		total = 0
	}
	w := io.MultiWriter(&progressWriter{w: out, downloaded: done, total: total, report: progress}, sums)
	_, copyErr := io.Copy(w, stream)
	if copyErr == nil {
		copyErr = out.Sync()
	}
	if closeErr := out.Close(); copyErr == nil {
		copyErr = closeErr
	}
	if copyErr != nil {
		return nil, fmt.Errorf("download %s: %w", file.Name(), copyErr)
	}
	return sums, nil
}

// completePart reports the part as the whole file when its size matches the
// published one and its checksum does not contradict it.
func completePart(ctx context.Context, file catalog.File, part string) (*checksums, error) {
	sums := newChecksums(file)
	if file.Size() <= 0 || partSize(part) != file.Size() {
		discard(part)
		return nil, errRangeNotSatisfiable(file)
	}
	if err := sums.hashFile(ctx, part); err != nil {
		return nil, err
	}
	if _, _, _, mismatch := sums.mismatch(); mismatch {
		discard(part)
		return nil, errRangeNotSatisfiable(file)
	}
	return sums, nil
}

// errRangeNotSatisfiable reports a part the server cannot resume.
func errRangeNotSatisfiable(file catalog.File) error {
	return fmt.Errorf("download %s: partial file no longer matches the source, discarded; retry", file.Name())
}

// checkContentRange validates the Content-Range of a partial answer against
// the offset that was asked for, the published size and the length of the
// body. The range is asked open-ended, so it must carry the rest of the file.
func checkContentRange(value string, offset, size, length int64) error {
	if value == "" {
		return errors.New("the server answered a partial request without a Content-Range")
	}
	start, end, total, ok := parseContentRange(value)
	if !ok {
		return fmt.Errorf("the server answered an unreadable Content-Range %q", value)
	}
	if start != offset {
		return fmt.Errorf("the server answered Content-Range %q, want the range to start at %d", value, offset)
	}
	if end < start {
		return fmt.Errorf("the server answered Content-Range %q, want the range to end at or after %d", value, start)
	}
	if total >= 0 && end >= total {
		return fmt.Errorf("the server answered Content-Range %q, want the range to end before %d", value, total)
	}
	if size > 0 {
		if total >= 0 && total != size {
			return fmt.Errorf("the server answered Content-Range %q, want a total of %d bytes", value, size)
		}
		if end != size-1 {
			return fmt.Errorf("the server answered Content-Range %q, want the range to end at %d", value, size-1)
		}
	}
	if length >= 0 && length != end-start+1 {
		return fmt.Errorf("the server answered Content-Range %q with %d bytes, want %d", value, length, end-start+1)
	}
	return nil
}

// parseContentRange reads the start and the total of a Content-Range header.
// A total of -1 means the header carries none.
func parseContentRange(value string) (start, end, total int64, ok bool) {
	rest, found := strings.CutPrefix(value, "bytes ")
	if !found {
		return 0, 0, 0, false
	}
	rangePart, totalPart, found := strings.Cut(rest, "/")
	if !found {
		return 0, 0, 0, false
	}
	startText, endText, found := strings.Cut(rangePart, "-")
	if !found {
		return 0, 0, 0, false
	}
	start, err := strconv.ParseInt(startText, 10, 64)
	if err != nil {
		return 0, 0, 0, false
	}
	end, err = strconv.ParseInt(endText, 10, 64)
	if err != nil {
		return 0, 0, 0, false
	}
	if totalPart == "*" {
		return start, end, -1, true
	}
	total, err = strconv.ParseInt(totalPart, 10, 64)
	if err != nil {
		return 0, 0, 0, false
	}
	return start, end, total, true
}

// checkSize compares the downloaded byte count with the published size.
func checkSize(part string, file catalog.File) error {
	if file.Size() <= 0 {
		return nil
	}
	got := partSize(part)
	if got == file.Size() {
		return nil
	}
	return fmt.Errorf("download %s: expected %d bytes, got %d", file.Name(), file.Size(), got)
}

// partSize returns the size of the partial download, zero when it is gone.
func partSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

// discard removes a partial download and the validator stored next to it.
func discard(part string) {
	_ = os.Remove(part)
	_ = os.Remove(validatorPath(part))
}

func validatorPath(part string) string { return part + ".meta" }

// readValidator returns the validator the part was downloaded under, empty
// when none was stored.
func readValidator(part string) string {
	data, err := os.ReadFile(validatorPath(part))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// writeValidator stores the validator of the representation the part holds;
// an empty validator removes any stored one.
func writeValidator(part, validator string) error {
	if validator == "" {
		_ = os.Remove(validatorPath(part))
		return nil
	}
	if err := os.WriteFile(validatorPath(part), []byte(validator), 0o644); err != nil {
		return fmt.Errorf("store the validator of %s: %w", part, err)
	}
	return nil
}

// permanentStatus reports whether an HTTP status a retry cannot fix.
func permanentStatus(code int) bool {
	switch code {
	case statusBadRequest, statusUnauthorized, statusForbidden, statusNotFound, statusGone:
		return true
	}
	return false
}

// notRetryable marks a failure a retry cannot fix.
func notRetryable(err error) error {
	return fmt.Errorf("%w: %w", err, install.ErrNotRetryable)
}

type progressWriter struct {
	w          io.Writer
	downloaded int64
	total      int64
	report     func(downloaded, total int64)
}

func (p *progressWriter) Write(b []byte) (int, error) {
	n, err := p.w.Write(b)
	p.downloaded += int64(n)
	p.report(p.downloaded, p.total)
	return n, err
}

// install moves src to target through tmp and syncs the directory so the
// rename survives a crash. A failed second rename puts the download back.
func commitInstall(src, tmp, target, dir string) error {
	if err := os.Rename(src, tmp); err != nil {
		return fmt.Errorf("stage %s: %w", target, err)
	}
	if err := os.Rename(tmp, target); err != nil {
		installErr := fmt.Errorf("install %s: %w", target, err)
		if restoreErr := os.Rename(tmp, src); restoreErr != nil {
			return fmt.Errorf("%w: the staged download stays at %s: %w", installErr, tmp, restoreErr)
		}
		return installErr
	}
	if err := syncDir(dir); err != nil {
		return fmt.Errorf("sync %s: %w", dir, err)
	}
	return nil
}

// syncDir flushes the directory entries so a rename survives a crash.
func syncDir(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return f.Sync()
}
