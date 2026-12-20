package vtcore

import (
	"github.com/akazwz/vtcore/internal/report"
	"github.com/akazwz/vtcore/internal/terminfo"
)

// DeviceAttributes are what a terminal answers to the requests for its device
// attributes: DA1 (CSI c), DA2 (CSI > c) and DA3 (CSI = c).
type DeviceAttributes struct {
	Primary   PrimaryDA
	Secondary SecondaryDA

	// Tertiary is nil to send no reply to DA3, as Ghostty's application does.
	Tertiary *TertiaryDA
}

// PrimaryDA is the reply to DA1: a conformance level (62 for a VT220) and
// features (see [DAColors]).
type PrimaryDA = report.PrimaryDA

// SecondaryDA is the reply to DA2: a device type (1 for a VT220), a firmware
// version, and a ROM cartridge (0 for emulators).
type SecondaryDA = report.SecondaryDA

// TertiaryDA is the reply to DA3 (DECRPTUI): a unit ID.
type TertiaryDA = report.TertiaryDA

// DAFeature is a feature in the reply to DA1. Other values are allowed.
type DAFeature = report.Feature

// Features in the reply to DA1.
const (
	DAColors    DAFeature = report.ANSIColor // colored text
	DAClipboard DAFeature = report.Clipboard // OSC 52
)

// DefaultAttributes are the attributes of a VT220 with colors, the default:
// CSI ? 62 ; 22 c, CSI > 1 ; 0 ; 0 c, and DA3 with unit ID 0.
func DefaultAttributes() DeviceAttributes {
	a := report.DefaultAttributes()
	return DeviceAttributes{Primary: a.Primary, Secondary: a.Secondary, Tertiary: a.Tertiary}
}

func (d DeviceAttributes) report() report.Attributes {
	return report.Attributes{Primary: d.Primary, Secondary: d.Secondary, Tertiary: d.Tertiary}
}

// Terminfo is the terminal's terminfo entry, which XTGETTCAP answers from, in
// terminfo's source format (terminfo(5)), for tic to compile. It is named
// names, the first the one TERM names ([Options.TerminfoName]) and the last
// its description: Ghostty's are "xterm-ghostty", "ghostty" and "Ghostty
// terminal emulator".
func Terminfo(names ...string) string { return terminfo.Source(names...) }
