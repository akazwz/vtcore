// Ported from Ghostty src/terminal/osc/parsers/hierarchical_context.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"strings"
	"testing"
)

// zig: terminal/osc/parsers/hierarchical_context.zig: OSC 3008: basic start command
func TestOSC3008BasicStartCommand(t *testing.T) {
	p := NewParser()
	input := "3008;start=abc123"
	feed(p, input)
	cmd := as[HierarchicalContext](t, p.End(0))
	eq(t, cmd.Action, ContextStart)
	eq(t, cmd.ID, "abc123")
	eq(t, cmd.Metadata, "")
}

// zig: terminal/osc/parsers/hierarchical_context.zig: OSC 3008: basic end command
func TestOSC3008BasicEndCommand(t *testing.T) {
	p := NewParser()
	input := "3008;end=abc123"
	feed(p, input)
	cmd := as[HierarchicalContext](t, p.End(0))
	eq(t, cmd.Action, ContextEnd)
	eq(t, cmd.ID, "abc123")
	eq(t, cmd.Metadata, "")
}

// zig: terminal/osc/parsers/hierarchical_context.zig: OSC 3008: start with metadata fields
func TestOSC3008StartWithMetadataFields(t *testing.T) {
	p := NewParser()
	input := "3008;start=bed86fab93af4328bbed0a1224af6d40;type=container;user=lennart;hostname=zeta"
	feed(p, input)
	cmd := as[HierarchicalContext](t, p.End(0))
	eq(t, cmd.Action, ContextStart)
	eq(t, cmd.ID, "bed86fab93af4328bbed0a1224af6d40")
	// Read individual fields
	wantSome(t, opt(cmd.Type()), ContextContainer)
	wantSome(t, opt(cmd.User()), "lennart")
	wantSome(t, opt(cmd.Hostname()), "zeta")
}

// zig: terminal/osc/parsers/hierarchical_context.zig: OSC 3008: start with all common fields
func TestOSC3008StartWithAllCommonFields(t *testing.T) {
	p := NewParser()
	input := "3008;start=myctx;type=shell;user=root;hostname=myhost;machineid=3deb5353d3ba43d08201c136a47ead7b;bootid=d4a3d0fdf2e24fdea6d971ce73f4fbf2;pid=1062862;pidfdid=1063162;comm=bash"
	feed(p, input)
	cmd := as[HierarchicalContext](t, p.End(0))
	wantSome(t, opt(cmd.Type()), ContextShell)
	wantSome(t, opt(cmd.User()), "root")
	wantSome(t, opt(cmd.Hostname()), "myhost")
	wantSome(t, opt(cmd.MachineID()), "3deb5353d3ba43d08201c136a47ead7b")
	wantSome(t, opt(cmd.BootID()), "d4a3d0fdf2e24fdea6d971ce73f4fbf2")
	wantSome(t, opt(cmd.Pid()), 1062862)
	wantSome(t, opt(cmd.PidfdID()), 1063162)
	wantSome(t, opt(cmd.Comm()), "bash")
}

// zig: terminal/osc/parsers/hierarchical_context.zig: OSC 3008: end with exit metadata
func TestOSC3008EndWithExitMetadata(t *testing.T) {
	p := NewParser()
	input := "3008;end=myctx;exit=success;status=0"
	feed(p, input)
	cmd := as[HierarchicalContext](t, p.End(0))
	eq(t, cmd.Action, ContextEnd)
	eq(t, cmd.ID, "myctx")
	wantSome(t, opt(cmd.Exit()), ExitSuccess)
	wantSome(t, opt(cmd.Status()), 0)
}

// zig: terminal/osc/parsers/hierarchical_context.zig: OSC 3008: end with failure exit
func TestOSC3008EndWithFailureExit(t *testing.T) {
	p := NewParser()
	input := "3008;end=myctx;exit=failure;status=1;signal=SIGKILL"
	feed(p, input)
	cmd := as[HierarchicalContext](t, p.End(0))
	wantSome(t, opt(cmd.Exit()), ExitFailure)
	wantSome(t, opt(cmd.Status()), 1)
	wantSome(t, opt(cmd.Signal()), "SIGKILL")
}

