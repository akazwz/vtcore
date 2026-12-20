// Ported from Ghostty src/terminfo/Source.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package terminfo has the terminfo entry of the terminal: in terminfo's
// source format, and as XTGETTCAP answers from it.
package terminfo

import (
	"encoding/hex"
	"strings"
	"sync"
)

// capability is a capability of the entry.
type capability struct {
	name  string
	value string // a number in decimal, or a string as the source writes it
	kind  kind
}

// kind is the kind of a capability.
type kind uint8

const (
	boolean kind = iota
	number
	text
)

// Source returns the entry in terminfo's source format (terminfo(5)), named
// names, the first the one TERM names: the names on the first line, then a
// capability a line, in the order of the entry. tic compiles it.
func Source(names ...string) string {
	var b strings.Builder
	b.WriteString(strings.Join(names, "|"))
	b.WriteString(",\n")
	for _, c := range capabilities {
		b.WriteByte('\t')
		b.WriteString(c.name)
		switch c.kind {
		case number:
			b.WriteByte('#')
			b.WriteString(c.value)
		case text:
			b.WriteByte('=')
			b.WriteString(c.value)
		}
		b.WriteString(",\n")
	}
	return b.String()
}

// hexString encodes a string in upper case.
func hexString(s string) string { return strings.ToUpper(hex.EncodeToString([]byte(s))) }

// Reply is the reply to XTGETTCAP for a name in upper case hex and a value. An
// empty value is a boolean.
func Reply(key, value string) string {
	if value != "" {
		key += "=" + hexString(value)
	}
	return "\x1bP1+r" + key + "\x1b\\"
}

// replies are the replies by the name in upper case hex.
var replies = sync.OnceValue(func() map[string]string {
	m := make(map[string]string, len(capabilities)+2)
	m[hexString("Co")] = Reply(hexString("Co"), "256")
	m[hexString("RGB")] = Reply(hexString("RGB"), "8")
	for _, c := range capabilities {
		key := hexString(c.name)
		m[key] = Reply(key, decode(c.value))
	}
	return m
})

// decode returns a value as programs expect it. xterm sends the decoded value,
// and has none with parameters. Kitty sends those as they are in the source.
func decode(v string) string {
	if strings.Contains(v, "%") {
		return v
	}
	v = strings.ReplaceAll(v, `\E`, "\x1b")
	for i := strings.IndexByte(v, '^'); i >= 0; i = strings.IndexByte(v, '^') {
		c := v[i+1] - 64
		if v[i+1] == '?' {
			c = 0x7F
		}
		v = strings.ReplaceAll(v, v[i:i+2], string(rune(c)))
	}
	return v
}

// XTGETTCAP returns the reply for a name in upper case hex. ok is false if it is
// not known. The name of the terminal, TN, is not known here.
func XTGETTCAP(key string) (_ string, ok bool) {
	s, ok := replies()[key]
	return s, ok
}
