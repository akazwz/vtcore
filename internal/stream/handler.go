// Ported from Ghostty src/terminal/stream.zig at commit 5d1dc626f6e6ca98cf6187042837c4c6ca1996f9.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package stream

import (
	"github.com/akazwz/vtcore/internal/ansi"
	"github.com/akazwz/vtcore/internal/charset"

	"github.com/akazwz/vtcore/internal/kitty"
	"github.com/akazwz/vtcore/internal/mode"
	"github.com/akazwz/vtcore/internal/mouse"
	"github.com/akazwz/vtcore/internal/osc"
	"github.com/akazwz/vtcore/internal/parser"
	"github.com/akazwz/vtcore/internal/report"
	"github.com/akazwz/vtcore/internal/sgr"
)

// Handler is called with the actions of a stream. Embed [Nop] to handle only
// some of them.
//
// Slices are only valid during the call. Numbers are as in the input: they can
// be 0 or larger than the screen.
type Handler interface {
	// Text. Runs are passed in one of the slice methods if possible, and
	// otherwise single characters to Print. PrintASCII has only bytes from
	// 0x20 to 0x7F.
	Print(cp uint32)
	PrintSlice(cps []uint32)
	PrintASCII(b []byte)
	PrintRepeat(n int)

	// Control characters.
	Bell()
	Backspace()
	HorizontalTab(n uint16)
	HorizontalTabBack(n uint16)
	Linefeed()
	CarriageReturn()
	Enquiry()
	InvokeCharset(bank charset.ActiveSlot, slot charset.Slot, locking bool)
	ConfigureCharset(slot charset.Slot, c charset.Charset)

	// The cursor. Rows and columns are from 1.
	CursorUp(n uint16)
	CursorDown(n uint16)
	CursorLeft(n uint16)
	CursorRight(n uint16)
	CursorCol(col uint16)
	CursorRow(row uint16)
	CursorColRelative(n uint16)
	CursorRowRelative(n uint16)
	CursorPos(row, col uint16)
	CursorStyle(s ansi.CursorStyle)
	SaveCursor()
	RestoreCursor()

	// Editing.
	EraseDisplay(e ansi.EraseDisplay, protected bool)
	EraseLine(e ansi.EraseLine, protected bool)
	EraseChars(n int)
	DeleteChars(n int)
	DeleteLines(n int)
	DeleteColumns(n int)
	InsertBlanks(n int)
	InsertLines(n int)
	InsertColumns(n int)
	ScrollUp(n int)
	ScrollDown(n int)
	Index()
	NextLine()
	ReverseIndex()
	BackIndex()
	ForwardIndex()
	Decaln()

	TabClearCurrent()
	TabClearAll()
	TabSet()
	TabReset()

	FullReset()
	SoftReset()

	// Modes.
	SetMode(m mode.Mode)
	ResetMode(m mode.Mode)
	SaveMode(m mode.Mode)
	RestoreMode(m mode.Mode)
	RequestMode(m mode.Mode)
	RequestUnknownMode(m mode.Tag)
	ModifyKeyFormat(f ansi.ModifyKeyFormat)
	// ModifyOtherKeysQuery is XTQMODKEYS for modifyOtherKeys.
	ModifyOtherKeysQuery()
	MouseShiftCapture(v bool)
	ProtectedMode(m ansi.ProtectedMode)
	ActiveStatusDisplay(d ansi.StatusDisplay)

	// Margins. 0 is a default.
	TopAndBottomMargin(top, bottom uint16)
	LeftAndRightMargin(left, right uint16)
	// LeftAndRightMarginAmbiguous is CSI s: it sets the margins if
	// EnableLeftAndRightMargin is set, and otherwise saves the cursor.
	LeftAndRightMarginAmbiguous()

	SetAttributes(a Attributes)

	// Reports and the window.
	SizeReport(r ansi.SizeReport)
	TitlePush(i uint16)
	TitlePop(i uint16)
	// ResizeWindow is a request. 0 keeps a dimension.
	ResizeWindow(rows, cols uint16)
	XTVersion()
	DeviceAttributes(r report.DARequest)
	// DeviceStatus has the ID to repeat in the reply to MemoryChecksum. It is 0
	// for others.
	DeviceStatus(r report.StatusRequest, id uint16)
	RequestChecksum(r report.ChecksumRequest)
	ChecksumExtension(f report.ChecksumFlags)

	KittyKeyboardQuery()
	KittyKeyboardPush(f kitty.Flags)
	KittyKeyboardPop(n uint16)
	KittyKeyboardSet(m kitty.SetMode, f kitty.Flags)

	// Strings. The slices of DCSHook are only valid during the call.
	DCSHook(d parser.DCS)
	DCSPut(c byte)
	DCSUnhook()
	APCStart()
	APCPut(b []byte)
	// APCEnd ends an APC for any reason. Only if terminated is true, it ended
	// with the string terminator. Otherwise it was canceled or aborted and must
	// be discarded.
	APCEnd(terminated bool)

	// Operating system commands.
	WindowTitle(s string) // valid UTF-8
	ReportPwd(url string)
	ShowDesktopNotification(title, body string)
	ProgressReport(r osc.ConEmuProgressReport)
	StartHyperlink(uri, id string)
	EndHyperlink()
	ClipboardContents(c osc.ClipboardContents)
	MouseShape(s mouse.Shape)
	MouseShapeReset()
	ColorOperation(c osc.ColorOperation)
	SemanticPrompt(p osc.SemanticPrompt)
	ProgramStatusQuery(q osc.ProgramStatusQuery)
	ProgramStatusReport(r osc.ProgramStatusReport)
	KittyColor(c osc.KittyColor)
	KittyClipboard(c osc.KittyClipboard)
	KittyDnd(c osc.KittyDnd)
	UnknownOSC(u osc.Unknown)
}

