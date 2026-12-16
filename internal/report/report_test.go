package report

import "testing"

func eq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

type appender interface{ Append([]byte) []byte }

func enc(t *testing.T, a appender, want string) {
	t.Helper()
	eq(t, string(a.Append(nil)), want)
}

// zig: terminal/device_attributes.zig: primary default
func TestPrimaryDefault(t *testing.T) {
	enc(t, DefaultAttributes().Primary, "\x1b[?62;22c")
}

// zig: terminal/device_attributes.zig: primary with clipboard
func TestPrimaryClipboard(t *testing.T) {
	enc(t, PrimaryDA{VT220, []Feature{ANSIColor, Clipboard}}, "\x1b[?62;22;52c")
}

// zig: terminal/device_attributes.zig: primary with multiple features
func TestPrimaryFeatures(t *testing.T) {
	enc(t, PrimaryDA{VT420, []Feature{Columns132, SelectiveErase, ANSIColor}}, "\x1b[?64;1;6;22c")
}

// zig: terminal/device_attributes.zig: primary no features
func TestPrimaryNoFeatures(t *testing.T) {
	enc(t, PrimaryDA{VT100, nil}, "\x1b[?1c")
}

// zig: terminal/device_attributes.zig: secondary default
func TestSecondaryDefault(t *testing.T) {
	enc(t, DefaultAttributes().Secondary, "\x1b[>1;0;0c")
}

// zig: terminal/device_attributes.zig: tertiary default
func TestTertiaryDefault(t *testing.T) {
	enc(t, DefaultAttributes().Tertiary, "\x1bP!|00000000\x1b\\")
}

// zig: terminal/device_attributes.zig: tertiary custom unit id
func TestTertiaryUnitID(t *testing.T) {
	enc(t, TertiaryDA{0xAABBCCDD}, "\x1bP!|AABBCCDD\x1b\\")
}

// zig: terminal/device_status.zig: encode color scheme report dark
func TestColorSchemeDark(t *testing.T) { enc(t, Dark, "\x1B[?997;1n") }

// zig: terminal/device_status.zig: encode color scheme report light
func TestColorSchemeLight(t *testing.T) { enc(t, Light, "\x1B[?997;2n") }

// zig: terminal/device_status.zig: encode visibility report
func TestVisibility(t *testing.T) {
	enc(t, PotentiallyVisible, "\x1B[?999;1n")
	enc(t, NotVisible, "\x1B[?999;2n")
}

// zig: terminal/focus.zig: encode focus gained
func TestFocusGained(t *testing.T) { enc(t, FocusGained, "\x1B[I") }

// zig: terminal/focus.zig: encode focus lost
func TestFocusLost(t *testing.T) { enc(t, FocusLost, "\x1B[O") }

func size(t *testing.T, s Size, style SizeStyle, want string) {
	t.Helper()
	eq(t, string(s.Append(nil, style)), want)
}

var testSize = Size{Rows: 24, Columns: 80, CellWidth: 9, CellHeight: 18}

// zig: terminal/size_report.zig: encode mode 2048
func TestSize2048(t *testing.T) { size(t, testSize, SizeMode2048, "\x1B[48;24;80;432;720t") }

// zig: terminal/size_report.zig: encode csi 14 t
func TestSize14(t *testing.T) { size(t, testSize, SizeCSI14t, "\x1b[4;432;720t") }

// zig: terminal/size_report.zig: encode csi 16 t
func TestSize16(t *testing.T) { size(t, testSize, SizeCSI16t, "\x1b[6;18;9t") }

// zig: terminal/size_report.zig: encode csi 18 t
func TestSize18(t *testing.T) { size(t, testSize, SizeCSI18t, "\x1b[8;24;80t") }

// zig: terminal/size_report.zig: encode csi 19 t
func TestSize19(t *testing.T) { size(t, testSize, SizeCSI19t, "\x1b[9;24;80t") }

// zig: terminal/size_report.zig: encode max values for all fields
func TestSizeMax(t *testing.T) {
	m := Size{65535, 65535, 1<<32 - 1, 1<<32 - 1}
	size(t, m, SizeMode2048, "\x1B[48;65535;65535;281470681677825;281470681677825t")
	size(t, m, SizeCSI14t, "\x1b[4;281470681677825;281470681677825t")
	size(t, m, SizeCSI16t, "\x1b[6;4294967295;4294967295t")
	size(t, m, SizeCSI18t, "\x1b[8;65535;65535t")
	size(t, m, SizeCSI19t, "\x1b[9;65535;65535t")
}

// zig: terminal/xt_checksum.zig: xt_checksum: encode
func TestChecksumEncode(t *testing.T) {
	eq(t, string(ChecksumRequest{ID: 65535}.Append(nil, 0xFFFF)), "\x1bP65535!~FFFF\x1b\\")
	eq(t, string(ChecksumRequest{ID: 1}.Append(nil, 0x1A)), "\x1bP1!~001A\x1b\\")
}

// zig: terminal/device_status.zig: encode keyboard report follows conformance level
func TestKeyboard(t *testing.T) {
	for level, want := range map[ConformanceLevel]string{
		VT100: "\x1b[?27;0n", VT220: "\x1b[?27;0n", VT320: "\x1b[?27;0;0n",
		VT420: "\x1b[?27;0;0;0n", VT520: "\x1b[?27;0;0;0n",
	} {
		eq(t, string(AppendKeyboard(nil, level)), want)
	}
}

// zig: terminal/device_status.zig: encode memory checksum report
func TestMemoryChecksum(t *testing.T) {
	eq(t, string(AppendMemoryChecksum(nil, 123)), "\x1bP123!~0000\x1b\\")
	eq(t, string(AppendMemoryChecksum(nil, 65535)), "\x1bP65535!~0000\x1b\\")
}
