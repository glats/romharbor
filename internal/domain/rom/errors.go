package rom

import (
	"errors"
	"fmt"
)

var (
	ErrGameNotFound          = errors.New("game not found")
	ErrNoDownloadFile        = errors.New("game has no file")
	ErrUnknownPlatform       = errors.New("unknown platform")
	ErrNoLibraryFolder       = errors.New("platform has no library folder")
	ErrShuttingDown          = errors.New("catalog is shutting down")
	ErrJobNotFound           = errors.New("job not found")
	ErrNotRetryable          = errors.New("retrying cannot fix this failure")
	ErrOutsideLibrary        = errors.New("the path leaves the library")
	ErrCoverNotFound         = errors.New("cover not found")
	ErrBundleUnavailable     = errors.New("a portable playlist bundle is not available")
	ErrInvalidGame           = errors.New("invalid game")
	ErrInvalidJob            = errors.New("invalid job")
	ErrInvalidInstallRequest = errors.New("invalid install request")
)

// permanent marks a failure a retry cannot fix.
func permanent(err error) error {
	return fmt.Errorf("%w: %w", err, ErrNotRetryable)
}
