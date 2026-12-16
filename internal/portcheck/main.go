// Command portcheck compares the ported tests with the tests in the Ghostty
// sources, so that none is lost.
//
// It needs the sources at the pinned commit, see docs/port.md:
//
//	go run ./internal/portcheck .local/ghostty
//
// Every ported test has a comment "// zig: <file>: <name>" with the file
// relative to src. Tests that are not ported are listed in
// docs/port/skipped.tsv, and the state of files in docs/port/status.tsv. It
// fails if a ported file has a test that is in neither, if a test is ported
// and skipped, or if a comment or entry names a test that does not exist.
//
// With -write it also updates docs/port/files.md.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const commit = "5d1dc626f6e6ca98cf6187042837c4c6ca1996f9"

// scope are the files and directories that are ported or looked at, relative
// to src.
var scope = []string{
	"terminal", "unicode", "simd", "lib/parse_int.zig", "os/string_encoding.zig",
	"input/key.zig", "input/key_encode.zig", "input/key_mods.zig",
	"input/function_keys.zig", "input/kitty.zig", "input/mouse.zig",
	"input/mouse_encode.zig", "input/paste.zig", "input/win32.zig", "input/keycodes.zig",
	"font/opentype/glyf.zig", "font/Glyph.zig",
}

type id struct{ file, test string }

type source struct {
	name  string
	code  int // lines that are not blank, comments, or tests
	tests []string
	deps  []string
}

type status struct{ state, target, note string }

func main() {
	write := flag.Bool("write", false, "update docs/port/files.md")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: portcheck [-write] <ghostty directory>")
		os.Exit(2)
	}
	if err := run(flag.Arg(0), *write); err != nil {
		fmt.Fprintln(os.Stderr, "portcheck:", err)
		os.Exit(1)
	}
}

func run(dir string, write bool) error {
	head, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		return fmt.Errorf("reading the commit of %s: %w", dir, err)
	}
	if got := strings.TrimSpace(string(head)); got != commit {
		return fmt.Errorf("%s is at %s, want %s", dir, got, commit)
	}

	sources, err := readSources(filepath.Join(dir, "src"))
	if err != nil {
		return err
	}
	ported, err := readPorted(".")
	if err != nil {
		return err
	}
	skipped := map[id]bool{}
	statuses := map[string]status{}
	if err := readTSV("docs/port/skipped.tsv", 3, func(f []string) error {
		if skipped[id{f[0], f[1]}] {
			return fmt.Errorf("%s: %s is listed twice", f[0], f[1])
		}
		skipped[id{f[0], f[1]}] = true
		return nil
	}); err != nil {
		return err
	}
	if err := readTSV("docs/port/status.tsv", 4, func(f []string) error {
		if f[1] != "ported" && f[1] != "excluded" {
			return fmt.Errorf("%s: unknown state %s", f[0], f[1])
		}
		statuses[f[0]] = status{f[1], f[2], f[3]}
		return nil
	}); err != nil {
		return err
	}

	known := map[id]bool{}
	byName := map[string]bool{}
	var problems []string
	bad := func(format string, args ...any) {
		problems = append(problems, fmt.Sprintf(format, args...))
	}
	type counts struct{ files, tests, ported, skipped int }
	total := map[string]*counts{"ported": {}, "excluded": {}, "pending": {}}
	for _, s := range sources {
		byName[s.name] = true
		st := stateOf(statuses, s.name)
		c := total[st.state]
		c.files++
		for _, name := range s.tests {
			t := id{s.name, name}
			known[t] = true
			c.tests++
			switch {
			case ported[t] > 0 && skipped[t]:
				bad("ported and skipped: %s: %s", t.file, t.test)
			case ported[t] > 0:
				c.ported++
				if st.state != "ported" {
					bad("test of a file that is not ported: %s: %s", t.file, t.test)
				}
			case skipped[t]:
				c.skipped++
			case st.state == "ported":
				bad("missing: %s: %s", t.file, t.test)
			}
		}
	}
	for _, t := range slices.SortedFunc(maps.Keys(ported), compareID) {
		if !known[t] {
			bad("no such test: %s: %s", t.file, t.test)
		}
		if ported[t] > 1 {
			bad("ported %d times: %s: %s", ported[t], t.file, t.test)
		}
	}
	for _, t := range slices.SortedFunc(maps.Keys(skipped), compareID) {
		if !known[t] {
			bad("no such skipped test: %s: %s", t.file, t.test)
		}
	}
	for _, f := range slices.Sorted(maps.Keys(statuses)) {
		if !byName[f] && !strings.HasSuffix(f, "/") {
			bad("no such file: %s", f)
		}
	}

	for _, state := range []string{"ported", "pending", "excluded"} {
		c := total[state]
		fmt.Printf("%-8s %3d files, %4d tests: %4d ported, %3d skipped, %4d left\n",
			state, c.files, c.tests, c.ported, c.skipped, c.tests-c.ported-c.skipped)
	}

	if write {
		if err := writeFiles(sources, statuses, ported); err != nil {
			return err
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("%d problems:\n%s", len(problems), strings.Join(problems, "\n"))
	}
	return nil
}

