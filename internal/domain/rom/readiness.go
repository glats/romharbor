package rom

const (
	ReadinessComplete   = "complete"
	ReadinessIncomplete = "incomplete"
	ReadinessUnknown    = "unknown"
)

type GameReadiness struct {
	Status        string
	EntryPoint    string
	Files         []string
	MissingFiles  []string
	MissingDiscs  []int
	Reason        string
	BundleReady   bool
	Compatibility []DestinationCompatibility
}
