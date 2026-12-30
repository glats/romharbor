package rom

const (
	ReadinessComplete   = "complete"
	ReadinessIncomplete = "incomplete"
	ReadinessUnknown    = "unknown"
)

type GameReadiness struct {
	status        string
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

func WithReadinessStatus(status string) GameReadinessOption {
	return func(r *GameReadiness) { r.status = status }
}

func WithReadinessEntryPoint(entryPoint string) GameReadinessOption {
	return func(r *GameReadiness) { r.entryPoint = entryPoint }
}

func WithReadinessFiles(files []string) GameReadinessOption {
	return func(r *GameReadiness) { r.files = files }
}

func WithReadinessMissingFiles(files []string) GameReadinessOption {
	return func(r *GameReadiness) { r.missingFiles = files }
}

func WithReadinessMissingDiscs(discs []int) GameReadinessOption {
	return func(r *GameReadiness) { r.missingDiscs = discs }
}

func WithReadinessReason(reason string) GameReadinessOption {
	return func(r *GameReadiness) { r.reason = reason }
}

func WithReadinessBundleReady(ready bool) GameReadinessOption {
	return func(r *GameReadiness) { r.bundleReady = ready }
}

func WithReadinessCompatibility(compatibility []DestinationCompatibility) GameReadinessOption {
	return func(r *GameReadiness) { r.compatibility = compatibility }
}

func (r GameReadiness) Status() string         { return r.status }
func (r GameReadiness) EntryPoint() string     { return r.entryPoint }
func (r GameReadiness) Files() []string        { return r.files }
func (r GameReadiness) MissingFiles() []string { return r.missingFiles }
func (r GameReadiness) MissingDiscs() []int    { return r.missingDiscs }
func (r GameReadiness) Reason() string         { return r.reason }
func (r GameReadiness) BundleReady() bool      { return r.bundleReady }
func (r GameReadiness) Compatibility() []DestinationCompatibility {
	return r.compatibility
}

func (r GameReadiness) WithBundleReady(ready bool) GameReadiness {
	r.bundleReady = ready
	return r
}

func (r GameReadiness) WithCompatibility(compatibility []DestinationCompatibility) GameReadiness {
	r.compatibility = compatibility
	return r
}
