// Ported from uucode src/components.zig at commit
// 1fb73433bba5d93366c57f23ff2e9d7939746500 and Ghostty src/build/uucode_config.zig
// at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2026 Jacob Sandlund. MIT License, see third_party/uucode/LICENSE.md.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package ucd derives codepoint properties from the Unicode Character
// Database. It embeds the data, so only the table generator and tests may
// import it.
//
// The .gz files are unmodified files of Unicode 18.0.0, the version that the
// pinned commit of Ghostty is built with. They come from
// https://www.unicode.org/Public/18.0.0/ucd/ and are covered by
// third_party/unicode/LICENSE. They are identical to the files in the uucode
// commit that Ghostty pins.
package ucd

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Version is the version of the data.
const Version = "18.0.0"

//go:embed *.gz
var files embed.FS

// sums are the SHA-256 sums of the uncompressed files.
var sums = map[string]string{
	"DerivedCoreProperties.txt":     "09c928886a178fcafd93c29e4bd59073a058e5a100b716d425cb563ab50f68c9",
	"DerivedEastAsianWidth.txt":     "f4c7bc4537a71e12452f6347ecbbc71c31cba21b5190c92be1ae296b0ef32b09",
	"emoji-data.txt":                "80d00f8e616a0ef27fd6b8de3b758c06383b5d917e2977709578e68baf733bf1",
	"emoji-variation-sequences.txt": "ff1707564aa1f1b2fcf4ec92d609d4cb26940bc0d4dcf07f5328ad6879e84da3",
	"GraphemeBreakProperty.txt":     "0839dcb79e4ac639ecd538b1abf7c9d22e3f9dd265b7e182d33627aa4d75b45a",
	"GraphemeBreakTest.txt":         "b0cf047ee94485bbdc846de2b902f5f8a815f6b674f9d04223cddadd91c9df31",
	"UnicodeData.txt":               "0736451de439ae7baf1425136617da495e09ee5afbe6e394374db7009ea08950",
}

// NumCodepoints is the number of Unicode codepoints.
const NumCodepoints = 0x110000

// GraphemeBreak is uucode's GraphemeBreakNoControl: the grapheme cluster break
// property split by what the rules for emoji and Indic conjuncts need, without
// control characters.
type GraphemeBreak uint8

// Values of GraphemeBreak.
const (
	Other GraphemeBreak = iota
	Prepend
	RegionalIndicator
	SpacingMark
	L
	V
	T
	LV
	LVT
	ZWJ
	ZWNJ
	ExtendedPictographic
	EmojiModifierBase
	EmojiModifier
	IndicExtend
	IndicLinkerExtend
	IndicLinkerOther
	IndicConsonant
	NumGraphemeBreaks
)

// Properties are the properties the terminal needs.
type Properties struct {
	Width               uint8
	WidthZeroInGrapheme bool
	GraphemeBreak       GraphemeBreak
	EmojiVSBase         bool
}

