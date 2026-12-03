package vtcore

import (
	"github.com/akazwz/vtcore/internal/osc"
	"github.com/akazwz/vtcore/internal/terminal"
)

// ProgressState is what a progress report says.
type ProgressState uint8

// Progress states. A program reports [ProgressNone] when it is done, and a full
// reset ends a report too.
const (
	ProgressNone ProgressState = iota
	// ProgressNormal is work under way, at Percent if HasPercent.
	ProgressNormal
	// ProgressError is work that failed, at Percent if HasPercent.
	ProgressError
	// ProgressIndeterminate is work under way of unknown length.
	ProgressIndeterminate
	// ProgressPaused is work that waits, at Percent if HasPercent.
	ProgressPaused
)

// Progress is how far a program is with its work, which it reports with
// OSC 9;4, as ConEmu, Windows Terminal and Ghostty read it.
type Progress struct {
	State ProgressState
	// Percent is from 0 to 100.
	Percent    int
	HasPercent bool
}

func progressOf(r osc.ConEmuProgressReport) Progress {
	p := Progress{Percent: int(r.Progress), HasPercent: r.HasProgress}
	switch r.State {
	case osc.ProgressSet:
		p.State = ProgressNormal
	case osc.ProgressError:
		p.State = ProgressError
	case osc.ProgressIndeterminate:
		p.State = ProgressIndeterminate
	case osc.ProgressPause:
		p.State = ProgressPaused
	default:
		return Progress{}
	}
	return p
}

// CommandStepKind is a step of a command at a shell.
type CommandStepKind uint8

// The steps of a command, in their order. Shells can repeat or skip steps.
const (
	// CommandPrompt is a prompt that starts.
	CommandPrompt CommandStepKind = iota + 1
	// CommandInput is where the prompt ends and the command line starts.
	CommandInput
	// CommandOutput is a command that runs: its line ended, its output starts.
	CommandOutput
	// CommandEnd is a command that ended.
	CommandEnd
)

// CommandStep is a step of a command, which a shell reports with OSC 133.
type CommandStep struct {
	Kind CommandStepKind
	// Command is the command line, for CommandOutput, if the shell says it.
	Command string
	// ExitCode is how a command ended, for CommandEnd, if HasExitCode.
	ExitCode    int
	HasExitCode bool
}

func commandStepOf(p terminal.SemanticPrompt) (CommandStep, bool) {
	s := CommandStep{Command: p.Command, ExitCode: int(p.ExitCode), HasExitCode: p.HasExitCode}
	switch p.Kind {
	case terminal.SemanticPromptStart:
		s.Kind = CommandPrompt
	case terminal.SemanticInputStart:
		s.Kind = CommandInput
	case terminal.SemanticOutputStart:
		s.Kind = CommandOutput
	case terminal.SemanticCommandEnd:
		s.Kind = CommandEnd
	default:
		return CommandStep{}, false
	}
	return s, true
}

// ProgramState is what a program says it is doing, with the program status
// protocol (OSC 7501): https://www.superlogical.com/rex/docs/build/program-status.
type ProgramState uint8

// Program states. [ProgramClear] is not a state: it removes the record and
// every record beneath it, or every record when it has no ID. A full reset
// reports it.
const (
	// ProgramIdle is at rest, waiting for the next instruction.
	ProgramIdle ProgramState = iota
	// ProgramWorking is running, at Progress if HasProgress.
	ProgramWorking
	// ProgramDone finished work the user has not looked at yet.
	ProgramDone
	// ProgramBlocked cannot go on until the user does what Kind says.
	ProgramBlocked
	// ProgramError failed and stopped.
	ProgramError
	ProgramClear
)

// BlockedKind is what a blocked program needs from the user.
type BlockedKind uint8

const (
	// BlockedUnsaid is a blocked program that did not say what it needs, and
	// every other state.
	BlockedUnsaid BlockedKind = iota
	// BlockedPermission needs approval to do something.
	BlockedPermission
	// BlockedQuestion needs an answer.
	BlockedQuestion
	// BlockedAuth needs a login or another credential.
	BlockedAuth
)

// ProgramStatus is one report of a record, which replaces the record with the
// same ID whole: a field left empty is no longer on it. The terminal keeps
// no records; it checks each report against the protocol's limits and drops
// those that break one, and answers programs that ask whether it supports
// the protocol once [Events.ProgramStatus] is set.
type ProgramStatus struct {
	State ProgramState
	// ID is the record, "" for the program's own. "a/b" is a child of "a".
	ID string
	// App names the program for machines, like "claude-code"; a record
	// without one takes its nearest ancestor's.
	App  string
	Kind BlockedKind
	// Progress is from 0 to 100, of a working or blocked program.
	Progress    int
	HasProgress bool
	// Title labels the record and Msg says in a line what it is doing,
	// waiting for, or finished. Both are UTF-8 without control characters,
	// written by the program and so not to be trusted otherwise.
	Title string
	Msg   string
}

func programStatusOf(r osc.ProgramStatusReport) ProgramStatus {
	s := ProgramStatus{State: ProgramState(r.State)}
	s.ID, _ = r.ID()
	s.App, _ = r.App()
	if k, ok := r.Kind(); ok {
		s.Kind = BlockedKind(k) + 1
	}
	if p, ok := r.Progress(); ok {
		s.Progress, s.HasProgress = int(p), true
	}
	s.Title, _ = r.Title()
	s.Msg, _ = r.Msg()
	return s
}
