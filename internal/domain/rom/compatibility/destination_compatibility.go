package compatibility

import (
	"path"
	"slices"
	"strings"
)

type DestinationCompatibility struct {
	destination      string
	status           string
	reason           string
	evidence         string
	gameplayVerified bool
}

func NewDestinationCompatibility(destination, status, reason, evidence string, gameplayVerified bool) DestinationCompatibility {
	return DestinationCompatibility{
		destination:      destination,
		status:           status,
		reason:           reason,
		evidence:         evidence,
		gameplayVerified: gameplayVerified,
	}
}

func (d DestinationCompatibility) Destination() string { return d.destination }
func (d DestinationCompatibility) Status() string      { return d.status }
func (d DestinationCompatibility) Reason() string      { return d.reason }
func (d DestinationCompatibility) Evidence() string    { return d.evidence }
func (d DestinationCompatibility) GameplayVerified() bool {
	return d.gameplayVerified
}

var playstationDestinations = []struct {
	id, evidence, supported, unsupported string
}{
	{
		"knulli", "https://github.com/knulli-cfw/distribution/blob/3378f497/package/batocera/emulationstation/batocera-es-system/es_systems.yml",
		".cue .img .mdf .pbp .toc .cbn .m3u .ccd .chd .iso", ".bin",
	},
	{
		"pcsx_rearmed", "https://docs.libretro.com/library/pcsx_rearmed/#extensions",
		".bin .cue .img .mdf .pbp .toc .cbn .m3u .ccd .chd .iso .exe", "",
	},
	{
		"mednafen_psx_hw", "https://docs.libretro.com/library/beetle_psx_hw/#extensions",
		".cue .toc .m3u .ccd .exe .pbp .chd", ".bin .img",
	},
}

func PlayStationCompatibility(report GameReadiness) []DestinationCompatibility {
	ext := strings.ToLower(path.Ext(report.EntryPoint()))
	destinations := make([]DestinationCompatibility, 0, len(playstationDestinations))
	for _, profile := range playstationDestinations {
		result := DestinationCompatibility{destination: profile.id, evidence: profile.evidence}
		switch {
		case report.Status() == ReadinessIncomplete:
			result.status = "requirements_missing"
			result.reason = "The installed game is missing files or discs listed in this report."
		case slices.Contains(strings.Fields(profile.unsupported), ext):
			result.status = "format_unsupported"
			result.reason = "The documented launch formats do not include this standalone entry point."
		case report.Status() == ReadinessComplete && slices.Contains(strings.Fields(profile.supported), ext):
			result.status = "format_supported"
			result.reason = "The launch format is documented. Firmware, emulator configuration, and gameplay have not been checked."
		default:
			result.status = "unknown"
			result.reason = "The installed set or its launch format could not be confirmed for this destination."
		}
		destinations = append(destinations, result)
	}
	return destinations
}
