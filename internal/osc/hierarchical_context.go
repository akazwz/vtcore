// Ported from Ghostty src/terminal/osc/parsers/hierarchical_context.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"slices"
	"strings"

	"github.com/akazwz/vtcore/internal/num"
)

// maxContextIDLen is the longest context identifier.
const maxContextIDLen = 64

// HierarchicalContext signals a context change (OSC 3008). See
// https://uapi-group.org/specifications/specs/osc_context/.
//
// The methods read metadata fields, and return ok false if a field is unset or
// invalid.
type HierarchicalContext struct {
	Action ContextAction

	// ID is 1 to 64 printable ASCII characters.
	ID string

	// Metadata are the unparsed fields.
	Metadata string
}

func (HierarchicalContext) isCommand() {}

// ContextAction is the action of a [HierarchicalContext].
type ContextAction uint8

const (
	// ContextStart initiates, updates, or returns to a context.
	ContextStart ContextAction = iota
	// ContextEnd terminates a context.
	ContextEnd
)

// ContextType is the type of a context.
type ContextType uint8

// The context types.
const (
	ContextBoot ContextType = iota
	ContextContainer
	ContextVM
	ContextElevate
	ContextChpriv
	ContextSubcontext
	ContextRemote
	ContextShell
	ContextCommand
	ContextApp
	ContextService
	ContextSession
)

var contextTypes = []string{
	"boot", "container", "vm", "elevate", "chpriv", "subcontext", "remote",
	"shell", "command", "app", "service", "session",
}

// ParseContextType parses a context type.
func ParseContextType(s string) (ContextType, bool) {
	i := slices.Index(contextTypes, s)
	return ContextType(max(i, 0)), i >= 0
}

// ExitStatus is how a context ended.
type ExitStatus uint8

// The exit statuses.
const (
	ExitSuccess ExitStatus = iota
	ExitFailure
	ExitCrash
	ExitInterrupt
)

var exitStatuses = []string{"success", "failure", "crash", "interrupt"}

// ParseExitStatus parses an exit status.
func ParseExitStatus(s string) (ExitStatus, bool) {
	i := slices.Index(exitStatuses, s)
	return ExitStatus(max(i, 0)), i >= 0
}

// field returns the first value of a key.
func (c HierarchicalContext) field(key string) (string, bool) {
	for full := range strings.SplitSeq(c.Metadata, ";") {
		if k, v, ok := strings.Cut(full, "="); ok && k == key {
			return v, true
		}
	}
	return "", false
}

// text is for fields that contain escaped text.
func (c HierarchicalContext) text(key string) (string, bool) {
	v, _ := c.field(key)
	return unescapeContext(v), v != ""
}

func (c HierarchicalContext) number(key string) (uint64, bool) {
	v, _ := c.field(key)
	n, err := num.Uint(v, 10, 1<<64-1)
	return n, err == nil
}

// Type is the type field.
func (c HierarchicalContext) Type() (ContextType, bool) {
	v, _ := c.field("type")
	return ParseContextType(v)
}

// Exit is the exit field.
func (c HierarchicalContext) Exit() (ExitStatus, bool) {
	v, _ := c.field("exit")
	return ParseExitStatus(v)
}

// Pid is the pid field.
func (c HierarchicalContext) Pid() (uint64, bool) { return c.number("pid") }

// PidfdID is the pidfdid field.
func (c HierarchicalContext) PidfdID() (uint64, bool) { return c.number("pidfdid") }

// Status is the status field.
func (c HierarchicalContext) Status() (uint64, bool) { return c.number("status") }

// User is the user field.
func (c HierarchicalContext) User() (string, bool) { return c.text("user") }

// Hostname is the hostname field.
func (c HierarchicalContext) Hostname() (string, bool) { return c.text("hostname") }

// MachineID is the machineid field.
func (c HierarchicalContext) MachineID() (string, bool) { return c.text("machineid") }

// BootID is the bootid field.
func (c HierarchicalContext) BootID() (string, bool) { return c.text("bootid") }

// Comm is the comm field.
func (c HierarchicalContext) Comm() (string, bool) { return c.text("comm") }

// Cwd is the cwd field.
func (c HierarchicalContext) Cwd() (string, bool) { return c.text("cwd") }

// Cmdline is the cmdline field.
func (c HierarchicalContext) Cmdline() (string, bool) { return c.text("cmdline") }

// VM is the vm field.
func (c HierarchicalContext) VM() (string, bool) { return c.text("vm") }

// Container is the container field.
func (c HierarchicalContext) Container() (string, bool) { return c.text("container") }

// TargetUser is the targetuser field.
func (c HierarchicalContext) TargetUser() (string, bool) { return c.text("targetuser") }

// TargetHost is the targethost field.
func (c HierarchicalContext) TargetHost() (string, bool) { return c.text("targethost") }

// SessionID is the sessionid field.
func (c HierarchicalContext) SessionID() (string, bool) { return c.text("sessionid") }

// Signal is the signal field.
func (c HierarchicalContext) Signal() (string, bool) { return c.text("signal") }

// contextUnescaper decodes the escaped semicolon and backslash.
var contextUnescaper = strings.NewReplacer(`\x3b`, ";", `\x5c`, `\`)

func unescapeContext(s string) string { return contextUnescaper.Replace(s) }

// parseHierarchicalContext parses OSC 3008.
func (p *Parser) parseHierarchicalContext(byte) Command {
	data, ok := p.data()
	if !ok {
		return nil
	}
	var cmd HierarchicalContext
	rest, ok := strings.CutPrefix(string(data), "start=")
	if !ok {
		if rest, ok = strings.CutPrefix(string(data), "end="); !ok {
			return p.invalid()
		}
		cmd.Action = ContextEnd
	}

	cmd.ID, cmd.Metadata, _ = strings.Cut(rest, ";")
	if cmd.ID == "" || len(cmd.ID) > maxContextIDLen {
		return p.invalid()
	}
	for i := range len(cmd.ID) {
		if cmd.ID[i] < 0x20 || cmd.ID[i] > 0x7E {
			return p.invalid()
		}
	}
	return cmd
}
