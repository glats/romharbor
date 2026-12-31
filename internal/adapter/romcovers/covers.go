package romcovers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"app.ddd/internal/adapter"
	"app.ddd/internal/domain/rom/catalog"
	"golang.org/x/sync/singleflight"
)

const (
	maxImageBytes     = 2 << 20
	fetchTimeout      = 15 * time.Second
	missingTTL        = 24 * time.Hour
	unavailableTTL    = 2 * time.Minute
	upstreamSlots     = 4
	defaultMaxBytes   = 256 << 20
	pruneTarget       = 80
	notFoundStatus    = 404
	markerMissing     = "missing"
	markerUnavailable = "unavailable"
)

var ErrUnavailable = errors.New("cover source unavailable")

type Store struct {
	dir     string
	fetcher adapter.RomFetcher
	rewrite func(string) string
	now     func() time.Time
	slots   chan struct{}

	maxBytes int64

	flights singleflight.Group

	baseCtx context.Context
	cancel  context.CancelFunc
	lifeMu  sync.RWMutex
	closed  bool
	wg      sync.WaitGroup

	pruneMu sync.Mutex
	sized   bool
	bytes   int64
}

var (
	_ adapter.RomCovers           = (*Store)(nil)
	_ adapter.RomCoverURLResolver = (*Store)(nil)
)

type Option func(*Store)

func WithFetcher(fetcher adapter.RomFetcher) Option {
	return func(s *Store) { s.fetcher = fetcher }
}

func WithURLRewrite(rewrite func(string) string) Option {
	return func(s *Store) { s.rewrite = rewrite }
}

func WithMaxBytes(limit int64) Option {
	return func(s *Store) { s.maxBytes = limit }
}

func WithClock(now func() time.Time) Option {
	return func(s *Store) { s.now = now }
}

func New(dir string, options ...Option) *Store {
	baseCtx, cancel := context.WithCancel(context.Background())
	s := &Store{
		dir:      dir,
		now:      time.Now,
		maxBytes: defaultMaxBytes,
		slots:    make(chan struct{}, upstreamSlots),
		baseCtx:  baseCtx,
		cancel:   cancel,
	}
	for _, option := range options {
		option(s)
	}
	return s
}

func (s *Store) Shutdown(ctx context.Context) error {
	s.lifeMu.Lock()
	if !s.closed {
		s.closed = true
		s.cancel()
	}
	s.lifeMu.Unlock()

	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Store) Cover(ctx context.Context, platformSlug, title string) (catalog.Cover, error) {
	platform, ok := catalog.PlatformBySlug(platformSlug)
	if !ok {
		return catalog.Cover{}, catalog.ErrUnknownPlatform
	}
	upstream := CoverURL(platform, title)
	if upstream == "" {
		return catalog.Cover{}, catalog.ErrCoverNotFound
	}
	if s.rewrite != nil {
		upstream = s.rewrite(upstream)
	}
	key := cacheKey(platform.Slug(), title)
	if cover, found := s.stored(key); found {
		return cover, nil
	}
	if err := s.remembered(key); err != nil {
		return catalog.Cover{}, err
	}
	return s.share(ctx, key, upstream)
}

func cacheKey(platform, title string) string {
	sum := sha256.Sum256([]byte(platform + "\x00" + title))
	return hex.EncodeToString(sum[:])
}

func (s *Store) imagePath(key string) string  { return filepath.Join(s.dir, key+".png") }
func (s *Store) markerPath(key string) string { return filepath.Join(s.dir, key+".miss") }

func (s *Store) stored(key string) (catalog.Cover, bool) {
	data, err := os.ReadFile(s.imagePath(key))
	if err != nil || !isPNG(data) {
		return catalog.Cover{}, false
	}
	now := s.now()
	_ = os.Chtimes(s.imagePath(key), now, now)
	return catalog.NewCover(data, "image/png"), true
}

func (s *Store) remembered(key string) error {
	path := s.markerPath(key)
	info, err := os.Stat(path)
	if err != nil {
		return nil
	}
	reason, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	ttl, failure := missingTTL, catalog.ErrCoverNotFound
	if strings.TrimSpace(string(reason)) == markerUnavailable {
		ttl, failure = unavailableTTL, ErrUnavailable
	}
	if s.now().Sub(info.ModTime()) >= ttl {
		_ = os.Remove(path)
		return nil
	}
	return failure
}

