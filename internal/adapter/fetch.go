package adapter

import (
	"context"
	"io"
)

type RomFetchStream interface {
	io.ReadCloser
	IsPartial() bool
	ContentLength() int64
	RangeHeader() string
	EntityValidator() string
}

type RomFetcher interface {
	Fetch(ctx context.Context, rawURL string, offset int64, ifRange string) (RomFetchStream, error)
}