// zig: terminal/osc/parsers/hierarchical_context.zig: OSC 3008: numeric fields reject non-digits
func TestOSC3008NumericFieldsRejectNonDigits(t *testing.T) {
	p := NewParser()
	input := "3008;start=myctx;pid=4_2;pidfdid=+42;status=-1"
	feed(p, input)
	cmd := as[HierarchicalContext](t, p.End(0))
	wantNone(t, opt(cmd.Pid()))
	wantNone(t, opt(cmd.PidfdID()))
	wantNone(t, opt(cmd.Status()))
}

// zig: terminal/osc/parsers/hierarchical_context.zig: OSC 3008: unknown fields are ignored
func TestOSC3008UnknownFieldsAreIgnored(t *testing.T) {
	p := NewParser()
	input := "3008;start=myctx;type=shell;unknownfield=value;user=root"
	feed(p, input)
	cmd := as[HierarchicalContext](t, p.End(0))
	wantSome(t, opt(cmd.Type()), ContextShell)
	wantSome(t, opt(cmd.User()), "root")
}

// zig: terminal/osc/parsers/hierarchical_context.zig: OSC 3008: missing field returns null
func TestOSC3008MissingFieldReturnsNull(t *testing.T) {
	p := NewParser()
	input := "3008;start=myctx;user=lennart"
	feed(p, input)
	cmd := as[HierarchicalContext](t, p.End(0))
	wantNone(t, opt(cmd.Type()))
	wantNone(t, opt(cmd.Hostname()))
	wantNone(t, opt(cmd.Pid()))
}

// zig: terminal/osc/parsers/hierarchical_context.zig: OSC 3008: invalid prefix
func TestOSC3008InvalidPrefix(t *testing.T) {
	p := NewParser()
	input := "3008;bogus=abc123"
	feed(p, input)
	wantNil(t, p.End(0))
}

// zig: terminal/osc/parsers/hierarchical_context.zig: OSC 3008: empty data
func TestOSC3008EmptyData(t *testing.T) {
	// Can't really produce empty data after "3008;" because the state machine
	// won't write a writer for that case, but we test the edge case where
	// only "start=" is present with no ID.
	p := NewParser()
	input := "3008;start="
	feed(p, input)
	wantNil(t, p.End(0))
}

// zig: terminal/osc/parsers/hierarchical_context.zig: OSC 3008: max length context ID
func TestOSC3008MaxLengthContextID(t *testing.T) {
	p := NewParser()
	id := strings.Repeat("a", 64)
	input := "3008;start=" + id
	feed(p, input)
	cmd := as[HierarchicalContext](t, p.End(0))
	eq(t, cmd.ID, id)
}

// zig: terminal/osc/parsers/hierarchical_context.zig: OSC 3008: over-length context ID
func TestOSC3008OverLengthContextID(t *testing.T) {
	p := NewParser()
	id := strings.Repeat("a", 65)
	input := "3008;start=" + id
	feed(p, input)
	wantNil(t, p.End(0))
}

// zig: terminal/osc/parsers/hierarchical_context.zig: OSC 3008: context type enum coverage
func TestOSC3008ContextTypeEnumCoverage(t *testing.T) {
	for _, c := range []struct {
		str      string
		expected ContextType
	}{
		{"boot", ContextBoot},
		{"container", ContextContainer},
		{"vm", ContextVM},
		{"elevate", ContextElevate},
		{"chpriv", ContextChpriv},
		{"subcontext", ContextSubcontext},
		{"remote", ContextRemote},
		{"shell", ContextShell},
		{"command", ContextCommand},
		{"app", ContextApp},
		{"service", ContextService},
		{"session", ContextSession},
	} {
		wantSome(t, opt(ParseContextType(c.str)), c.expected)
	}
	wantNone(t, opt(ParseContextType("invalid")))
}

