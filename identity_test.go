package vtcore

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A terminal that is Ghostty's application answers as it does: DA1 with
// clipboard access, DA2 with its firmware version, no DA3, and TN with the
// name of its terminfo entry.
func TestTheApplicationsIdentity(t *testing.T) {
	out := ""
	o := DefaultOptions(80, 24)
	o.Name = "ghostty 1.4.0"
	o.TerminfoName = "xterm-ghostty"
	o.Attributes = &DeviceAttributes{
		Primary:   PrimaryDA{ConformanceLevel: 62, Features: []DAFeature{DAColors, DAClipboard}},
		Secondary: SecondaryDA{DeviceType: 1, FirmwareVersion: 10},
	}
	o.Events = Events{Reply: func(b []byte) { out += string(b) }}
	tm, err := New(o)
	eq(t, err, nil)
	for _, c := range [][2]string{
		{"\x1b[>q", "\x1bP>|ghostty 1.4.0\x1b\\"},
		{"\x1b[c", "\x1b[?62;22;52c"},
		{"\x1b[>c", "\x1b[>1;10;0c"},
		{"\x1b[=c", ""},
		// TN, and Co.
		{"\x1bP+q544E;436F\x1b\\", "\x1bP1+r544E=787465726D2D67686F73747479\x1b\\\x1bP1+r436F=323536\x1b\\"},
		// The level of the keyboard's status is the level of DA1.
		{"\x1b[?26n", "\x1b[?27;0n"},
	} {
		out = ""
		write(t, tm, c[0])
		eq(t, out, c[1])
	}
}

// A snapshot does not carry what the application is: the one that restores
// it says, and the restored terminal answers as that one, with the glyph
// protocol as it chose.
func TestARestoredTerminalIsWhatItsApplicationSays(t *testing.T) {
	src := openWith(t, 80, 24, Events{})
	var snap bytes.Buffer
	eq(t, src.EncodeSnapshot(&snap), nil)
	out := ""
	o := DefaultSnapshotDecodeOptions()
	o.Name = "ghostty 1.4.0"
	o.TerminfoName = "xterm-ghostty"
	o.Attributes = &DeviceAttributes{
		Primary:   PrimaryDA{ConformanceLevel: 62, Features: []DAFeature{DAColors, DAClipboard}},
		Secondary: SecondaryDA{DeviceType: 1, FirmwareVersion: 10},
	}
	o.EnableGlyphs = true
	o.Events = Events{Reply: func(b []byte) { out += string(b) }}
	tm, err := DecodeSnapshot(&snap, o)
	eq(t, err, nil)
	for _, c := range [][2]string{
		{"\x1b[>q", "\x1bP>|ghostty 1.4.0\x1b\\"},
		{"\x1b[c", "\x1b[?62;22;52c"},
		{"\x1b[>c", "\x1b[>1;10;0c"},
		{"\x1bP+q544E\x1b\\", "\x1bP1+r544E=787465726D2D67686F73747479\x1b\\"},
	} {
		out = ""
		write(t, tm, c[0])
		eq(t, out, c[1])
	}
	out = ""
	write(t, tm, "\x1b_25a1;s\x1b\\")
	if out == "" {
		t.Error("the glyph protocol is not answered")
	}
}

// Without them, it answers as the library: DA3 with unit ID 0, and TN not at
// all.
func TestTheDefaultIdentity(t *testing.T) {
	out := ""
	tm := openWith(t, 80, 24, Events{Reply: func(b []byte) { out += string(b) }})
	for _, c := range [][2]string{
		{"\x1b[>c", "\x1b[>1;0;0c"},
		{"\x1b[=c", "\x1bP!|00000000\x1b\\"},
		{"\x1bP+q544E\x1b\\", ""},
	} {
		out = ""
		write(t, tm, c[0])
		eq(t, out, c[1])
	}
}

// The entry is what tic compiles, with every capability XTGETTCAP answers
// from.
func TestTerminfoCompiles(t *testing.T) {
	src := Terminfo("xterm-ghostty", "ghostty", "Ghostty terminal emulator")
	first, _, _ := strings.Cut(src, "\n")
	eq(t, first, "xterm-ghostty|ghostty|Ghostty terminal emulator,")
	eq(t, strings.Count(src, "\n\t"), 270)
	for _, line := range []string{"\tam,\n", "\tcolors#256,\n", "\tSmulx=\\E[4:%p1%dm,\n", "\tkbs=^?,\n"} {
		if !strings.Contains(src, line) {
			t.Errorf("no %q", line)
		}
	}
	tic, err := exec.LookPath("tic")
	if err != nil {
		t.Skip("no tic")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "ghostty.terminfo")
	eq(t, os.WriteFile(file, []byte(src), 0o600), nil)
	cmd := exec.Command(tic, "-x", "-o", dir, file)
	if b, err := cmd.CombinedOutput(); err != nil || len(b) > 0 {
		t.Fatalf("tic: %v %s", err, b)
	}
	infocmp, err := exec.LookPath("infocmp")
	if err != nil {
		return
	}
	b, err := exec.Command(infocmp, "-x", "-A", dir, "xterm-ghostty").Output()
	eq(t, err, nil)
	// Newer versions of ncurses print large numbers as hexadecimal.
	b = bytes.Replace(b, []byte("colors#0x100"), []byte("colors#256"), 1)
	for _, cap := range []string{"Smulx=", "colors#256", "Sync=", "Setulc=", "kxIN="} {
		if !strings.Contains(string(b), cap) {
			t.Errorf("infocmp: no %q in %s", cap, b)
		}
	}
}