// RawHandler is a handler that gets the actions of the parser first. If it
// returns true, the stream ignores the action. A stream with such a handler is
// slower and can not be used for continuations.
type RawHandler interface {
	Handler

	// Raw is called with an action for a byte. The rest of the action is in
	// the parser, as described at [parser.Action].
	Raw(a parser.Action, c byte, p *parser.Parser) (skip bool)
}

// TextHandler is a handler that takes text with its control characters at
// once, so that it does not have to be called for each line.
type TextHandler interface {
	Handler

	// Text handles bytes up to the first ESC or byte above 0x7F, and returns
	// how many. It must be the same as PrintASCII for each run of bytes from
	// 0x20, and [ExecuteC0] for each of the others. It can also handle complete
	// characters in UTF-8, as PrintSlice. The first byte is one that it
	// handles.
	Text(b []byte) int

	// Lines is Text at the start of a line, which can begin with any byte but
	// ESC. It handles whole lines that it can print faster than Text and
	// PrintSlice, and returns 0 if there is none.
	Lines(b []byte) int
}

// Attributes are all attributes of a sequence as its parameters. The handler
// gets them together, so that work for each sequence is done only once.
type Attributes struct {
	Params    []uint16
	ParamsSep parser.SepList
}

// Parser returns a parser of the attributes.
func (a Attributes) Parser() sgr.Parser {
	return sgr.Parser{Params: a.Params, ParamsSep: a.ParamsSep}
}

// Nop is a handler that does nothing.
type Nop struct{}

var _ Handler = Nop{}

