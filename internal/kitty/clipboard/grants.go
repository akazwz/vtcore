// Ported from Ghostty src/terminal/kitty/clipboard_grants.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package clipboard

import (
	"crypto/rand"
	"slices"
)

// maxGrants is the limit of grants. The oldest one is removed for another.
const maxGrants = 32

// Grants are passwords of requests for which the user does not have to be asked.
type Grants struct{ entries []grant }

type grant struct {
	password    string
	read, write bool
	oneTime     bool
}

// Direction is what is granted.
type Direction uint8

// Directions.
const (
	DirectionRead Direction = iota
	DirectionWrite
)

func (g *Grants) index(password string) int {
	return slices.IndexFunc(g.entries, func(e grant) bool { return e.password == password })
}

// Grant adds a direction to a password. One that is used once can become one
// that is not, but not the other way around.
func (g *Grants) Grant(password string, d Direction, oneTime bool) {
	if password == "" || len(password) > maxPasswordLen {
		return
	}
	i := g.index(password)
	if i >= 0 {
		g.entries[i].oneTime = g.entries[i].oneTime && oneTime
	} else {
		if len(g.entries) >= maxGrants {
			g.entries = slices.Delete(g.entries, 0, 1)
		}
		i = len(g.entries)
		g.entries = append(g.entries, grant{password: password, oneTime: oneTime})
	}
	if d == DirectionRead {
		g.entries[i].read = true
	} else {
		g.entries[i].write = true
	}
}

// Use reports whether a direction is granted. Like in Kitty, a password that is
// used once is then gone also for the other direction.
func (g *Grants) Use(password string, d Direction) bool {
	if password == "" {
		return false
	}
	i := g.index(password)
	if i < 0 {
		return false
	}
	e := g.entries[i]
	if e.oneTime {
		// The last one takes its place.
		last := len(g.entries) - 1
		g.entries[i] = g.entries[last]
		g.entries = slices.Delete(g.entries, last, last+1)
	}
	if d == DirectionRead {
		return e.read
	}
	return e.write
}

// Reset removes all grants.
func (g *Grants) Reset() { g.entries = nil }

const (
	passwordLen = 22

	// passwordAlphabet is the one of Kitty, without characters that look the
	// same.
	passwordAlphabet = "23456789abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ"
)

// GeneratePassword returns a password for a paste. It is a secret.
func GeneratePassword() string {
	var out, raw []byte
	raw = make([]byte, 2*passwordLen)
	const limit = 256 / len(passwordAlphabet) * len(passwordAlphabet)
	for len(out) < passwordLen {
		rand.Read(raw) // never fails
		for _, c := range raw {
			if int(c) < limit && len(out) < passwordLen {
				out = append(out, passwordAlphabet[int(c)%len(passwordAlphabet)])
			}
		}
	}
	return string(out)
}