func compareID(a, b id) int {
	if c := strings.Compare(a.file, b.file); c != 0 {
		return c
	}
	return strings.Compare(a.test, b.test)
}

// stateOf finds the state of a file, or of a directory ending with a slash
// that contains it.
func stateOf(statuses map[string]status, file string) status {
	if st, ok := statuses[file]; ok {
		return st
	}
	for d := path.Dir(file); d != "."; d = path.Dir(d) {
		if st, ok := statuses[d+"/"]; ok {
			return st
		}
	}
	return status{state: "pending"}
}

var (
	testLine   = regexp.MustCompile(`^(\s*)test\b\s*("(?:[^"\\]|\\.)*"|[A-Za-z_]\w*)?\s*\{\s*(\})?$`)
	importCall = regexp.MustCompile(`@import\("([^"]+\.zig)"\)`)
	zigComment = regexp.MustCompile(`^// zig: (\S+): (.+)$`)
)

func readSources(src string) ([]source, error) {
	var sources []source
	for _, s := range scope {
		err := filepath.WalkDir(filepath.Join(src, s), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || filepath.Ext(p) != ".zig" {
				return err
			}
			rel, err := filepath.Rel(src, p)
			if err != nil {
				return err
			}
			f, err := readSource(p, filepath.ToSlash(rel))
			sources = append(sources, f)
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return sources, nil
}

func readSource(p, name string) (source, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return source{}, err
	}
	s := source{name: name}
	deps := map[string]bool{}
	anonymous := 0
	end := ""
	for line := range strings.Lines(string(b)) {
		line = strings.TrimRight(line, "\r\n")
		if end != "" {
			if line == end {
				end = ""
			}
			continue
		}
		if m := testLine.FindStringSubmatch(line); m != nil {
			test := strings.TrimSuffix(strings.TrimPrefix(m[2], `"`), `"`)
			if m[2] == "" {
				anonymous++
				test = fmt.Sprintf("(anonymous %d)", anonymous)
			}
			s.tests = append(s.tests, test)
			if m[3] == "" {
				end = m[1] + "}"
			}
			continue
		}
		if t := strings.TrimSpace(line); t == "" || strings.HasPrefix(t, "//") {
			continue
		}
		s.code++
		for _, m := range importCall.FindAllStringSubmatch(line, -1) {
			deps[path.Join(path.Dir(name), m[1])] = true
		}
	}
	s.deps = slices.Sorted(maps.Keys(deps))
	return s, nil
}

func readPorted(root string) (map[id]int, error) {
	ported := map[id]int{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && p != "." && strings.HasPrefix(d.Name(), ".") {
			return filepath.SkipDir
		}
		if !strings.HasSuffix(p, "_test.go") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for line := range strings.Lines(string(b)) {
			if m := zigComment.FindStringSubmatch(strings.TrimRight(line, "\r\n")); m != nil {
				ported[id{m[1], m[2]}]++
			}
		}
		return nil
	})
	return ported, err
}

// readTSV calls f for each line that is not blank or a comment.
func readTSV(name string, fields int, f func([]string) error) error {
	file, err := os.Open(name)
	if err != nil {
		return err
	}
	defer file.Close()
	sc := bufio.NewScanner(file)
	for n := 1; sc.Scan(); n++ {
		if sc.Text() == "" || strings.HasPrefix(sc.Text(), "#") {
			continue
		}
		parts := strings.Split(sc.Text(), "\t")
		if len(parts) != fields {
			return fmt.Errorf("%s:%d: %d fields, want %d", name, n, len(parts), fields)
		}
		if err := f(parts); err != nil {
			return fmt.Errorf("%s:%d: %w", name, n, err)
		}
	}
	return sc.Err()
}

var stateNames = map[string]string{"ported": "已移植", "excluded": "不移植", "pending": "未开始"}

func writeFiles(sources []source, statuses map[string]status, ported map[id]int) error {
	var b strings.Builder
	b.WriteString("# 逐文件清单\n\n由 `go run ./internal/portcheck -write .local/ghostty` 生成，不要手改。")
	b.WriteString("代码行不含空行、注释和测试；依赖是它直接 import 的范围内文件。\n\n")
	b.WriteString("| 来源文件 | 代码行 | 测试 | 已移植测试 | 状态 | Go 目标 | 说明 | 依赖 |\n")
	b.WriteString("| --- | ---: | ---: | ---: | --- | --- | --- | --- |\n")
	inScope := map[string]bool{}
	for _, s := range sources {
		inScope[s.name] = true
	}
	for _, s := range sources {
		st := stateOf(statuses, s.name)
		n := 0
		for _, t := range s.tests {
			if ported[id{s.name, t}] > 0 {
				n++
			}
		}
		var deps []string
		for _, d := range s.deps {
			if inScope[d] {
				deps = append(deps, strings.TrimSuffix(d, ".zig"))
			}
		}
		fmt.Fprintf(&b, "| %s | %d | %d | %d | %s | %s | %s | %s |\n",
			s.name, s.code, len(s.tests), n, stateNames[st.state], st.target, st.note,
			strings.Join(deps, ", "))
	}
	return os.WriteFile("docs/port/files.md", []byte(b.String()), 0o644)
}