func (Nop) Print(uint32)                                         {}
func (Nop) PrintSlice([]uint32)                                  {}
func (Nop) PrintASCII([]byte)                                    {}
func (Nop) PrintRepeat(int)                                      {}
func (Nop) Bell()                                                {}
func (Nop) Backspace()                                           {}
func (Nop) HorizontalTab(uint16)                                 {}
func (Nop) HorizontalTabBack(uint16)                             {}
func (Nop) Linefeed()                                            {}
func (Nop) CarriageReturn()                                      {}
func (Nop) Enquiry()                                             {}
func (Nop) InvokeCharset(charset.ActiveSlot, charset.Slot, bool) {}
func (Nop) ConfigureCharset(charset.Slot, charset.Charset)       {}
func (Nop) CursorUp(uint16)                                      {}
func (Nop) CursorDown(uint16)                                    {}
func (Nop) CursorLeft(uint16)                                    {}
func (Nop) CursorRight(uint16)                                   {}
func (Nop) CursorCol(uint16)                                     {}
func (Nop) CursorRow(uint16)                                     {}
func (Nop) CursorColRelative(uint16)                             {}
func (Nop) CursorRowRelative(uint16)                             {}
func (Nop) CursorPos(uint16, uint16)                             {}
func (Nop) CursorStyle(ansi.CursorStyle)                         {}
func (Nop) SaveCursor()                                          {}
func (Nop) RestoreCursor()                                       {}
func (Nop) EraseDisplay(ansi.EraseDisplay, bool)                 {}
func (Nop) EraseLine(ansi.EraseLine, bool)                       {}
func (Nop) EraseChars(int)                                       {}
func (Nop) DeleteChars(int)                                      {}
func (Nop) DeleteLines(int)                                      {}
func (Nop) DeleteColumns(int)                                    {}
func (Nop) InsertBlanks(int)                                     {}
func (Nop) InsertLines(int)                                      {}
func (Nop) InsertColumns(int)                                    {}
func (Nop) ScrollUp(int)                                         {}
func (Nop) ScrollDown(int)                                       {}
func (Nop) Index()                                               {}
func (Nop) NextLine()                                            {}
func (Nop) ReverseIndex()                                        {}
func (Nop) BackIndex()                                           {}
func (Nop) ForwardIndex()                                        {}
func (Nop) Decaln()                                              {}
func (Nop) TabClearCurrent()                                     {}
func (Nop) TabClearAll()                                         {}
func (Nop) TabSet()                                              {}
func (Nop) TabReset()                                            {}
func (Nop) FullReset()                                           {}
func (Nop) SoftReset()                                           {}
func (Nop) SetMode(mode.Mode)                                    {}
func (Nop) ResetMode(mode.Mode)                                  {}
func (Nop) SaveMode(mode.Mode)                                   {}
func (Nop) RestoreMode(mode.Mode)                                {}
func (Nop) RequestMode(mode.Mode)                                {}
func (Nop) RequestUnknownMode(mode.Tag)                          {}
func (Nop) ModifyKeyFormat(ansi.ModifyKeyFormat)                 {}
func (Nop) ModifyOtherKeysQuery()                                {}
func (Nop) MouseShiftCapture(bool)                               {}
func (Nop) ProtectedMode(ansi.ProtectedMode)                     {}
func (Nop) ActiveStatusDisplay(ansi.StatusDisplay)               {}
func (Nop) TopAndBottomMargin(uint16, uint16)                    {}
func (Nop) LeftAndRightMargin(uint16, uint16)                    {}
func (Nop) LeftAndRightMarginAmbiguous()                         {}
func (Nop) SetAttributes(Attributes)                             {}
func (Nop) SizeReport(ansi.SizeReport)                           {}
func (Nop) TitlePush(uint16)                                     {}
func (Nop) TitlePop(uint16)                                      {}
func (Nop) ResizeWindow(uint16, uint16)                          {}
func (Nop) XTVersion()                                           {}
func (Nop) DeviceAttributes(report.DARequest)                    {}
func (Nop) DeviceStatus(report.StatusRequest, uint16)            {}
func (Nop) RequestChecksum(report.ChecksumRequest)               {}
func (Nop) ChecksumExtension(report.ChecksumFlags)               {}
func (Nop) KittyKeyboardQuery()                                  {}
func (Nop) KittyKeyboardPush(kitty.Flags)                        {}
func (Nop) KittyKeyboardPop(uint16)                              {}
func (Nop) KittyKeyboardSet(kitty.SetMode, kitty.Flags)          {}
func (Nop) DCSHook(parser.DCS)                                   {}
func (Nop) DCSPut(byte)                                          {}
func (Nop) DCSUnhook()                                           {}
func (Nop) APCStart()                                            {}
func (Nop) APCPut([]byte)                                        {}
func (Nop) APCEnd(bool)                                          {}
func (Nop) WindowTitle(string)                                   {}
func (Nop) ReportPwd(string)                                     {}
func (Nop) ShowDesktopNotification(string, string)               {}
func (Nop) ProgressReport(osc.ConEmuProgressReport)              {}
func (Nop) StartHyperlink(string, string)                        {}
func (Nop) EndHyperlink()                                        {}
func (Nop) ClipboardContents(osc.ClipboardContents)              {}
func (Nop) MouseShape(mouse.Shape)                               {}
func (Nop) MouseShapeReset()                                     {}
func (Nop) ColorOperation(osc.ColorOperation)                    {}
func (Nop) SemanticPrompt(osc.SemanticPrompt)                    {}
func (Nop) ProgramStatusQuery(osc.ProgramStatusQuery)            {}
func (Nop) ProgramStatusReport(osc.ProgramStatusReport)          {}
func (Nop) KittyColor(osc.KittyColor)                            {}
func (Nop) KittyClipboard(osc.KittyClipboard)                    {}
func (Nop) KittyDnd(osc.KittyDnd)                                {}
func (Nop) UnknownOSC(osc.Unknown)                               {}
