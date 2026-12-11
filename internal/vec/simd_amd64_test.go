//go:build goexperiment.simd

package vec

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestUpperBitsAreCleared checks that each function that uses registers of
// 256 or 512 bits clears their upper bits: nothing else notices if one does
// not, but the process gets slower.
func TestUpperBitsAreCleared(t *testing.T) {
	if testing.Short() {
		t.Skip("disassembles the test binary")
	}
	gotool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("no go command:", err)
	}
	// The binary that runs has no symbols; one is built that has them, with
	// the same environment (GOEXPERIMENT).
	bin := filepath.Join(t.TempDir(), "vec.test")
	run := func(args ...string) []byte {
		out, err := exec.Command(gotool, args...).Output()
		if err != nil {
			if e, ok := err.(*exec.ExitError); ok {
				err = fmt.Errorf("%w: %s", err, e.Stderr)
			}
			t.Fatal(args, err)
		}
		return out
	}
	run("test", "-c", "-o", bin, ".")
	out := run("tool", "objdump", "-s", `^github.com/akazwz/vtcore/internal/vec\.[A-Za-z0-9]+SIMD$`, bin)
	cleared := map[string]bool{}
	var fn string
	for line := range strings.Lines(string(out)) {
		if name, ok := strings.CutPrefix(line, "TEXT github.com/akazwz/vtcore/internal/vec."); ok {
			fn, _, _ = strings.Cut(name, "(")
			cleared[fn] = false
		} else if strings.Contains(line, "VZEROUPPER") {
			cleared[fn] = true
		}
	}
	for _, f := range []string{"low32SIMD", "commonPrefixSIMD"} {
		if c, ok := cleared[f]; !ok {
			t.Errorf("%s is not in the binary", f)
		} else if !c {
			t.Errorf("%s does not clear the upper bits", f)
		}
	}
}
