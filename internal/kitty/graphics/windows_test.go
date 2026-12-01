package graphics

import "testing"

func windowsPaths(t *testing.T, want error, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if err := checkWindowsPath(p); err != want {
			t.Errorf("%q: got %v, want %v", p, err, want)
		}
	}
}

// zig: terminal/kitty/windows.zig: checkPath rejects UNC paths
func TestWindowsUNC(t *testing.T) {
	windowsPaths(t, errUNCPath,
		"\\\\server\\share\\tty-graphics-protocol-image.data",
		"//server/share/tty-graphics-protocol-image.data",
		"\\/server/share/image.data",
		"/\\server\\share\\image.data",
		"\\\\.x\\share\\image.data",
		"\\\\",
	)
}

// zig: terminal/kitty/windows.zig: checkPath rejects device and NT namespaces
func TestWindowsDevices(t *testing.T) {
	windowsPaths(t, errDevicePath,
		"\\\\?\\UNC\\server\\share\\image.data",
		"\\\\?\\C:\\Windows\\Temp\\image.data",
		"//?/C:/Windows/Temp/image.data",
		"\\\\.\\C:\\Windows\\Temp\\image.data",
		"\\\\.\\pipe\\image",
		"\\\\.\\PhysicalDrive0",
		"\\\\?\\GLOBALROOT\\Device\\HarddiskVolume1\\image.data",
		"//?/GLOBALROOT/Device/HarddiskVolume1/image.data",
		"\\??\\C:\\Windows\\Temp\\image.data",
		"\\??\\Device\\HarddiskVolume1\\image.data",
		"\\??\\UNC\\server\\share\\image.data",
		"/??/C:/image.data",
	)
}

// zig: terminal/kitty/windows.zig: checkPath accepts plain local paths
func TestWindowsLocal(t *testing.T) {
	windowsPaths(t, nil,
		"C:\\Windows\\Temp\\tty-graphics-protocol-image.data",
		"C:/Windows/Temp/tty-graphics-protocol-image.data",
		"c:\\image.data",
		"C:image.data",
		"\\Windows\\Temp\\image.data",
		"/Windows/Temp/image.data",
		"image.data",
		".zig-cache\\tmp\\image.data",
		"C:\\Device\\HarddiskVolume1\\image.data",
		"C:\\GLOBALROOT\\image.data",
		"C:\\dir\\console.png",
		"\\?\\image.data",
		"",
	)
}

// zig: terminal/kitty/windows.zig: checkPath rejects reserved device names in any component
func TestWindowsReserved(t *testing.T) {
	windowsPaths(t, errReservedDeviceName,
		"CON",
		"con",
		"CON.png",
		"CON.tar.gz",
		"CON.",
		"CON  ",
		"CON .png",
		"NUL:stream",
		"PRN",
		"AUX",
		"nul",
		"COM1",
		"COM0",
		"COM9.rgba",
		"com5",
		"LPT1",
		"LPT9",
		"lpt0.png",
		"COM\xC2\xB9",
		"LPT\xC2\xB3.png",
		"C:\\Windows\\Temp\\NUL.rgba",
		"C:\\CON\\image.data",
		"dir/aux/image.data",
		"C:/Windows/Temp/com1",
		"..\\PRN",
	)
	windowsPaths(t, nil,
		"CONSOLE",
		"CON1",
		"xCON",
		" CON",
		"COM",
		"COM10",
		"COMA",
		"COM\xC2\xB9\xC2\xB9",
		"COM\xC2\xB0",
		"LPT",
		"LPT.png",
		"conx.png",
		"C:",
		"C:\\",
		"image.data",
		"C:\\Windows\\Temp\\tty-graphics-protocol-image.data",
		"C:\\Windows\\Temp\\console.png",
		"",
	)
}

// zig: terminal/kitty/windows.zig: checkCanonicalPath requires a drive-absolute local path
func TestWindowsCanonical(t *testing.T) {
	for p, want := range map[string]error{
		"C:\\Windows\\Temp\\image.data":                                   nil,
		"c:\\image.data":                                                  nil,
		"\\\\server\\share\\image.data":                                   errNotDriveAbsolute,
		"\\\\?\\UNC\\server\\share\\image.data":                           errNotDriveAbsolute,
		"\\\\?\\Volume{383da0b0-717f-41b6-8c36-00500992b58d}\\image.data": errNotDriveAbsolute,
		"C:\\Windows\\Temp\\CON":                                          errReservedDeviceName,
	} {
		if err := checkWindowsCanonicalPath(p); err != want {
			t.Errorf("%q: got %v, want %v", p, err, want)
		}
	}
}

// zig: terminal/kitty/windows.zig: isDriveAbsolute
func TestDriveAbsolute(t *testing.T) {
	for p, want := range map[string]bool{
		"C:\\Windows\\image.data": true, "c:\\image.data": true, "Z:\\": true, "z:\\": true, "A:\\": true, "a:\\": true,
		"\\\\server\\share\\image.data": false, "C:/Windows/image.data": false, "C:image.data": false,
		"\\Windows\\image.data": false, "1:\\image.data": false, "C:": false, "": false, "[:\\": false, "@:\\": false, "{:\\": false, "`:\\": false,
	} {
		is(t, isDriveAbsolute(p), want)
	}
}

// Not from Ghostty.
func TestWindowsMore(t *testing.T) {
	windowsPaths(t, errUNCPath, `//`, `\\?`, `\\?x\`, `\\.`)
	windowsPaths(t, errDevicePath, `\\?\`, `//./`, `\??\`)
	windowsPaths(t, nil, `\?`, `\??`, `\??x`, `/?x/`, `\x??\`, `COM:`, `LPT:x`)
	windowsPaths(t, errReservedDeviceName, `\CON`, `x\COM¹`, `x\COM³`, `LPT²`, `CON:`, `com0`, `lpT9`, `Aux`)
}
