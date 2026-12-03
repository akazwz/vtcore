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
