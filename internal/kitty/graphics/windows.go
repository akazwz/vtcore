// Ported from Ghostty src/terminal/kitty/windows.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package graphics

import (
	"errors"
	"strings"
)

// On Windows some paths are dangerous to open: a UNC path makes the process
// authenticate to a server, and device paths reach raw volumes and pipes, where
// opening or reading can block. These checks use only the string, so they are
// tested on all systems.

// Errors of the checks.
var (
	errUNCPath            = errors.New("graphics: UNC path")
	errDevicePath         = errors.New("graphics: device path")
	errReservedDeviceName = errors.New("graphics: reserved device name")
	errNotDriveAbsolute   = errors.New("graphics: not a path on a drive")
)

// checkWindowsPath checks a path of a program before it is opened. Local paths
// of all kinds are valid.
func checkWindowsPath(p string) error {
	if len(p) >= 2 && isWindowsSep(p[0]) && isWindowsSep(p[1]) {
		if len(p) >= 4 && (p[2] == '?' || p[2] == '.') && isWindowsSep(p[3]) {
			return errDevicePath
		}
		// What follows is the name of a server.
		return errUNCPath
	}
	if len(p) >= 4 && isWindowsSep(p[0]) && p[1:3] == "??" && isWindowsSep(p[3]) {
		return errDevicePath
	}
	for _, c := range strings.FieldsFunc(p, func(r rune) bool { return r == '\\' || r == '/' }) {
		if isReservedDeviceName(c) {
			return errReservedDeviceName
		}
	}
	return nil
}

// checkWindowsCanonicalPath checks the path of an open file, as from
// GetFinalPathNameByHandle. It must be on a local volume with a drive letter.
func checkWindowsCanonicalPath(p string) error {
	if !isDriveAbsolute(p) {
		return errNotDriveAbsolute
	}
	return checkWindowsPath(p)
}

// isDriveAbsolute reports whether a path is like C:\.
func isDriveAbsolute(p string) bool {
	return len(p) >= 3 && p[1] == ':' && p[2] == '\\' &&
		(p[0] >= 'a' && p[0] <= 'z' || p[0] >= 'A' && p[0] <= 'Z')
}

func isWindowsSep(c byte) bool { return c == '\\' || c == '/' }

// isReservedDeviceName reports whether a part of a path is a DOS device.
func isReservedDeviceName(s string) bool {
	// The name ends at an extension or stream.
	if i := strings.IndexAny(s, ".:"); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimRight(s, " ")
	if len(s) < 3 {
		return false
	}
	base, rest := asciiUpper(s[:3]), s[3:]
	if rest == "" {
		return base == "CON" || base == "PRN" || base == "AUX" || base == "NUL"
	}
	if base != "COM" && base != "LPT" {
		return false
	}
	switch rest {
	case "0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "¹", "²", "³":
		return true
	}
	return false
}

func asciiUpper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 'a' + 'A'
		}
	}
	return string(b)
}
