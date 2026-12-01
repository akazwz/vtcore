// Ported from Ghostty src/terminal/osc/parsers/osc9.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"math"

	"github.com/akazwz/vtcore/internal/num"
)

// ConEmu commands, see
// https://conemu.github.io/en/AnsiEscapeCodes.html#ConEmu_specific_OSC.
type (
	// ConEmuSleep sleeps (OSC 9;1).
	ConEmuSleep struct{ DurationMS uint16 }

	// ConEmuShowMessageBox shows a message box (OSC 9;2).
	ConEmuShowMessageBox string

	// ConEmuChangeTabTitle changes the tab title, or resets it if Reset is
	// true (OSC 9;3).
	ConEmuChangeTabTitle struct {
		Reset bool
		Value string
	}

	// ConEmuProgressReport reports progress from 0 to 100 (OSC 9;4).
	ConEmuProgressReport struct {
		State       ProgressState
		Progress    uint8
		HasProgress bool
	}

	// ConEmuWaitInput waits for input (OSC 9;5).
	ConEmuWaitInput struct{}

	// ConEmuGUIMacro runs a GUI macro (OSC 9;6).
	ConEmuGUIMacro string

	// ConEmuRunProcess runs a process (OSC 9;7).
	ConEmuRunProcess string

	// ConEmuOutputEnvironmentVariable outputs a variable (OSC 9;8).
	ConEmuOutputEnvironmentVariable string

	// ConEmuXtermEmulation changes xterm emulation (OSC 9;10).
	ConEmuXtermEmulation struct{ Keyboard, Output Toggle }

	// ConEmuComment is a comment (OSC 9;11).
	ConEmuComment string
)

func (ConEmuSleep) isCommand()                     {}
func (ConEmuShowMessageBox) isCommand()            {}
func (ConEmuChangeTabTitle) isCommand()            {}
func (ConEmuProgressReport) isCommand()            {}
func (ConEmuWaitInput) isCommand()                 {}
func (ConEmuGUIMacro) isCommand()                  {}
func (ConEmuRunProcess) isCommand()                {}
func (ConEmuOutputEnvironmentVariable) isCommand() {}
func (ConEmuXtermEmulation) isCommand()            {}
func (ConEmuComment) isCommand()                   {}

// Toggle turns something on or off, or leaves it unchanged.
type Toggle uint8

// The toggles.
const (
	Unchanged Toggle = iota
	TurnOff
	TurnOn
)

// ProgressState is the state of a progress report.
type ProgressState uint8

// The progress states.
const (
	ProgressRemove ProgressState = iota
	ProgressSet
	ProgressError
	ProgressIndeterminate
	ProgressPause
)

// parseOSC9 parses OSC 9, which is a ConEmu command or an iTerm2 notification.
func (p *Parser) parseOSC9(byte) Command {
	data, ok := p.data()
	if !ok {
		return nil
	}
	if cmd, ok := p.parseConEmu(string(data)); ok {
		return cmd
	}
	if data, ok = p.terminated(); !ok {
		return nil
	}
	return ShowDesktopNotification{Body: string(data)}
}

// parseConEmu returns ok false if data is not a ConEmu command. The command is
// nil if it is one but is invalid.
func (p *Parser) parseConEmu(data string) (cmd Command, ok bool) {
	if data == "" {
		return nil, false
	}
	arg := ""
	hasArg := len(data) >= 2 && data[1] == ';'
	if hasArg {
		arg = data[2:]
	}

	// text is for commands with a string argument.
	text := func(f func(string) Command) (Command, bool) {
		if !hasArg {
			return nil, false
		}
		if _, ok := p.terminated(); !ok {
			return nil, true
		}
		return f(arg), true
	}

	switch data[0] {
	case '1':
		return p.parseConEmu1(data)
	case '2':
		return text(func(s string) Command { return ConEmuShowMessageBox(s) })
	case '3':
		if hasArg && arg == "" {
			return ConEmuChangeTabTitle{Reset: true}, true
		}
		return text(func(s string) Command { return ConEmuChangeTabTitle{Value: s} })
	case '4':
		if !hasArg {
			return nil, false
		}
		return parseConEmuProgress(arg)
	case '5':
		return ConEmuWaitInput{}, true
	case '6':
		return text(func(s string) Command { return ConEmuGUIMacro(s) })
	case '7':
		return text(func(s string) Command { return ConEmuRunProcess(s) })
	case '8':
		return text(func(s string) Command { return ConEmuOutputEnvironmentVariable(s) })
	case '9':
		return text(func(s string) Command { return ReportPwd{s} })
	}
	return nil, false
}

// parseConEmu1 parses OSC 9;1, 9;10, 9;11, and 9;12.
func (p *Parser) parseConEmu1(data string) (Command, bool) {
	if len(data) < 2 {
		return nil, false
	}
	switch data[1] {
	case ';':
		n, err := num.Uint(data[2:], 10, math.MaxUint16)
		if err != nil {
			n = 100
		}
		return ConEmuSleep{uint16(min(n, 10_000))}, true
	case '0':
		if len(data) == 2 {
			return ConEmuXtermEmulation{TurnOn, TurnOn}, true
		}
		if len(data) < 4 || data[2] != ';' {
			return nil, false
		}
		switch data[3] {
		case '0':
			return ConEmuXtermEmulation{TurnOff, TurnOff}, true
		case '1':
			return ConEmuXtermEmulation{TurnOn, TurnOn}, true
		case '2':
			return ConEmuXtermEmulation{Unchanged, TurnOff}, true
		case '3':
			return ConEmuXtermEmulation{Unchanged, TurnOn}, true
		}
	case '1':
		if len(data) < 3 || data[2] != ';' {
			return nil, false
		}
		if _, ok := p.terminated(); !ok {
			return nil, true
		}
		return ConEmuComment(data[3:]), true
	case '2':
		return SemanticPrompt{Action: FreshLineNewPrompt}, true
	}
	return nil, false
}

// parseConEmuProgress parses the argument of OSC 9;4.
func parseConEmuProgress(arg string) (Command, bool) {
	if arg == "" || arg[0] < '0' || arg[0] > '4' {
		return nil, false
	}
	cmd := ConEmuProgressReport{State: ProgressState(arg[0] - '0')}
	cmd.HasProgress = cmd.State == ProgressSet
	switch cmd.State {
	case ProgressSet, ProgressError, ProgressPause:
		if len(arg) >= 2 && arg[1] == ';' {
			n, err := num.Uint(arg[2:], 10, math.MaxUint64)
			cmd.HasProgress = err == nil
			cmd.Progress = uint8(min(n, 100))
		}
	}
	return cmd, true
}
