package install

import (
	"errors"
	"fmt"
)

var (
	ErrJobNotFound           = errors.New("job not found")
	ErrNotRetryable          = errors.New("error is not retryable")
	ErrBundleUnavailable     = errors.New("bundle source unavailable")
	ErrInvalidJob            = errors.New("invalid job")
	ErrInvalidInstallRequest = errors.New("invalid install request")
)

func permanent(err error) error {
	return fmt.Errorf("%w: %w", ErrNotRetryable, err)
}
