package glyph

import (
	"encoding/base64"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func parse(t *testing.T, s string) Request {
	t.Helper()
	p := NewCommandParser(1024 * 1024)
	for _, c := range []byte(s) {
		isErr(t, p.Feed(c), nil)
	}
	r, err := p.Complete()
	isErr(t, err, nil)
	return r
}

func parseErr(t *testing.T, s string) {
	t.Helper()
	p := NewCommandParser(1024 * 1024)
	isErr(t, p.FeedSlice([]byte(s)), nil)
	_, err := p.Complete()
	isErr(t, err, ErrInvalidFormat)
}

func number(t *testing.T, v uint32, ok bool, want uint32) {
	t.Helper()
	eq(t, ok, true)
	eq(t, v, want)
}

// zig: terminal/apc/glyph/request.zig: support command
func TestSupport(t *testing.T) { eq(t, parse(t, "s"), Request(Support{})) }

// zig: terminal/apc/glyph/request.zig: query command
func TestQuery(t *testing.T) {
	cp, ok := parse(t, "q;cp=E0A0").(Query).Codepoint()
	number(t, cp, ok, 0xE0A0)
}

// fields are the decoded options of a request.
func fields(t *testing.T, s string) (f string, payload string) {
	t.Helper()
	r := parse(t, s).(Register)
	add := func(name string, v any, ok bool) {
		if !ok {
			v = "-"
		}
		f += fmt.Sprint(name, "=", v, " ")
	}
	cp, ok := r.Codepoint()
	add("cp", cp, ok)
	format, ok := r.Format()
	add("fmt", format, ok)
	upm, ok := r.UnitsPerEm()
	add("upm", upm, ok)
	aw, ok := r.AdvanceWidth()
	add("aw", aw, ok)
	lh, ok := r.LineHeight()
	add("lh", lh, ok)
	width, ok := r.Width()
	add("width", width, ok)
	size, ok := r.Size()
	add("size", size, ok)
	h, v, ok := r.Align()
	add("align", []Align{h, v}, ok)
	pad, ok := r.Pad()
	add("pad", pad, ok)
	add("reply", r.Reply(), true)
	return strings.TrimSpace(f), r.Payload
}

func registered(t *testing.T, s, want, payload string) {
	t.Helper()
	f, p := fields(t, s)
	eq(t, f, want)
	eq(t, p, payload)
}

// The source checks only the options in the request.
//
// zig: terminal/apc/glyph/request.zig: register command with payload
func TestRegister(t *testing.T) {
	registered(t, "r;cp=e0a0;fmt=glyf;upm=1000;reply=2;QQ==",
		"cp=57504 fmt=0 upm=1000 aw=1000 lh=1000 width=1 size=0 align=[0 0] pad={0 0 0 0} reply=2", "QQ==")
}

// zig: terminal/apc/glyph/request.zig: register command with sizing and placement options
func TestRegisterSizing(t *testing.T) {
	registered(t, "r;cp=e0a0;upm=2048;aw=1024;lh=1536;width=2;size=contain;align=end,baseline;pad=0.1,0.2,0.3,0.4;QQ==",
		"cp=57504 fmt=0 upm=2048 aw=1024 lh=1536 width=2 size=2 align=[2 3] pad={0.1 0.2 0.3 0.4} reply=1", "QQ==")
}

// The defaults are not separate here. Without a codepoint there is none.
//
// zig: terminal/apc/glyph/request.zig: register option defaults
func TestRegisterOptionDefaults(t *testing.T) {
	registered(t, "r;;QQ==",
		"cp=- fmt=0 upm=1000 aw=1000 lh=1000 width=1 size=0 align=[0 0] pad={0 0 0 0} reply=1", "QQ==")
}

// zig: terminal/apc/glyph/request.zig: register command defaults
func TestRegisterDefaults(t *testing.T) {
	registered(t, "r;cp=e0a0;QQ==",
		"cp=57504 fmt=0 upm=1000 aw=1000 lh=1000 width=1 size=0 align=[0 0] pad={0 0 0 0} reply=1", "QQ==")
}

// zig: terminal/apc/glyph/request.zig: register command aw and lh default to upm
func TestRegisterUPM(t *testing.T) {
	r := parse(t, "r;cp=e0a0;upm=2048;QQ==").(Register)
	n, ok := r.AdvanceWidth()
	number(t, n, ok, 2048)
	n, ok = r.LineHeight()
	number(t, n, ok, 2048)
}

// zig: terminal/apc/glyph/request.zig: register command invalid sizing and placement options
func TestRegisterInvalid(t *testing.T) {
	registered(t, "r;cp=e0a0;width=3;size=invalid;align=center,middle;pad=0,1.2,0,0;QQ==",
		"cp=57504 fmt=0 upm=1000 aw=1000 lh=1000 width=- size=- align=- pad=- reply=1", "QQ==")
}

// zig: terminal/apc/glyph/request.zig: register command degenerate padding defaults to no padding
func TestRegisterDegeneratePad(t *testing.T) {
	p, ok := parse(t, "r;cp=e0a0;pad=0.4,0.2,0.6,0.1;QQ==").(Register).Pad()
	eq(t, ok, true)
	eq(t, p, Pad{})
}

// zig: terminal/apc/glyph/request.zig: register command invalid reply falls back to reply=1
func TestRegisterInvalidReply(t *testing.T) {
	eq(t, parse(t, "r;cp=e0a0;reply=9;QQ==").(Register).Reply(), ReplyAll)
}

// zig: terminal/apc/glyph/request.zig: register command duplicate options use the last value
func TestRegisterDuplicate(t *testing.T) {
	eq(t, parse(t, "r;cp=e0a0;reply=1;reply=2;QQ==").(Register).Reply(), ReplyFailures)
}

// zig: terminal/apc/glyph/request.zig: register command with invalid payload
func TestRegisterInvalidPayload(t *testing.T) {
	registered(t, "r;cp=e0a0;fmt=glyf;%%%not-base64%%%",
		"cp=57504 fmt=0 upm=1000 aw=1000 lh=1000 width=1 size=0 align=[0 0] pad={0 0 0 0} reply=1", "%%%not-base64%%%")
}

// zig: terminal/apc/glyph/request.zig: register command rejects missing payload separator
func TestRegisterNoPayload(t *testing.T) {
	for _, s := range []string{"r", "r;cp=e0a0", "r;foo"} {
		parseErr(t, s)
	}
}

const empty = "AAAAAAAAAAAAAA=="

// zig: terminal/apc/glyph/request.zig: register decodes glyf payload
func TestOutline(t *testing.T) {
	o, err := parse(t, "r;cp=e0a0;"+empty).(Register).Outline(noLimit)
	isErr(t, err, nil)
	eq(t, len(o.Points)+len(o.Contours), 0)
}

func outlineErr(t *testing.T, payload string, want error) {
	t.Helper()
	_, err := Register{Payload: payload}.Outline(maxGlyfAllocation)
	isErr(t, err, want)
}

// zig: terminal/apc/glyph/request.zig: register rejects malformed glyf payload
func TestOutlineMalformed(t *testing.T) { outlineErr(t, "%%%not-base64%%%", ErrMalformedPayload) }

// zig: terminal/apc/glyph/request.zig: register response without payload
func TestRegisterResponse(t *testing.T) {
	r := parse(t, "r;cp=E0A0;status=4;reason=out_of_namespace").(Register)
	cp, ok := r.Codepoint()
	number(t, cp, ok, 0xE0A0)
	eq(t, r.Payload, "reason=out_of_namespace")
}

// zig: terminal/apc/glyph/request.zig: clear command
func TestClear(t *testing.T) {
	c := parse(t, "c;cp=e0a0").(Clear)
	eq(t, c.HasCodepoint(), true)
	cp, ok := c.Codepoint()
	number(t, cp, ok, 0xE0A0)
}

// zig: terminal/apc/glyph/request.zig: clear command tracks malformed cp presence
func TestClearMalformed(t *testing.T) {
	for _, s := range []string{"c;cp=zz", "c;cp=", "c;cp=200000"} {
		c := parse(t, s).(Clear)
		eq(t, c.HasCodepoint(), true)
		_, ok := c.Codepoint()
		eq(t, ok, false)
	}
}

// zig: terminal/apc/glyph/request.zig: invalid command
func TestInvalid(t *testing.T) { parseErr(t, "x") }

func wire(t *testing.T, r Response, want string) {
	t.Helper()
	eq(t, string(r.Append(nil)), "\x1b_25a1;"+want+"\x1b\\")
}

// zig: terminal/apc/glyph/response.zig: support formats default to no advertised formats
func TestSupportDefault(t *testing.T) { eq(t, SupportResponse{}, SupportResponse{false, false, false}) }

// zig: terminal/apc/glyph/response.zig: response support formatWire
func TestSupportWire(t *testing.T) {
	wire(t, SupportResponse{Glyf: true, ColrV0: true}, "s;fmt=glyf,colrv0")
}

// zig: terminal/apc/glyph/response.zig: response support formatWire with no formats
func TestSupportWireNone(t *testing.T) { wire(t, SupportResponse{}, "s;fmt=") }

// zig: terminal/apc/glyph/response.zig: response query formatWire
func TestQueryWire(t *testing.T) {
	wire(t, QueryResponse{0xE0A0, Coverage{true, true}}, "q;cp=e0a0;status=system,glossary")
}

// zig: terminal/apc/glyph/response.zig: response query formatWire with no coverage
func TestQueryWireNone(t *testing.T) { wire(t, QueryResponse{Codepoint: 0xE0A0}, "q;cp=e0a0;status=") }

// zig: terminal/apc/glyph/response.zig: coverage parses comma-separated names
func TestCoverage(t *testing.T) {
	for s, want := range map[string]Coverage{
		"": {}, "system": {System: true}, "glossary": {Glossary: true},
		"system,glossary": {true, true}, "glossary,system": {true, true},
		"system,future": {System: true}, "future": {},
	} {
		eq(t, ParseCoverage(s), want)
	}
}

// zig: terminal/apc/glyph/response.zig: response register success formatWire
func TestRegisterWire(t *testing.T) {
	wire(t, RegisterResponse{Codepoint: 0xE0A0}, "r;cp=e0a0;status=0")
}

// zig: terminal/apc/glyph/response.zig: response register error formatWire
func TestRegisterWireError(t *testing.T) {
	wire(t, RegisterResponse{0xE0A0, StatusError, ReasonOutOfNamespace}, "r;cp=e0a0;status=1;reason=out_of_namespace")
}

// zig: terminal/apc/glyph/response.zig: response register arbitrary status formatWire
func TestRegisterWireStatus(t *testing.T) {
	wire(t, RegisterResponse{0xE0A0, 37, ReasonPayloadTooLarge}, "r;cp=e0a0;status=37;reason=payload_too_large")
}

// zig: terminal/apc/glyph/response.zig: register reason names
func TestReasons(t *testing.T) {
	eq(t, ReasonOutOfNamespace, "out_of_namespace")
	eq(t, ReasonCompositeUnsupported, "composite_unsupported")
	eq(t, ReasonHintingUnsupported, "hinting_unsupported")
	eq(t, ReasonMalformedPayload, "malformed_payload")
	eq(t, ReasonPayloadTooLarge, "payload_too_large")
	eq(t, reason("future_reason"), ";reason=future_reason")
}

// zig: terminal/apc/glyph/response.zig: response clear formatWire
func TestClearWire(t *testing.T) { wire(t, ClearResponse{}, "c;status=0") }

// zig: terminal/apc/glyph/response.zig: response clear error formatWire
func TestClearWireError(t *testing.T) {
	wire(t, ClearResponse{StatusError, ReasonOutOfNamespace}, "c;status=1;reason=out_of_namespace")
}

func execute(t *testing.T, g *Glossary, s string, want Response) {
	t.Helper()
	if got := Execute(g, parse(t, s)); got != want {
		t.Fatalf("%s: got %v, want %v", s, got, want)
	}
}

func (g *Glossary) has(cps ...uint32) bool { return slices.Equal(g.Codepoints(), cps) }

// zig: terminal/apc/glyph/execute.zig: execute register stores glyph and returns success
func TestExecRegister(t *testing.T) {
	var g Glossary
	execute(t, &g, "r;cp=e0a0;"+empty, RegisterResponse{Codepoint: 0xE0A0})
	eq(t, g.has(0xE0A0), true)
}

// zig: terminal/apc/glyph/execute.zig: execute register reply failures suppresses success
func TestExecRegisterFailures(t *testing.T) {
	var g Glossary
	execute(t, &g, "r;cp=e0a0;reply=2;"+empty, nil)
	eq(t, g.has(0xE0A0), true)
}

// zig: terminal/apc/glyph/execute.zig: execute register reply none suppresses failure
func TestExecRegisterNone(t *testing.T) {
	var g Glossary
	execute(t, &g, "r;cp=41;reply=0;%%%not-base64%%%", nil)
	eq(t, g.has(), true)
}

// zig: terminal/apc/glyph/execute.zig: execute register rejects non-PUA
func TestExecRegisterNamespace(t *testing.T) {
	var g Glossary
	execute(t, &g, "r;cp=41;"+empty, RegisterResponse{'A', StatusError, ReasonOutOfNamespace})
	eq(t, g.has(), true)
}

// zig: terminal/apc/glyph/execute.zig: execute register reports malformed payload
func TestExecRegisterMalformed(t *testing.T) {
	var g Glossary
	execute(t, &g, "r;cp=e0a0;%%%not-base64%%%", RegisterResponse{0xE0A0, StatusError, ReasonMalformedPayload})
	eq(t, g.has(), true)
}

// two has two glyphs.
func two(t *testing.T) *Glossary {
	g := &Glossary{}
	for _, cp := range []uint32{0xE0A0, 0xE0A1} {
		execute(t, g, fmt.Sprintf("r;cp=%x;%s", cp, empty), RegisterResponse{Codepoint: cp})
	}
	return g
}

// zig: terminal/apc/glyph/execute.zig: execute clear removes all glyphs
func TestExecClearAll(t *testing.T) {
	g := two(t)
	execute(t, g, "c", ClearResponse{})
	eq(t, g.has(), true)
}

// zig: terminal/apc/glyph/execute.zig: execute clear removes one glyph
func TestExecClear(t *testing.T) {
	g := two(t)
	execute(t, g, "c;cp=e0a0", ClearResponse{})
	eq(t, g.has(0xE0A1), true)
}

// zig: terminal/apc/glyph/execute.zig: execute clear rejects non-PUA
func TestExecClearNamespace(t *testing.T) {
	execute(t, &Glossary{}, "c;cp=41", ClearResponse{StatusError, ReasonOutOfNamespace})
}

// zig: terminal/apc/glyph/execute.zig: execute clear rejects malformed cp without clearing glossary
func TestExecClearMalformed(t *testing.T) {
	g := two(t)
	for _, s := range []string{"c;cp=zz", "c;cp=", "c;cp=200000"} {
		execute(t, g, s, ClearResponse{StatusError, ReasonMalformedPayload})
		eq(t, g.has(0xE0A0, 0xE0A1), true)
	}
}

// zig: terminal/apc/glyph/execute.zig: execute query reports no coverage
func TestExecQuery(t *testing.T) {
	execute(t, &Glossary{}, "q;cp=e0a0", QueryResponse{Codepoint: 0xE0A0})
}

// zig: terminal/apc/glyph/execute.zig: execute query reports glossary coverage
func TestExecQueryCovered(t *testing.T) {
	execute(t, two(t), "q;cp=e0a0", QueryResponse{0xE0A0, Coverage{Glossary: true}})
}

// zig: terminal/apc/glyph/execute.zig: execute query without cp returns no response
func TestExecQueryNoCodepoint(t *testing.T) { execute(t, &Glossary{}, "q;foo=bar", nil) }

func entry(t *testing.T, s string) (Entry, error) {
	t.Helper()
	return NewEntry(parse(t, s).(Register))
}

func fullEntry(t *testing.T) Entry {
	t.Helper()
	e, err := entry(t, "r;cp=e000;upm=2048;aw=1024;lh=1536;width=2;size=stretch;align=end,start;pad=0.1,0.2,0.3,0.4;AAEAZABkA4QDhAACAAABAQEB9P5wAyADhPzgAAA=")
	isErr(t, err, nil)
	return e
}

// zig: terminal/apc/glyph/Glossary.zig: Entry init decodes glyf payload and applies register fields
func TestNewEntry(t *testing.T) {
	e := fullEntry(t)
	eq(t, e.UnitsPerEm, 2048)
	eq(t, e.AdvanceWidth, 1024)
	eq(t, e.LineHeight, 1536)
	eq(t, e.Width, 2)
	eq(t, e.Constraint, Constraint{ConstraintStretch, AlignEnd, AlignStart, Pad{0.1, 0.2, 0.3, 0.4}})
	eq(t, len(e.Outline.Points), 3)
	eq(t, len(e.Outline.Contours), 1)
}

// zig: terminal/apc/glyph/Glossary.zig: Entry init rejects invalid register payload
func TestNewEntryMalformed(t *testing.T) {
	_, err := entry(t, "r;cp=e000;%%%not-base64%%%")
	isErr(t, err, ErrMalformedPayload)
}

// repeated has an outline with many points.
func repeated(t *testing.T, ends ...int) (Entry, error) {
	t.Helper()
	var values []any
	for _, e := range ends {
		values = append(values, e)
	}
	values = append(values, 0, run(ends[len(ends)-1]+1))
	return entry(t, "r;cp=e000;"+base64.StdEncoding.EncodeToString(glyf(len(ends), values...)))
}

// zig: terminal/apc/glyph/Glossary.zig: Entry init rejects glyf allocation over limit
func TestNewEntryTooLarge(t *testing.T) {
	_, err := repeated(t, 5461)
	isErr(t, err, ErrPayloadTooLarge)
}

// zig: terminal/apc/glyph/Glossary.zig: Entry init accepts largest glyf points allocation under limit
func TestNewEntryLargest(t *testing.T) {
	e, err := repeated(t, 0, 5460)
	isErr(t, err, nil)
	eq(t, len(e.Outline.Points), 5461)
	eq(t, len(e.Outline.Contours), 2)
}

// zig: terminal/apc/glyph/Glossary.zig: Glossary register overwrites and moves entry to newest position
func TestGlossaryOverwrite(t *testing.T) {
	var g Glossary
	for _, cp := range []uint32{0xE000, 0xE001, 0xE000} {
		isErr(t, g.Register(cp, fullEntry(t)), nil)
	}
	eq(t, g.has(0xE001, 0xE000), true)
}

// zig: terminal/apc/glyph/Glossary.zig: Glossary register evicts oldest entry
func TestGlossaryEvict(t *testing.T) {
	var g Glossary
	e := fullEntry(t)
	for i := range uint32(MaxEntries + 1) {
		isErr(t, g.Register(0xE000+i, e), nil)
	}
	eq(t, len(g.Codepoints()), MaxEntries)
	eq(t, len(g.entries), MaxEntries)
	for cp, want := range map[uint32]bool{0xE000: false, 0xE001: true, 0xE000 + MaxEntries: true} {
		_, ok := g.Get(cp)
		eq(t, ok, want)
	}
}

// zig: terminal/apc/glyph/Glossary.zig: Glossary register rejects non-PUA codepoint
func TestGlossaryNamespace(t *testing.T) {
	isErr(t, (&Glossary{}).Register('A', fullEntry(t)), ErrOutOfNamespace)
}

// zig: terminal/apc/glyph/Glossary.zig: Glossary delete removes one PUA slot and ignores empty PUA slot
func TestGlossaryDelete(t *testing.T) {
	var g Glossary
	isErr(t, g.Register(0xE000, fullEntry(t)), nil)
	isErr(t, g.Register(0xE001, fullEntry(t)), nil)
	for range 2 {
		isErr(t, g.Delete(0xE000), nil)
		eq(t, g.has(0xE001), true)
	}
}

// zig: terminal/apc/glyph/Glossary.zig: Glossary delete rejects non-PUA codepoint
func TestGlossaryDeleteNamespace(t *testing.T) {
	var g Glossary
	isErr(t, g.Register(0xE000, fullEntry(t)), nil)
	isErr(t, g.Delete('A'), ErrOutOfNamespace)
	eq(t, g.has(0xE000), true)
}

// zig: terminal/apc/glyph/Glossary.zig: Glossary clearAndFree removes all slots and remains reusable
func TestGlossaryClear(t *testing.T) {
	var g Glossary
	isErr(t, g.Register(0xE000, fullEntry(t)), nil)
	isErr(t, g.Register(0xE001, fullEntry(t)), nil)
	g.Clear()
	eq(t, g.has(), true)
	isErr(t, g.Register(0xE002, fullEntry(t)), nil)
	eq(t, g.has(0xE002), true)
}

// zig: terminal/apc/glyph/Glossary.zig: Glossary contains reports registered slots
func TestGlossaryGet(t *testing.T) {
	var g Glossary
	_, ok := g.Get(0xE000)
	eq(t, ok, false)
	isErr(t, g.Register(0xE000, fullEntry(t)), nil)
	e, ok := g.Get(0xE000)
	eq(t, ok, true)
	eq(t, e.Width, 2)
	_, ok = g.Get(0xE001)
	eq(t, ok, false)
}

// The rest is not from Ghostty.

func TestParser(t *testing.T) {
	for _, s := range []string{"", "ss", "q", "x;", "r;", ";s", "qx"} {
		if len(s) == 1 {
			parse(t, s)
			continue
		}
		parseErr(t, s)
	}
	parse(t, "s;anything")
	p := NewCommandParser(3)
	isErr(t, p.FeedSlice([]byte("q;c")), nil)
	isErr(t, p.Feed('p'), ErrTooLong)
	isErr(t, p.FeedSlice([]byte("pp")), ErrTooLong)
}

func TestOptions(t *testing.T) {
	for s, want := range map[string]uint32{
		"q;cp=0": 0, "q;cp=1FFFFF": 0x1FFFFF, "q;x;cp=41;y=": 0x41, "q;cp=1;cp=2": 2, "q;cp=+41": 0x41,
	} {
		cp, ok := parse(t, s).(Query).Codepoint()
		number(t, cp, ok, want)
	}
	for _, s := range []string{"q;", "q;cp", "q;CP=1", "q; cp=1", "q;cp=200000", "q;cp=0x41", "q;cp=1;cp=", "q;xcp=1", "q;cp==1"} {
		_, ok := parse(t, s).(Query).Codepoint()
		eq(t, ok, false)
	}
	eq(t, parse(t, "c;cp").(Clear).HasCodepoint(), false)
	eq(t, parse(t, "c").(Clear).HasCodepoint(), false)
	for opts, want := range map[string]string{
		"fmt=colrv0;size=advance;align=start,end;reply=0;width=1":           "cp=- fmt=1 upm=1000 aw=1000 lh=1000 width=1 size=1 align=[1 2] pad={0 0 0 0} reply=0",
		"fmt=colrv1;size=cover;align=center,center;reply=;width=":           "cp=- fmt=2 upm=1000 aw=1000 lh=1000 width=- size=3 align=[0 0] pad={0 0 0 0} reply=1",
		"fmt=x;size=;align=start;pad=0,0,0":                                 "cp=- fmt=- upm=1000 aw=1000 lh=1000 width=1 size=- align=- pad=- reply=1",
		"upm=x;aw=5;align=baseline,start;pad=0,0,0,0,0":                     "cp=- fmt=0 upm=- aw=5 lh=- width=1 size=0 align=- pad=- reply=1",
		"upm=4294967295;aw=x;lh=-1;align=start,end,end;pad=x,0,0,0":         "cp=- fmt=0 upm=4294967295 aw=- lh=- width=1 size=0 align=- pad=- reply=1",
		"upm=4294967296;aw=0;lh=1;align=end,baseline;pad=0.5,0.25,0.25,0.5": "cp=- fmt=0 upm=- aw=0 lh=1 width=1 size=0 align=[2 3] pad={0.5 0.25 0.25 0.5} reply=1",
		"pad=0.5,0,0.5,0":                   "cp=- fmt=0 upm=1000 aw=1000 lh=1000 width=1 size=0 align=[0 0] pad={0 0 0 0} reply=1",
		"pad=0,0.5,0,0.5":                   "cp=- fmt=0 upm=1000 aw=1000 lh=1000 width=1 size=0 align=[0 0] pad={0 0 0 0} reply=1",
		"size=height;size=stretch;reply=00": "cp=- fmt=0 upm=1000 aw=1000 lh=1000 width=1 size=4 align=[0 0] pad={0 0 0 0} reply=1",
	} {
		registered(t, "r;"+opts+";", want, "")
	}
}

func TestOutlineErrors(t *testing.T) {
	enc := base64.StdEncoding.EncodeToString
	for s, want := range map[string]error{
		"": ErrMalformedPayload, "AAAA": ErrMalformedPayload, "====": ErrMalformedPayload, "A===": ErrMalformedPayload,
		"AAAAAAAAAAAAAA": ErrMalformedPayload, "AAAAAAAAAAAAAB==": ErrMalformedPayload,
		"AAAAAAA\nAAAAAAA\n====": ErrMalformedPayload, "AAAAAAAA\r\nAAAAAAAA==": ErrMalformedPayload,
		enc(glyf(-1)): ErrCompositeUnsupported, enc(glyf(0, 1)): ErrHintingUnsupported,
		enc(glyf(1, 5461, 0, run(5462))): ErrPayloadTooLarge,
		enc(make([]byte, maxPayload)):    nil, enc(make([]byte, maxPayload+1)): ErrPayloadTooLarge,
		strings.Repeat("*", maxPayload/3*4+8): ErrPayloadTooLarge, strings.Repeat("*", 8): ErrMalformedPayload,
	} {
		_, err := Register{Payload: s}.Outline(maxGlyfAllocation)
		if err != want {
			t.Errorf("%.30q: got %v, want %v", s, err, want)
		}
	}
}

func TestNewEntryOptions(t *testing.T) {
	for opts, want := range map[string]error{
		"": nil, "upm=x;aw=1;lh=1": ErrInvalidOptions, "upm=1;aw=x": ErrInvalidOptions, "upm=0": ErrInvalidOptions, "aw=0": ErrInvalidOptions, "lh=0": ErrInvalidOptions, "upm=x": ErrInvalidOptions,
		"upm=0;aw=1;lh=1": ErrInvalidOptions, "aw=x": ErrInvalidOptions, "lh=x": ErrInvalidOptions, "width=3": ErrInvalidOptions,
		"size=x": ErrInvalidOptions, "align=x": ErrInvalidOptions, "pad=x": ErrInvalidOptions, "fmt=x": ErrInvalidOptions,
		"fmt=colrv0": ErrUnsupportedFormat, "fmt=colrv1": ErrUnsupportedFormat, "fmt=glyf": nil,
	} {
		_, err := entry(t, "r;cp=e000;"+opts+";"+empty)
		if err != want {
			t.Errorf("%s: got %v, want %v", opts, err, want)
		}
	}
	for s, want := range map[string]ConstraintSize{
		"height": ConstraintNone, "advance": ConstraintNone, "contain": ConstraintCover, "cover": ConstraintCover, "stretch": ConstraintStretch,
	} {
		e, err := entry(t, "r;size="+s+";align=center,baseline;"+empty)
		isErr(t, err, nil)
		eq(t, e.Constraint, Constraint{Size: want, AlignVertical: AlignStart})
	}
}

func TestConstants(t *testing.T) {
	eq(t, maxPayload, 65536)
	eq(t, maxGlyfAllocation, 65536)
	eq(t, MaxEntries, 1024)
}

func TestPrivateUse(t *testing.T) {
	for cp, want := range map[uint32]bool{
		0xDFFF: false, 0xE000: true, 0xF8FF: true, 0xF900: false, 0xEFFFF: false, 0xF0000: true, 0xFFFFD: true,
		0xFFFFE: false, 0xFFFFF: false, 0x100000: true, 0x10FFFD: true, 0x10FFFE: false,
	} {
		eq(t, isPrivateUse(cp), want)
	}
}

func TestExecErrors(t *testing.T) {
	enc := base64.StdEncoding.EncodeToString
	for s, want := range map[string]RegisterResponse{
		"r;;" + empty:                                   {0, StatusError, ReasonMalformedPayload},
		"r;cp=zz;" + empty:                              {0, StatusError, ReasonMalformedPayload},
		"r;cp=e000;fmt=colrv0;" + empty:                 {0xE000, StatusError, ReasonMalformedPayload},
		"r;cp=e000;upm=0;reply=2;" + empty:              {0xE000, StatusError, ReasonMalformedPayload},
		"r;cp=e000;" + enc(glyf(-1)):                    {0xE000, StatusError, ReasonCompositeUnsupported},
		"r;cp=e000;" + enc(glyf(0, 1)):                  {0xE000, StatusError, ReasonHintingUnsupported},
		"r;cp=e000;" + enc(glyf(1, 5461, 0, run(5462))): {0xE000, StatusError, ReasonPayloadTooLarge},
		// The payload is decoded before the codepoint is checked.
		"r;cp=41;" + enc(glyf(-1)): {'A', StatusError, ReasonCompositeUnsupported},
	} {
		var g Glossary
		execute(t, &g, s, want)
		eq(t, g.has(), true)
	}
	execute(t, &Glossary{}, "s", SupportResponse{Glyf: true})
	execute(t, &Glossary{}, "r;cp=e000;reply=0;"+empty, nil)
	// An error keeps the old glyph.
	g := two(t)
	execute(t, g, "r;cp=e0a0;*", RegisterResponse{0xE0A0, StatusError, ReasonMalformedPayload})
	eq(t, g.has(0xE0A0, 0xE0A1), true)
	wire(t, SupportResponse{ColrV1: true}, "s;fmt=colrv1")
	wire(t, QueryResponse{0xE0A0, Coverage{Glossary: true}}, "q;cp=e0a0;status=glossary")
}