// zig: terminal/osc/parsers/hierarchical_context.zig: OSC 3008: exit status enum coverage
func TestOSC3008ExitStatusEnumCoverage(t *testing.T) {
	wantSome(t, opt(ParseExitStatus("success")), ExitSuccess)
	wantSome(t, opt(ParseExitStatus("failure")), ExitFailure)
	wantSome(t, opt(ParseExitStatus("crash")), ExitCrash)
	wantSome(t, opt(ParseExitStatus("interrupt")), ExitInterrupt)
	wantNone(t, opt(ParseExitStatus("invalid")))
}

// zig: terminal/osc/parsers/hierarchical_context.zig: OSC 3008: spec example - container start
func TestOSC3008SpecExampleContainerStart(t *testing.T) {
	// From the spec: a new container "foobar" invoked by user "lennart" on host "zeta"
	p := NewParser()
	input := "3008;start=bed86fab93af4328bbed0a1224af6d40;type=container;user=lennart;hostname=zeta;machineid=3deb5353d3ba43d08201c136a47ead7b;bootid=d4a3d0fdf2e24fdea6d971ce73f4fbf2;pid=1062862;pidfdid=1063162;comm=systemd-nspawn;container=foobar"
	feed(p, input)
	cmd := as[HierarchicalContext](t, p.End(0))
	eq(t, cmd.Action, ContextStart)
	eq(t, cmd.ID, "bed86fab93af4328bbed0a1224af6d40")
	wantSome(t, opt(cmd.Type()), ContextContainer)
	wantSome(t, opt(cmd.User()), "lennart")
	wantSome(t, opt(cmd.Hostname()), "zeta")
	wantSome(t, opt(cmd.Comm()), "systemd-nspawn")
	wantSome(t, opt(cmd.Container()), "foobar")
	wantSome(t, opt(cmd.Pid()), 1062862)
}

// zig: terminal/osc/parsers/hierarchical_context.zig: OSC 3008: spec example - context end
func TestOSC3008SpecExampleContextEnd(t *testing.T) {
	// From the spec: context end
	p := NewParser()
	input := "3008;end=bed86fab93af4328bbed0a1224af6d40"
	feed(p, input)
	cmd := as[HierarchicalContext](t, p.End(0))
	eq(t, cmd.Action, ContextEnd)
	eq(t, cmd.ID, "bed86fab93af4328bbed0a1224af6d40")
}

// zig: terminal/osc/parsers/hierarchical_context.zig: OSC 3008: cwd and cmdline fields
func TestOSC3008CwdAndCmdlineFields(t *testing.T) {
	p := NewParser()
	input := "3008;start=myctx;type=command;cwd=/home/user;cmdline=ls -la"
	feed(p, input)
	cmd := as[HierarchicalContext](t, p.End(0))
	wantSome(t, opt(cmd.Cwd()), "/home/user")
	wantSome(t, opt(cmd.Cmdline()), "ls -la")
}

// zig: terminal/osc/parsers/hierarchical_context.zig: OSC 3008: start command with no fields
func TestOSC3008StartCommandWithNoFields(t *testing.T) {
	p := NewParser()
	input := "3008;start=simpleid"
	feed(p, input)
	cmd := as[HierarchicalContext](t, p.End(0))
	eq(t, cmd.Action, ContextStart)
	eq(t, cmd.ID, "simpleid")
	wantNone(t, opt(cmd.Type()))
	wantNone(t, opt(cmd.User()))
	wantNone(t, opt(cmd.Exit()))
}

// zig: terminal/osc/parsers/hierarchical_context.zig: OSC 3008: string unescaping
func TestOSC3008StringUnescaping(t *testing.T) {
	p := NewParser()
	input := "3008;start=myctx;cmdline=echo \\x3b \\x5c;cwd=\\x5csystem07\\x5cC$\\x5c"
	feed(p, input)
	cmd := as[HierarchicalContext](t, p.End(0))
	wantSome(t, opt(cmd.Cmdline()), "echo ; \\")
	wantSome(t, opt(cmd.Cwd()), "\\system07\\C$\\")
}
