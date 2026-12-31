package rom

import "slices"

type ReadinessStatus string

const (
	ReadinessComplete   ReadinessStatus = "complete"
	ReadinessIncomplete ReadinessStatus = "incomplete"
	ReadinessUnknown    ReadinessStatus = "unknown"
)

func (s ReadinessStatus) String() string { return string(s) }

func (s ReadinessStatus) IsValid() bool {
	switch s {
	case ReadinessComplete, ReadinessIncomplete, ReadinessUnknown:
		return true
	default:
		return false
	}
}

type GameReadiness struct {
	status        ReadinessStatus
	entryPoint    string
	files         []string
	missingFiles  []string
	missingDiscs  []int
	reason        string
	bundleReady   bool
	compatibility []DestinationCompatibility
}

type GameReadinessOption func(*GameReadiness)

func NewGameReadiness(opts ...GameReadinessOption) GameReadiness {
	var r GameReadiness
	for _, opt := range opts {
		opt(&r)
	}
	return r
}

func WithReadinessStatus(status ReadinessStatus) GameReadinessOption {
	return func(r *GameReadiness) { r.status = status }
}

func WithReadinessEntryPoint(entryPoint string) GameReadinessOption {
	return func(r *GameReadiness) { r.entryPoint = entryPoint }
}

func WithReadinessFiles(files []string) GameReadinessOption {
	return func(r *GameReadiness) { r.files = slices.Clone(files) }
}

func WithReadinessMissingFiles(files []string) GameReadinessOption {
	return func(r *GameReadiness) { r.missingFiles = slices.Clone(files) }
}

func WithReadinessMissingDiscs(discs []int) GameReadinessOption {
	return func(r *GameReadiness) { r.missingDiscs = slices.Clone(discs) }
}

func WithReadinessReason(reason string) GameReadinessOption {
	return func(r *GameReadiness) { r.reason = reason }
}

func WithReadinessBundleReady(ready bool) GameReadinessOption {
	return func(r *GameReadiness) { r.bundleReady = ready }
}

func WithReadinessCompatibility(compatibility []DestinationCompatibility) GameReadinessOption {
	return func(r *GameReadiness) { r.compatibility = slices.Clone(compatibility) }
}

func (r GameReadiness) Status() ReadinessStatus { return r.status }
func (r GameReadiness) EntryPoint() string      { return r.entryPoint }
func (r GameReadiness) Files() []string         { return slices.Clone(r.files) }
func (r GameReadiness) MissingFiles() []string  { return slices.Clone(r.missingFiles) }
func (r GameReadiness) MissingDiscs() []int     { return slices.Clone(r.missingDiscs) }
func (r GameReadiness) Reason() string          { return r.reason }
func (r GameReadiness) BundleReady() bool       { return r.bundleReady }
func (r GameReadiness) Compatibility() []DestinationCompatibility {
	return slices.Clone(r.compatibility)
}

func (r GameReadiness) WithBundleReady(ready bool) GameReadiness {
	r.bundleReady = ready
	return r
}

func (r GameReadiness) WithCompatibility(compatibility []DestinationCompatibility) GameReadiness {
	r.compatibility = slices.Clone(compatibility)
	return r
}
