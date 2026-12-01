// Ported from Ghostty src/terminal/osc/parsers/osc9.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"testing"
)

// zig: terminal/osc/parsers/osc9.zig: OSC 9: numeric fields reject digit separators
func TestOSC9NumericFieldsRejectDigitSeparators(t *testing.T) {
	sleep := NewParser()
	feed(sleep, "9;1;4_2")
	eq(t, as[ConEmuSleep](t, sleep.End(0)).DurationMS, 100)
	progress := NewParser()
	feed(progress, "9;4;1;4_2")
	cmd := as[ConEmuProgressReport](t, progress.End(0))
	wantNone(t, opt(cmd.Progress, cmd.HasProgress))
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9: show desktop notification
func TestOSC9ShowDesktopNotification(t *testing.T) {
	p := NewParser()
	input := "9;Hello world"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Title, "")
	eq(t, cmd.Body, "Hello world")
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9: show single character desktop notification
func TestOSC9ShowSingleCharacterDesktopNotification(t *testing.T) {
	p := NewParser()
	input := "9;H"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Title, "")
	eq(t, cmd.Body, "H")
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;1: ConEmu sleep
func TestOSC91ConEmuSleep(t *testing.T) {
	p := NewParser()
	input := "9;1;420"
	feed(p, input)
	cmd := as[ConEmuSleep](t, p.End(0x1B))
	eq(t, cmd.DurationMS, 420)
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;1: ConEmu sleep with no value default to 100ms
func TestOSC91ConEmuSleepWithNoValueDefaultTo100ms(t *testing.T) {
	p := NewParser()
	input := "9;1;"
	feed(p, input)
	cmd := as[ConEmuSleep](t, p.End(0x1B))
	eq(t, cmd.DurationMS, 100)
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;1: conemu sleep cannot exceed 10000ms
func TestOSC91ConemuSleepCannotExceed10000ms(t *testing.T) {
	p := NewParser()
	input := "9;1;12345"
	feed(p, input)
	cmd := as[ConEmuSleep](t, p.End(0x1B))
	eq(t, cmd.DurationMS, 10000)
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;1: conemu sleep invalid input
func TestOSC91ConemuSleepInvalidInput(t *testing.T) {
	p := NewParser()
	input := "9;1;foo"
	feed(p, input)
	cmd := as[ConEmuSleep](t, p.End(0x1B))
	eq(t, cmd.DurationMS, 100)
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;1: conemu sleep -> desktop notification 1
func TestOSC91ConemuSleepDesktopNotification1(t *testing.T) {
	p := NewParser()
	input := "9;1"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Body, "1")
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;1: conemu sleep -> desktop notification 2
func TestOSC91ConemuSleepDesktopNotification2(t *testing.T) {
	p := NewParser()
	input := "9;1a"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Body, "1a")
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;2: ConEmu message box
func TestOSC92ConEmuMessageBox(t *testing.T) {
	p := NewParser()
	input := "9;2;hello world"
	feed(p, input)
	cmd := as[ConEmuShowMessageBox](t, p.End(0x1B))
	eq(t, string(cmd), "hello world")
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;2: ConEmu message box invalid input
func TestOSC92ConEmuMessageBoxInvalidInput(t *testing.T) {
	p := NewParser()
	input := "9;2"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Body, "2")
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;2: ConEmu message box empty message
func TestOSC92ConEmuMessageBoxEmptyMessage(t *testing.T) {
	p := NewParser()
	input := "9;2;"
	feed(p, input)
	cmd := as[ConEmuShowMessageBox](t, p.End(0x1B))
	eq(t, string(cmd), "")
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;2: ConEmu message box spaces only message
func TestOSC92ConEmuMessageBoxSpacesOnlyMessage(t *testing.T) {
	p := NewParser()
	input := "9;2;   "
	feed(p, input)
	cmd := as[ConEmuShowMessageBox](t, p.End(0x1B))
	eq(t, string(cmd), "   ")
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;2: message box -> desktop notification 1
func TestOSC92MessageBoxDesktopNotification1(t *testing.T) {
	p := NewParser()
	input := "9;2"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Body, "2")
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;2: message box -> desktop notification 2
func TestOSC92MessageBoxDesktopNotification2(t *testing.T) {
	p := NewParser()
	input := "9;2a"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Body, "2a")
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;3: ConEmu change tab title
func TestOSC93ConEmuChangeTabTitle(t *testing.T) {
	p := NewParser()
	input := "9;3;foo bar"
	feed(p, input)
	cmd := as[ConEmuChangeTabTitle](t, p.End(0x1B))
	eq(t, cmd.Value, "foo bar")
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;3: ConEmu change tab title reset
func TestOSC93ConEmuChangeTabTitleReset(t *testing.T) {
	p := NewParser()
	input := "9;3;"
	feed(p, input)
	eq(t, p.End(0x1B), Command(ConEmuChangeTabTitle{Reset: true}))
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;3: ConEmu change tab title spaces only
func TestOSC93ConEmuChangeTabTitleSpacesOnly(t *testing.T) {
	p := NewParser()
	input := "9;3;   "
	feed(p, input)
	cmd := as[ConEmuChangeTabTitle](t, p.End(0x1B))
	eq(t, cmd.Value, "   ")
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;3: change tab title -> desktop notification 1
func TestOSC93ChangeTabTitleDesktopNotification1(t *testing.T) {
	p := NewParser()
	input := "9;3"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Body, "3")
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;3: message box -> desktop notification 2
func TestOSC93MessageBoxDesktopNotification2(t *testing.T) {
	p := NewParser()
	input := "9;3a"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Body, "3a")
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: ConEmu progress set
func TestOSC94ConEmuProgressSet(t *testing.T) {
	p := NewParser()
	input := "9;4;1;100"
	feed(p, input)
	cmd := as[ConEmuProgressReport](t, p.End(0x1B))
	eq(t, cmd.State, ProgressSet)
	wantSome(t, opt(cmd.Progress, cmd.HasProgress), 100)
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: ConEmu progress set overflow
func TestOSC94ConEmuProgressSetOverflow(t *testing.T) {
	p := NewParser()
	input := "9;4;1;900"
	feed(p, input)
	cmd := as[ConEmuProgressReport](t, p.End(0x1B))
	eq(t, cmd.State, ProgressSet)
	wantSome(t, opt(cmd.Progress, cmd.HasProgress), 100)
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: ConEmu progress set single digit
func TestOSC94ConEmuProgressSetSingleDigit(t *testing.T) {
	p := NewParser()
	input := "9;4;1;9"
	feed(p, input)
	cmd := as[ConEmuProgressReport](t, p.End(0x1B))
	eq(t, cmd.State, ProgressSet)
	wantSome(t, opt(cmd.Progress, cmd.HasProgress), 9)
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: ConEmu progress set double digit
func TestOSC94ConEmuProgressSetDoubleDigit(t *testing.T) {
	p := NewParser()
	input := "9;4;1;94"
	feed(p, input)
	cmd := as[ConEmuProgressReport](t, p.End(0x1B))
	eq(t, cmd.State, ProgressSet)
	wantSome(t, opt(cmd.Progress, cmd.HasProgress), 94)
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: ConEmu progress set extra semicolon ignored
func TestOSC94ConEmuProgressSetExtraSemicolonIgnored(t *testing.T) {
	p := NewParser()
	input := "9;4;1;100"
	feed(p, input)
	cmd := as[ConEmuProgressReport](t, p.End(0x1B))
	eq(t, cmd.State, ProgressSet)
	wantSome(t, opt(cmd.Progress, cmd.HasProgress), 100)
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: ConEmu progress remove with no progress
func TestOSC94ConEmuProgressRemoveWithNoProgress(t *testing.T) {
	p := NewParser()
	input := "9;4;0;"
	feed(p, input)
	cmd := as[ConEmuProgressReport](t, p.End(0x1B))
	eq(t, cmd.State, ProgressRemove)
	wantNone(t, opt(cmd.Progress, cmd.HasProgress))
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: ConEmu progress remove with double semicolon
func TestOSC94ConEmuProgressRemoveWithDoubleSemicolon(t *testing.T) {
	p := NewParser()
	input := "9;4;0;;"
	feed(p, input)
	cmd := as[ConEmuProgressReport](t, p.End(0x1B))
	eq(t, cmd.State, ProgressRemove)
	wantNone(t, opt(cmd.Progress, cmd.HasProgress))
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: ConEmu progress remove ignores progress
func TestOSC94ConEmuProgressRemoveIgnoresProgress(t *testing.T) {
	p := NewParser()
	input := "9;4;0;100"
	feed(p, input)
	cmd := as[ConEmuProgressReport](t, p.End(0x1B))
	eq(t, cmd.State, ProgressRemove)
	wantNone(t, opt(cmd.Progress, cmd.HasProgress))
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: ConEmu progress remove extra semicolon
func TestOSC94ConEmuProgressRemoveExtraSemicolon(t *testing.T) {
	p := NewParser()
	input := "9;4;0;100;"
	feed(p, input)
	cmd := as[ConEmuProgressReport](t, p.End(0x1B))
	eq(t, cmd.State, ProgressRemove)
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: ConEmu progress error
func TestOSC94ConEmuProgressError(t *testing.T) {
	p := NewParser()
	input := "9;4;2"
	feed(p, input)
	cmd := as[ConEmuProgressReport](t, p.End(0x1B))
	eq(t, cmd.State, ProgressError)
	wantNone(t, opt(cmd.Progress, cmd.HasProgress))
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: ConEmu progress error with progress
func TestOSC94ConEmuProgressErrorWithProgress(t *testing.T) {
	p := NewParser()
	input := "9;4;2;100"
	feed(p, input)
	cmd := as[ConEmuProgressReport](t, p.End(0x1B))
	eq(t, cmd.State, ProgressError)
	wantSome(t, opt(cmd.Progress, cmd.HasProgress), 100)
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: progress pause
func TestOSC94ProgressPause(t *testing.T) {
	p := NewParser()
	input := "9;4;4"
	feed(p, input)
	cmd := as[ConEmuProgressReport](t, p.End(0x1B))
	eq(t, cmd.State, ProgressPause)
	wantNone(t, opt(cmd.Progress, cmd.HasProgress))
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: ConEmu progress pause with progress
func TestOSC94ConEmuProgressPauseWithProgress(t *testing.T) {
	p := NewParser()
	input := "9;4;4;100"
	feed(p, input)
	cmd := as[ConEmuProgressReport](t, p.End(0x1B))
	eq(t, cmd.State, ProgressPause)
	wantSome(t, opt(cmd.Progress, cmd.HasProgress), 100)
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: progress -> desktop notification 1
func TestOSC94ProgressDesktopNotification1(t *testing.T) {
	p := NewParser()
	input := "9;4"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Body, "4")
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: progress -> desktop notification 2
func TestOSC94ProgressDesktopNotification2(t *testing.T) {
	p := NewParser()
	input := "9;4;"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Body, "4;")
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: progress -> desktop notification 3
func TestOSC94ProgressDesktopNotification3(t *testing.T) {
	p := NewParser()
	input := "9;4;5"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Body, "4;5")
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;4: progress -> desktop notification 4
func TestOSC94ProgressDesktopNotification4(t *testing.T) {
	p := NewParser()
	input := "9;4;5a"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Body, "4;5a")
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;5: ConEmu wait input
func TestOSC95ConEmuWaitInput(t *testing.T) {
	p := NewParser()
	input := "9;5"
	feed(p, input)
	as[ConEmuWaitInput](t, p.End(0x1B))
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;5: ConEmu wait ignores trailing characters
func TestOSC95ConEmuWaitIgnoresTrailingCharacters(t *testing.T) {
	p := NewParser()
	input := "9;5;foo"
	feed(p, input)
	as[ConEmuWaitInput](t, p.End(0x1B))
}

// zig: terminal/osc/parsers/osc9.zig: OSC 9;6: ConEmu guimacro 1
func TestOSC96ConEmuGuimacro1(t *testing.T) {
	p := NewParser()
	input := "9;6;a"
	feed(p, input)
	cmd := as[ConEmuGUIMacro](t, p.End(0x1B))
	eq(t, string(cmd), "a")
}

// zig: terminal/osc/parsers/osc9.zig: OSC: 9;6: ConEmu guimacro 2
func TestOSC96ConEmuGuimacro2(t *testing.T) {
	p := NewParser()
	input := "9;6;ab"
	feed(p, input)
	cmd := as[ConEmuGUIMacro](t, p.End(0x1B))
	eq(t, string(cmd), "ab")
}

// zig: terminal/osc/parsers/osc9.zig: OSC: 9;6: ConEmu guimacro 3 incomplete -> desktop notification
func TestOSC96ConEmuGuimacro3IncompleteDesktopNotification(t *testing.T) {
	p := NewParser()
	input := "9;6"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Body, "6")
}

// zig: terminal/osc/parsers/osc9.zig: OSC: 9;7: ConEmu run process 1
func TestOSC97ConEmuRunProcess1(t *testing.T) {
	p := NewParser()
	input := "9;7;ab"
	feed(p, input)
	cmd := as[ConEmuRunProcess](t, p.End(0x1B))
	eq(t, string(cmd), "ab")
}

// zig: terminal/osc/parsers/osc9.zig: OSC: 9;7: ConEmu run process 2
func TestOSC97ConEmuRunProcess2(t *testing.T) {
	p := NewParser()
	input := "9;7;"
	feed(p, input)
	cmd := as[ConEmuRunProcess](t, p.End(0x1B))
	eq(t, string(cmd), "")
}

// zig: terminal/osc/parsers/osc9.zig: OSC: 9;7: ConEmu run process incomplete -> desktop notification
func TestOSC97ConEmuRunProcessIncompleteDesktopNotification(t *testing.T) {
	p := NewParser()
	input := "9;7"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Body, "7")
}

// zig: terminal/osc/parsers/osc9.zig: OSC: 9;8: ConEmu output environment variable 1
func TestOSC98ConEmuOutputEnvironmentVariable1(t *testing.T) {
	p := NewParser()
	input := "9;8;ab"
	feed(p, input)
	cmd := as[ConEmuOutputEnvironmentVariable](t, p.End(0x1B))
	eq(t, string(cmd), "ab")
}

// zig: terminal/osc/parsers/osc9.zig: OSC: 9;8: ConEmu output environment variable 2
func TestOSC98ConEmuOutputEnvironmentVariable2(t *testing.T) {
	p := NewParser()
	input := "9;8;"
	feed(p, input)
	cmd := as[ConEmuOutputEnvironmentVariable](t, p.End(0x1B))
	eq(t, string(cmd), "")
}

// zig: terminal/osc/parsers/osc9.zig: OSC: 9;8: ConEmu output environment variable incomplete -> desktop notification
func TestOSC98ConEmuOutputEnvironmentVariableIncompleteDesktopNotification(t *testing.T) {
	p := NewParser()
	input := "9;8"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Body, "8")
}

// zig: terminal/osc/parsers/osc9.zig: OSC: 9;9: ConEmu set current working directory
func TestOSC99ConEmuSetCurrentWorkingDirectory(t *testing.T) {
	p := NewParser()
	input := "9;9;ab"
	feed(p, input)
	cmd := as[ReportPwd](t, p.End(0x1B))
	eq(t, cmd.Value, "ab")
}

// zig: terminal/osc/parsers/osc9.zig: OSC: 9;9: ConEmu set current working directory incomplete -> desktop notification
func TestOSC99ConEmuSetCurrentWorkingDirectoryIncompleteDesktopNotification(t *testing.T) {
	p := NewParser()
	input := "9;9"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Body, "9")
}

// zig: terminal/osc/parsers/osc9.zig: OSC: 9;10: ConEmu xterm keyboard and output emulation 1
func TestOSC910ConEmuXtermKeyboardAndOutputEmulation1(t *testing.T) {
	p := NewParser()
	input := "9;10"
	feed(p, input)
	cmd := as[ConEmuXtermEmulation](t, p.End(0x1B))
	wantAny(t, toggle(cmd.Keyboard))
	wantSome(t, toggle(cmd.Keyboard), true)
	wantAny(t, toggle(cmd.Output))
	wantSome(t, toggle(cmd.Output), true)
}

// zig: terminal/osc/parsers/osc9.zig: OSC: 9;10: ConEmu xterm keyboard and output emulation 2
func TestOSC910ConEmuXtermKeyboardAndOutputEmulation2(t *testing.T) {
	p := NewParser()
	input := "9;10;0"
	feed(p, input)
	cmd := as[ConEmuXtermEmulation](t, p.End(0x1B))
	wantAny(t, toggle(cmd.Keyboard))
	wantSome(t, toggle(cmd.Keyboard), false)
	wantAny(t, toggle(cmd.Output))
	wantSome(t, toggle(cmd.Output), false)
}

// zig: terminal/osc/parsers/osc9.zig: OSC: 9;10: ConEmu xterm keyboard and output emulation 3
func TestOSC910ConEmuXtermKeyboardAndOutputEmulation3(t *testing.T) {
	p := NewParser()
	input := "9;10;1"
	feed(p, input)
	cmd := as[ConEmuXtermEmulation](t, p.End(0x1B))
	wantAny(t, toggle(cmd.Keyboard))
	wantSome(t, toggle(cmd.Keyboard), true)
	wantAny(t, toggle(cmd.Output))
	wantSome(t, toggle(cmd.Output), true)
}

// zig: terminal/osc/parsers/osc9.zig: OSC: 9;10: ConEmu xterm keyboard and output emulation 4
func TestOSC910ConEmuXtermKeyboardAndOutputEmulation4(t *testing.T) {
	p := NewParser()
	input := "9;10;2"
	feed(p, input)
	cmd := as[ConEmuXtermEmulation](t, p.End(0x1B))
	wantNone(t, toggle(cmd.Keyboard))
	wantAny(t, toggle(cmd.Output))
	wantSome(t, toggle(cmd.Output), false)
}

// zig: terminal/osc/parsers/osc9.zig: OSC: 9;10: ConEmu xterm keyboard and output emulation 5
func TestOSC910ConEmuXtermKeyboardAndOutputEmulation5(t *testing.T) {
	p := NewParser()
	input := "9;10;3"
	feed(p, input)
	cmd := as[ConEmuXtermEmulation](t, p.End(0x1B))
	wantNone(t, toggle(cmd.Keyboard))
	wantAny(t, toggle(cmd.Output))
	wantSome(t, toggle(cmd.Output), true)
}

// zig: terminal/osc/parsers/osc9.zig: OSC: 9;10: ConEmu xterm keyboard and output emulation 6
func TestOSC910ConEmuXtermKeyboardAndOutputEmulation6(t *testing.T) {
	p := NewParser()
	input := "9;10;4"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Body, "10;4")
}

// zig: terminal/osc/parsers/osc9.zig: OSC: 9;10: ConEmu xterm keyboard and output emulation 7
func TestOSC910ConEmuXtermKeyboardAndOutputEmulation7(t *testing.T) {
	p := NewParser()
	input := "9;10;"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Body, "10;")
}

// zig: terminal/osc/parsers/osc9.zig: OSC: 9;10: ConEmu xterm keyboard and output emulation 8
func TestOSC910ConEmuXtermKeyboardAndOutputEmulation8(t *testing.T) {
	p := NewParser()
	input := "9;10;abc"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Body, "10;abc")
}

// zig: terminal/osc/parsers/osc9.zig: OSC: 9;11: ConEmu comment
func TestOSC911ConEmuComment(t *testing.T) {
	p := NewParser()
	input := "9;11;ab"
	feed(p, input)
	cmd := as[ConEmuComment](t, p.End(0x1B))
	eq(t, string(cmd), "ab")
}

// zig: terminal/osc/parsers/osc9.zig: OSC: 9;11: ConEmu comment incomplete -> desktop notification
func TestOSC911ConEmuCommentIncompleteDesktopNotification(t *testing.T) {
	p := NewParser()
	input := "9;11"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Body, "11")
}

// zig: terminal/osc/parsers/osc9.zig: OSC: 9;12: ConEmu mark prompt start 1
func TestOSC912ConEmuMarkPromptStart1(t *testing.T) {
	p := NewParser()
	input := "9;12"
	feed(p, input)
	as[SemanticPrompt](t, p.End(0x1B))
}

// zig: terminal/osc/parsers/osc9.zig: OSC: 9;12: ConEmu mark prompt start 2
func TestOSC912ConEmuMarkPromptStart2(t *testing.T) {
	p := NewParser()
	input := "9;12;abc"
	feed(p, input)
	as[SemanticPrompt](t, p.End(0x1B))
}