// Derive returns the properties of all codepoints.
func Derive() ([]Properties, error) {
	category, err := generalCategories()
	if err != nil {
		return nil, err
	}

	ignorable := make([]bool, NumCodepoints)
	conjunct := make([]string, NumCodepoints)
	if err := ranges("DerivedCoreProperties.txt", func(first, last int, f []string) error {
		for cp := first; cp <= last; cp++ {
			switch f[0] {
			case "Default_Ignorable_Code_Point":
				ignorable[cp] = true
			case "InCB":
				conjunct[cp] = f[1]
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}

	wide, err := wideCodepoints()
	if err != nil {
		return nil, err
	}

	original := make([]string, NumCodepoints)
	if err := ranges("GraphemeBreakProperty.txt", func(first, last int, f []string) error {
		for cp := first; cp <= last; cp++ {
			original[cp] = f[0]
		}
		return nil
	}); err != nil {
		return nil, err
	}

	modifier := make([]bool, NumCodepoints)
	modifierBase := make([]bool, NumCodepoints)
	component := make([]bool, NumCodepoints)
	pictographic := make([]bool, NumCodepoints)
	if err := ranges("emoji-data.txt", func(first, last int, f []string) error {
		for cp := first; cp <= last; cp++ {
			switch f[0] {
			case "Emoji_Modifier":
				modifier[cp] = true
			case "Emoji_Modifier_Base":
				modifierBase[cp] = true
			case "Emoji_Component":
				component[cp] = true
			case "Extended_Pictographic":
				pictographic[cp] = true
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}

	vsBase, err := emojiVSBases()
	if err != nil {
		return nil, err
	}

	props := make([]Properties, NumCodepoints)
	for cp := range props {
		gb, ok := graphemeBreak(cp, original[cp], conjunct[cp],
			modifier[cp], modifierBase[cp], component[cp], pictographic[cp])
		if !ok {
			return nil, fmt.Errorf("U+%04X: unexpected combination of properties", cp)
		}

		// wcwidth_standalone and wcwidth_zero_in_grapheme of uucode.
		gc := category[cp]
		var width uint8
		switch {
		case gc == "Cc", gc == "Cs", gc == "Zl", gc == "Zp":
			width = 0
		case cp == 0x00AD:
			width = 1
		case ignorable[cp]:
			width = 0
		case cp == 0x2E3A:
			width = 2
		case cp == 0x2E3B:
			width = 3
		case wide[cp]:
			width = 2
		case gb == RegionalIndicator:
			width = 2
		default:
			width = 1
		}
		zero := width == 0 || modifier[cp] || gc == "Mn" || gc == "Me" ||
			gb == V || gb == T || gb == Prepend
		if cp == 0x20E3 {
			width = 2
		}

		p := &props[cp]
		p.GraphemeBreak = gb
		p.EmojiVSBase = vsBase[cp]

		// The terminal has a single width per codepoint. Emoji modifiers are
		// shown as color patches in isolation, and prepend codepoints would
		// disappear if their width was 0.
		if zero && !modifier[cp] && gb != Prepend {
			p.Width = 0
		} else {
			p.Width = min(2, width)
		}

		// uucode marks the skin tone modifiers as zero width inside a cluster
		// because its own width function handles them separately. Ours does
		// not, a modifier widens the cluster as VS16 does.
		p.WidthZeroInGrapheme = zero && gb != EmojiModifier
	}
	return props, nil
}

// graphemeBreak reports false for combinations that the derivation does not
// expect, which a new version of Unicode might introduce.
func graphemeBreak(cp int, original, conjunct string, modifier, modifierBase, component, pictographic bool) (GraphemeBreak, bool) {
	switch {
	case modifier:
		return EmojiModifier, original == "Extend" && !pictographic && component
	case modifierBase:
		return EmojiModifierBase, original == "" && pictographic
	case pictographic:
		return ExtendedPictographic, original == ""
	}
	switch conjunct {
	case "Extend":
		if cp == 0x200D {
			return ZWJ, original == "ZWJ"
		}
		return IndicExtend, original == "Extend"
	case "Linker":
		if original == "Extend" {
			return IndicLinkerExtend, true
		}
		return IndicLinkerOther, original == ""
	case "Consonant":
		return IndicConsonant, original == ""
	case "":
	default:
		return 0, false
	}
	switch original {
	case "", "Control", "CR", "LF":
		return Other, true
	case "Extend":
		return ZWNJ, cp == 0x200C
	case "Prepend":
		return Prepend, true
	case "Regional_Indicator":
		return RegionalIndicator, true
	case "SpacingMark":
		return SpacingMark, true
	case "L":
		return L, true
	case "V":
		return V, true
	case "T":
		return T, true
	case "LV":
		return LV, true
	case "LVT":
		return LVT, true
	case "ZWJ":
		return ZWJ, true
	}
	return 0, false
}

func generalCategories() ([]string, error) {
	category := make([]string, NumCodepoints)
	first := -1
	err := lines("UnicodeData.txt", func(line string) error {
		f := strings.Split(line, ";")
		if len(f) < 3 {
			return fmt.Errorf("malformed line %q", line)
		}
		cp, err := codepoint(f[0])
		if err != nil {
			return err
		}
		if strings.HasSuffix(f[1], ", First>") {
			first = cp
			return nil
		}
		from := cp
		if first >= 0 {
			if !strings.HasSuffix(f[1], ", Last>") {
				return fmt.Errorf("range is not closed by %q", line)
			}
			from, first = first, -1
		}
		for c := from; c <= cp; c++ {
			category[c] = f[2]
		}
		return nil
	})
	return category, err
}

func wideCodepoints() ([]bool, error) {
	const name = "DerivedEastAsianWidth.txt"
	wide := make([]bool, NumCodepoints)
	set := func(first, last int, w bool) {
		for cp := first; cp <= last; cp++ {
			wide[cp] = w
		}
	}
	err := lines(name, func(line string) error {
		missing, ok := strings.CutPrefix(line, "# @missing:")
		if !ok {
			return nil
		}
		f := strings.Split(missing, ";")
		if len(f) != 2 {
			return fmt.Errorf("malformed line %q", line)
		}
		first, last, err := codepointRange(strings.TrimSpace(f[0]))
		if err != nil {
			return err
		}
		switch v := strings.TrimSpace(f[1]); v {
		case "Neutral":
		case "Wide":
			set(first, last, true)
		default:
			return fmt.Errorf("unknown default width %q", v)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return wide, ranges(name, func(first, last int, f []string) error {
		set(first, last, f[0] == "W" || f[0] == "F")
		return nil
	})
}

func emojiVSBases() ([]bool, error) {
	base := make([]bool, NumCodepoints)
	err := lines("emoji-variation-sequences.txt", func(line string) error {
		data := strings.Fields(trim(line))
		if len(data) == 0 {
			return nil
		}
		if len(data) < 2 {
			return fmt.Errorf("malformed line %q", line)
		}
		cp, err := codepoint(data[0])
		if err != nil {
			return err
		}
		switch data[1] {
		case "FE0E":
			base[cp] = true
		case "FE0F":
			if !base[cp] {
				return fmt.Errorf("no text style for %q", line)
			}
		default:
			return fmt.Errorf("unknown variation selector in %q", line)
		}
		return nil
	})
	return base, err
}

// GraphemeBreakTest returns the lines of GraphemeBreakTest.txt without
// comments, by line number.
func GraphemeBreakTest() (map[int]string, error) {
	tests := map[int]string{}
	n := 0
	err := lines("GraphemeBreakTest.txt", func(line string) error {
		n++
		if line = trim(line); line != "" {
			tests[n] = line
		}
		return nil
	})
	return tests, err
}

// ranges calls f with the codepoints and the other fields of every data line.
func ranges(name string, f func(first, last int, fields []string) error) error {
	return lines(name, func(line string) error {
		line = trim(line)
		if line == "" {
			return nil
		}
		fields := strings.Split(line, ";")
		if len(fields) < 2 {
			return fmt.Errorf("malformed line %q", line)
		}
		for i := range fields {
			fields[i] = strings.TrimSpace(fields[i])
		}
		first, last, err := codepointRange(fields[0])
		if err != nil {
			return err
		}
		return f(first, last, fields[1:])
	})
}

func lines(name string, f func(string) error) error {
	b, err := read(name)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for n := 1; sc.Scan(); n++ {
		if err := f(sc.Text()); err != nil {
			return fmt.Errorf("%s:%d: %w", name, n, err)
		}
	}
	return sc.Err()
}

func read(name string) ([]byte, error) {
	f, err := files.Open(name + ".gz")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	b, err := io.ReadAll(z)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(b)
	if got := hex.EncodeToString(sum[:]); got != sums[name] {
		return nil, fmt.Errorf("SHA-256 is %s, want %s", got, sums[name])
	}
	return b, nil
}

func trim(line string) string {
	line, _, _ = strings.Cut(line, "#")
	return strings.TrimSpace(line)
}

func codepointRange(s string) (first, last int, err error) {
	a, b, ok := strings.Cut(s, "..")
	if first, err = codepoint(a); err != nil {
		return 0, 0, err
	}
	if !ok {
		return first, first, nil
	}
	last, err = codepoint(b)
	return first, last, err
}

func codepoint(s string) (int, error) {
	n, err := strconv.ParseUint(s, 16, 32)
	if err == nil && n >= NumCodepoints {
		err = fmt.Errorf("codepoint %s is out of range", s)
	}
	return int(n), err
}
