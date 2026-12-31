package catalog

import "errors"

var (
	ErrGameNotFound    = errors.New("game not found")
	ErrNoDownloadFile  = errors.New("game has no downloadable file")
	ErrUnknownPlatform = errors.New("unknown platform")
	ErrNoLibraryFolder = errors.New("platform has no library folder")
	ErrShuttingDown    = errors.New("shutting down")
	ErrOutsideLibrary  = errors.New("path leaves the library")
	ErrCoverNotFound   = errors.New("cover not found")
	ErrInvalidGame     = errors.New("invalid game")
)
