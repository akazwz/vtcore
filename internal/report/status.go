// Ported from Ghostty src/terminal/device_status.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package report

import "fmt"

// ColorScheme is the color scheme, the reply to CSI ? 996 n.
type ColorScheme uint8

// Color schemes.
const (
	Light ColorScheme = iota
	Dark
)

// Append appends the report.
func (c ColorScheme) Append(b []byte) []byte {
	if c == Dark {
		return append(b, "\x1b[?997;1n"...)
	}
	return append(b, "\x1b[?997;2n"...)
}

// Visibility is the reply to CSI ? 998 n, and is sent on changes in mode 2033.
type Visibility uint8

// Visibilities.
const (
	PotentiallyVisible Visibility = iota
	NotVisible
)

// Append appends the report.
func (v Visibility) Append(b []byte) []byte {
	if v == PotentiallyVisible {
		return append(b, "\x1b[?999;1n"...)
	}
	return append(b, "\x1b[?999;2n"...)
}

// StatusRequest is a device status request. The ones for hardware and features
// that the terminal does not have always get the same reply.
type StatusRequest uint8

// Requests.
const (
	OperatingStatus        StatusRequest = iota // CSI 5 n
	CursorPosition                              // CSI 6 n
	CursorPositionExtended                      // CSI ? 6 n, with a page number
	ColorSchemeStatus                           // CSI ? 996 n
	VisibilityStatus                            // CSI ? 998 n
	PrinterStatus                               // CSI ? 15 n
	UDKStatus                                   // CSI ? 25 n, the user-defined keys
	KeyboardStatus                              // CSI ? 26 n
	LocatorStatus                               // CSI ? 55 n
	LocatorType                                 // CSI ? 56 n
	MacroSpace                                  // CSI ? 62 n, DECMSR
	MemoryChecksum                              // CSI ? 63 ; Pid n, DECCKSR
	DataIntegrity                               // CSI ? 75 n
	MultipleSessions                            // CSI ? 85 n
)

// FixedReport returns the reply to a request that always gets the same one, or
// "".
func (r StatusRequest) FixedReport() string {
	switch r {
	case OperatingStatus:
		return "\x1b[0n"
	case PrinterStatus: // none
		return "\x1b[?13n"
	case UDKStatus: // locked, they can not be set
		return "\x1b[?21n"
	case LocatorStatus: // none
		return "\x1b[?50n"
	case LocatorType: // unknown
		return "\x1b[?57;0n"
	case MacroSpace: // none
		return "\x1b[0*{"
	case DataIntegrity: // no errors
		return "\x1b[?70n"
	case MultipleSessions: // not configured
		return "\x1b[?83n"
	}
	return ""
}

// AppendKeyboard appends the reply to CSI ? 26 n. It has one more parameter from
// each of the levels 3 and 4 on. The language is unknown, the keyboard is ready,
// and its type is the LK201, as in xterm.
func AppendKeyboard(b []byte, level ConformanceLevel) []byte {
	b = append(b, "\x1b[?27;0"...)
	if level >= Level3 {
		b = append(b, ";0"...)
	}
	if level >= Level4 {
		b = append(b, ";0"...)
	}
	return append(b, 'n')
}

// AppendMemoryChecksum appends the reply to CSI ? 63 ; Pid n, the checksum of the
// memory for macros. There is none, so it is 0.
func AppendMemoryChecksum(b []byte, id uint16) []byte {
	return fmt.Appendf(b, "\x1bP%d!~0000\x1b\\", id)
}

// ParseStatusRequest returns the request with a parameter.
func ParseStatusRequest(v uint16, question bool) (_ StatusRequest, ok bool) {
	if !question {
		switch v {
		case 5:
			return OperatingStatus, true
		case 6:
			return CursorPosition, true
		}
		return 0, false
	}
	switch v {
	case 6:
		return CursorPositionExtended, true
	case 15:
		return PrinterStatus, true
	case 25:
		return UDKStatus, true
	case 26:
		return KeyboardStatus, true
	case 55:
		return LocatorStatus, true
	case 56:
		return LocatorType, true
	case 62:
		return MacroSpace, true
	case 63:
		return MemoryChecksum, true
	case 75:
		return DataIntegrity, true
	case 85:
		return MultipleSessions, true
	case 996:
		return ColorSchemeStatus, true
	case 998:
		return VisibilityStatus, true
	}
	return 0, false
}
