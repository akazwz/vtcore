// Ported from Ghostty src/terminal/kitty/clipboard_write.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package clipboard

import (
	"errors"
	"slices"

	"github.com/akazwz/vtcore/internal/base64"
	"github.com/akazwz/vtcore/internal/clipboard"
)

// MaxWriteSize is the default limit of data of a transaction.
const MaxWriteSize = 64 * 1024 * 1024

// Limits of a transaction.
const (
	maxWriteMIMEs   = 64
	maxWriteAliases = 64
)

// ErrTooLarge means that a transaction has too much data.
var ErrTooLarge = errors.New("clipboard: too much data")

// Transaction is a write of a program. It gets data and aliases until it is
// committed.
type Transaction struct {
	Location clipboard.Location
	ID       string
	Password string
	Name     string

	spool   []byte
	entries []entry
	aliases []alias
	maxSize int

	// current is the index of the entry that gets data, or -1. Its payloads
	// are one stream.
	current int
	decoder base64.Decoder
}

type entry struct {
	mime       string
	start, len int
}

type alias struct{ alias, target string }

// NewTransaction starts a transaction with the metadata of the first packet.
func NewTransaction(m Metadata, maxSize int) *Transaction {
	return &Transaction{
		Location: m.Location,
		ID:       m.ID,
		Password: m.Password,
		Name:     m.Name,
		maxSize:  maxSize,
		current:  -1,
	}
}

// Data adds data of a type. If there is an error the transaction has failed.
func (t *Transaction) Data(mime, payload string) error {
	if mime == "" {
		panic("clipboard: data without a type")
	}
	if t.current < 0 || t.entries[t.current].mime != mime {
		if err := t.finish(); err != nil {
			return err
		}
		i := slices.IndexFunc(t.entries, func(e entry) bool { return e.mime == mime })
		switch {
		case i >= 0:
			// The new data replaces the old one.
			t.entries[i].start, t.entries[i].len = len(t.spool), 0
		case len(t.entries) >= maxWriteMIMEs:
			return nil // ignored
		default:
			i = len(t.entries)
			t.entries = append(t.entries, entry{mime: mime, start: len(t.spool)})
		}
		t.current = i
	}

	// The limit is for all data, also if it is replaced.
	n := len(t.spool)
	var err error
	if t.spool, err = t.decoder.Feed(t.spool, []byte(payload)); err != nil {
		return ErrInvalid
	}
	if len(t.spool) > max(t.maxSize, n) {
		return ErrTooLarge
	}
	return nil
}

// finish ends the data of the current type, which must be complete.
func (t *Transaction) finish() error {
	if t.current < 0 {
		return nil
	}
	if t.decoder.Finish() != nil {
		return ErrInvalid
	}
	e := &t.entries[t.current]
	e.len = len(t.spool) - e.start
	t.current = -1
	return nil
}

// Alias adds aliases of a type, which are in the payload. If there is an error
// the transaction has failed.
func (t *Transaction) Alias(mime, payload string) error {
	if mime == "" {
		panic("clipboard: alias without a type")
	}
	names, err := DecodeMIMEs(payload)
	if err != nil {
		return err
	}
	for _, name := range names {
		if len(name) > maxMIMELen {
			continue
		}
		if i := slices.IndexFunc(t.aliases, func(a alias) bool { return a.alias == name }); i >= 0 {
			t.aliases[i].target = mime
			continue
		}
		if len(t.aliases) >= maxWriteAliases {
			return nil
		}
		t.aliases = append(t.aliases, alias{name, mime})
	}
	return nil
}

// Commit ends the transaction and returns its data. Aliases are used in their
// order, so that one of another one is possible. Those without data are dropped.
func (t *Transaction) Commit() ([]clipboard.Content, error) {
	if err := t.finish(); err != nil {
		return nil, err
	}
	list := make([]clipboard.Content, 0, len(t.entries)+len(t.aliases))
	find := func(mime string) int {
		return slices.IndexFunc(list, func(c clipboard.Content) bool { return c.MIME == mime })
	}
	for _, e := range t.entries {
		list = append(list, clipboard.Content{MIME: e.mime, Data: t.spool[e.start : e.start+e.len : e.start+e.len]})
	}
	for _, a := range t.aliases {
		i := find(a.target)
		if i < 0 {
			continue
		}
		data := list[i].Data
		if i = find(a.alias); i >= 0 {
			list[i].Data = data
		} else {
			list = append(list, clipboard.Content{MIME: a.alias, Data: data})
		}
	}
	return list, nil
}