func (s *Store) share(ctx context.Context, key, upstream string) (catalog.Cover, error) {
	s.lifeMu.RLock()
	closed := s.closed
	s.lifeMu.RUnlock()
	if closed {
		return catalog.Cover{}, catalog.ErrShuttingDown
	}

	ch := s.flights.DoChan(key, func() (any, error) {
		s.lifeMu.RLock()
		if s.closed {
			s.lifeMu.RUnlock()
			return catalog.Cover{}, catalog.ErrShuttingDown
		}
		s.wg.Add(1)
		s.lifeMu.RUnlock()
		defer s.wg.Done()

		select {
		case s.slots <- struct{}{}:
			defer func() { <-s.slots }()
		case <-s.baseCtx.Done():
			return catalog.Cover{}, catalog.ErrShuttingDown
		}

		fetchCtx, cancel := context.WithTimeout(s.baseCtx, fetchTimeout)
		defer cancel()
		return s.download(fetchCtx, key, upstream)
	})
	select {
	case res := <-ch:
		if res.Err != nil {
			return catalog.Cover{}, res.Err
		}
		return res.Val.(catalog.Cover), nil
	case <-ctx.Done():
		return catalog.Cover{}, ctx.Err()
	}
}

func (s *Store) download(ctx context.Context, key, upstream string) (catalog.Cover, error) {
	if s.fetcher == nil {
		return catalog.Cover{}, fmt.Errorf("%w: fetcher is not configured", ErrUnavailable)
	}
	stream, err := s.fetcher.Fetch(ctx, upstream, 0, "")
	if err != nil {
		if s.baseCtx.Err() != nil {
			return catalog.Cover{}, catalog.ErrShuttingDown
		}
		var status adapter.HTTPStatusError
		if errors.As(err, &status) && status.HTTPStatusCode() == notFoundStatus {
			s.remember(key, markerMissing)
			return catalog.Cover{}, catalog.ErrCoverNotFound
		}
		s.remember(key, markerUnavailable)
		return catalog.Cover{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer func() { _ = stream.Close() }()
	data, err := io.ReadAll(io.LimitReader(stream, maxImageBytes+1))
	if err != nil {
		if s.baseCtx.Err() != nil {
			return catalog.Cover{}, catalog.ErrShuttingDown
		}
		s.remember(key, markerUnavailable)
		return catalog.Cover{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if len(data) > maxImageBytes || !isPNG(data) {
		s.remember(key, markerMissing)
		return catalog.Cover{}, catalog.ErrCoverNotFound
	}
	if s.write(s.imagePath(key), data) == nil {
		s.grew(int64(len(data)))
	}
	return catalog.NewCover(data, "image/png"), nil
}

func (s *Store) remember(key, reason string) {
	_ = s.write(s.markerPath(key), []byte(reason))
}

func (s *Store) write(path string, data []byte) error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(s.dir, ".cover-*")
	if err != nil {
		return err
	}
	name := temp.Name()
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := temp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Chmod(name, 0o644); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil && !errors.Is(err, fs.ErrExist) {
		_ = os.Remove(name)
		return err
	}
	return nil
}

func isPNG(data []byte) bool {
	return len(data) > 8 && string(data[:8]) == "\x89PNG\r\n\x1a\n"
}

func (s *Store) grew(added int64) {
	s.pruneMu.Lock()
	defer s.pruneMu.Unlock()
	if s.sized {
		s.bytes += added
	} else {
		s.sized = true
		s.bytes = 0
		for _, entry := range s.entries() {
			s.bytes += entry.size
		}
	}
	if s.maxBytes > 0 && s.bytes > s.maxBytes {
		s.prune()
	}
}

type cached struct {
	path    string
	size    int64
	modTime time.Time
	marker  bool
}

func (s *Store) entries() []cached {
	listing, err := os.ReadDir(s.dir)
	if err != nil {
		return nil
	}
	found := make([]cached, 0, len(listing))
	for _, item := range listing {
		name := item.Name()
		marker := strings.HasSuffix(name, ".miss")
		if item.IsDir() || (!marker && !strings.HasSuffix(name, ".png")) {
			continue
		}
		info, err := item.Info()
		if err != nil {
			continue
		}
		found = append(found, cached{path: filepath.Join(s.dir, name), size: info.Size(), modTime: info.ModTime(), marker: marker})
	}
	return found
}

func (s *Store) prune() {
	now := s.now()
	var total int64
	var kept []cached
	for _, entry := range s.entries() {
		if entry.marker && now.Sub(entry.modTime) >= missingTTL {
			_ = os.Remove(entry.path)
			continue
		}
		total += entry.size
		kept = append(kept, entry)
	}
	sort.Slice(kept, func(i, j int) bool { return kept[i].modTime.Before(kept[j].modTime) })
	goal := s.maxBytes * pruneTarget / 100
	for _, entry := range kept {
		if total <= goal {
			break
		}
		if os.Remove(entry.path) == nil {
			total -= entry.size
		}
	}
	s.bytes = total
}
