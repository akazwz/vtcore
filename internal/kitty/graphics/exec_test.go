package graphics

import (
	"encoding/base64"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/akazwz/vtcore/internal/point"
)

const red = "a=t,f=24,s=1,v=1,i=1;/wAA"

// zig: terminal/kitty/graphics_exec.zig: kittygfx query validates image data
func TestExecQueryInvalid(t *testing.T) {
	tm := newTerm(t, 5, 5)
	r, ok := Execute(tm, Command{
		Control: Query{Transmission{Identifiers: Identifiers{ImageID: 31}, Format: RGB, Width: 1, Height: 1}},
		Data:    []byte{0, 0},
	})
	is(t, ok, true)
	is(t, r, Response{ID: 31, Message: "EINVAL: invalid data"})
	tm.counts(0, 0)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx valid query does not replace or store image
func TestExecQuery(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok("a=t,f=24,s=1,v=1,i=31;/wAA", "a=q,f=24,s=1,v=1,i=31;AAAA")
	tm.counts(1, 0)
	tm.data(31, 255, 0, 0)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx image id and number are mutually exclusive for every action
func TestExecExclusive(t *testing.T) {
	tm := newTerm(t, 5, 5)
	const message = "EINVAL: image ID and number are mutually exclusive"
	for _, s := range []string{
		"a=q,f=24,s=1,v=1,i=1,I=2,p=3;AAAA", "a=t,f=24,s=1,v=1,i=1,I=2,p=3;AAAA",
		"a=T,f=24,s=1,v=1,i=1,I=2,p=3;AAAA", "a=p,i=1,I=2,p=3", "a=d,d=a,i=1,I=2,p=3",
		"a=f,i=1,I=2,p=3;AAAA", "a=a,i=1,I=2,p=3", "a=c,i=1,I=2,p=3",
	} {
		r := tm.fails(s, message)
		is(t, string(r.Append(nil)), "\x1b_Gi=1,I=2,p=3;"+message+"\x1b\\")
	}
	tm.counts(0, 0)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx conflicting identifiers are rejected before mutation
func TestExecExclusiveNoChange(t *testing.T) {
	const message = "EINVAL: image ID and number are mutually exclusive"
	tm := newTerm(t, 5, 5)
	tm.ok(red)
	r, ok := Execute(tm, Command{Control: Display{Identifiers: Identifiers{1, 2, 7}, KeepCursor: true}})
	is(t, ok, true)
	is(t, r, Response{ID: 1, ImageNumber: 2, PlacementID: 7, Message: message})
	tm.counts(1, 0)
	tm.ok("a=p,i=1,p=7,C=1")
	tm.counts(1, 1)
	tm.fails("a=d,d=i,i=1,I=2,p=7", message)
	tm.counts(1, 1)
	tm.none("a=d,d=i,i=1,I=2,p=7,q=2")
	tm.counts(1, 1)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx chunked success response uses initial identifiers
func TestExecChunkedResponse(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.none("a=t,f=24,s=1,v=2,I=93,p=7,m=1;AAAA")
	r := tm.ok("m=0;AAAA")
	is(t, r, Response{ID: 1, ImageNumber: 93, PlacementID: 7})
	is(t, string(r.Append(nil)), "\x1b_Gi=1,I=93,p=7;OK\x1b\\")
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx chunked error response uses initial identifiers
func TestExecChunkedError(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.none("a=t,f=24,s=1,v=1,i=41,p=7,m=1;AA==")
	r := tm.fails("m=0;AA==", "EINVAL: invalid data")
	is(t, r.ID, 41)
	is(t, r.PlacementID, 7)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx more chunks with q=1
func TestExecChunksQuiet(t *testing.T) {
	newTerm(t, 5, 5).none("a=T,f=24,t=d,i=1,s=1,v=2,c=10,r=1,m=1,q=1;////", "m=0;////")
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx more chunks with q=0
func TestExecChunksNotQuiet(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.none("a=t,f=24,t=d,s=1,v=2,c=10,r=1,m=1,i=1,q=0;////")
	tm.ok("m=0;////")
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx more chunks with chunk increasing q
func TestExecChunksQuieter(t *testing.T) {
	newTerm(t, 5, 5).none("a=t,f=24,t=d,s=1,v=2,c=10,r=1,m=1,i=1,q=0;////", "m=0,q=1;////")
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx delete aborts chunked image load
func TestExecDeleteAborts(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.none("a=t,f=24,s=1,v=2,i=1,m=1;AAAA")
	expect(t, tm.loading != nil)
	tm.none("a=d")
	expect(t, tm.loading == nil)
	tm.none("a=t,f=24,s=1,v=2,i=1,m=1;AAAA")
	tm.ok("m=0;AAAA")
	is(t, tm.images[1].Data.Len(), 6)
}

// limited returns a terminal whose images can have 8 bytes.
func limited(t *testing.T) *term {
	tm := newTerm(t, 5, 5)
	tm.SetLimit(tm.l, 8)
	return tm
}

const noMemory = "ENOMEM: out of memory"

// zig: terminal/kitty/graphics_exec.zig: kittygfx chunked load past the storage limit is abandoned
func TestExecChunksPastLimit(t *testing.T) {
	tm := limited(t)
	tm.none("a=t,f=24,s=1,v=3,i=1,m=1;AAAA", "m=1;AAAA")
	is(t, len(tm.loading.data), 6)
	tm.fails("m=1;AAAA", noMemory)
	expect(t, tm.loading == nil)
	tm.counts(0, 0)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx chunked animation frame past the storage limit is abandoned
func TestExecFrameChunksPastLimit(t *testing.T) {
	tm := limited(t)
	tm.ok("a=t,f=24,s=1,v=1,i=1;AAAA")
	tm.none("a=f,f=24,s=1,v=1,i=1,m=1;AAAA")
	expect(t, tm.loading != nil)
	tm.fails("m=1;AAAAAAAAAAAA", noMemory)
	expect(t, tm.loading == nil)
	tm.counts(1, 0)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx first chunk past the storage limit is rejected
func TestExecFirstChunkPastLimit(t *testing.T) {
	tm := limited(t)
	tm.fails("a=t,f=24,s=1,v=3,i=1,m=1;AAAAAAAAAAAA", noMemory)
	expect(t, tm.loading == nil)
	tm.counts(0, 0)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx first animation frame chunk past the storage limit is rejected
func TestExecFirstFrameChunkPastLimit(t *testing.T) {
	tm := limited(t)
	tm.ok("a=t,f=24,s=1,v=1,i=1;AAAA")
	tm.fails("a=f,f=24,s=1,v=1,i=1,m=1;AAAAAAAAAAAA", noMemory)
	expect(t, tm.loading == nil)
	tm.counts(1, 0)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx replacing chunked load past the storage limit is abandoned
func TestExecReplacingChunksPastLimit(t *testing.T) {
	tm := limited(t)
	tm.ok("a=t,f=24,s=1,v=1,i=1;AAAA")
	tm.none("a=t,f=24,s=1,v=3,i=1,m=1;AAAA")
	tm.counts(1, 0)
	tm.fails("m=1;AAAAAAAA", noMemory)
	expect(t, tm.loading == nil)
	tm.counts(0, 0)
}

func (t *term) file(data ...byte) string {
	t.Limits.File = true
	return base64.StdEncoding.EncodeToString([]byte(file(t.t, "image.data", data)))
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx non-direct transmission abandons chunked image load
func TestExecFileAbandons(t *testing.T) {
	tm := newTerm(t, 5, 5)
	payload := tm.file(1, 2, 3)
	tm.none("a=t,f=24,s=1,v=2,i=1,m=1;AAAA")
	expect(t, tm.loading != nil)
	is(t, tm.ok("a=t,t=f,f=24,s=1,v=1,i=2;"+payload).ID, 2)
	expect(t, tm.loading == nil)
	tm.counts(1, 0)
	tm.data(2, 1, 2, 3)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx uppercase id delete preserves image when placement does not match
func TestExecDeleteNoMatch(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok("a=t,f=24,s=1,v=1,i=1;AAAA")
	tm.none("a=d,d=I,i=1,p=7")
	tm.counts(1, 0)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx default format is rgba
func TestExecDefaultFormat(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok("a=t,t=d,i=1,s=1,v=2,c=10,r=1;///////////")
	is(t, tm.images[1].Format, RGBA)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx test valid u32 (expect invalid image ID)
func TestExecUint32(t *testing.T) {
	newTerm(t, 5, 5).fails("a=p,i=4294967295", "ENOENT: image not found")
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx test valid i32 (expect invalid image ID)
func TestExecInt32(t *testing.T) {
	newTerm(t, 5, 5).fails("a=p,i=1,z=-2147483648", "ENOENT: image not found")
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx no response with no image ID or number
func TestExecNoID(t *testing.T) {
	newTerm(t, 5, 5).none("a=t,f=24,t=d,s=1,v=2,c=10,r=1,i=0,I=0;////////")
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx no response with no image ID or number load and display
func TestExecNoIDDisplay(t *testing.T) {
	newTerm(t, 5, 5).none("a=T,f=24,t=d,s=1,v=2,c=10,r=1,i=0,I=0;////////")
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx retransmit same id gets fresh image generation
func TestExecRetransmitGeneration(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok("a=t,t=d,f=24,i=1,s=1,v=2;////////")
	g := tm.images[1].Generation
	expect(t, g > 0)
	is(t, tm.generation, g)
	tm.ok("a=t,t=d,f=24,i=1,s=1,v=2;AAAAAAAA")
	expect(t, tm.images[1].Generation > g)
	is(t, tm.generation, tm.images[1].Generation)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx retransmit same id removes existing placements
func TestExecRetransmitPlacements(t *testing.T) {
	tm := newTerm(t, 5, 5)
	pins := tm.pins()
	tm.ok("a=T,t=d,f=24,i=1,s=1,v=2,C=1;////////", "a=p,i=1,C=1", "a=p,i=1,p=7,C=1")
	tm.after(1, 3, pins)
	tm.ok("a=t,t=d,f=24,i=1,s=1,v=2;AAAAAAAA")
	tm.after(1, 0, pins)
	tm.ok("a=T,t=d,f=24,i=1,s=1,v=2,C=1;////////", "a=T,t=d,f=24,i=1,s=1,v=2,C=1;AAAAAAAA")
	tm.after(1, 1, pins)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx chunked retransmit same id keeps image until it ends
func TestExecRetransmitChunked(t *testing.T) {
	for end, n := range map[string]int{"m=0;AAAAAAAAAAAA": 12, "m=0;AA==": 0, "a=d,d=I,i=2": 0} {
		tm := newTerm(t, 5, 5)
		pins := tm.pins()
		tm.ok("a=T,t=d,f=24,i=1,s=1,v=2,C=1;////////")
		g := tm.generation
		tm.none("a=t,f=24,s=1,v=4,m=1,i=1;AAAA")
		expect(t, tm.loading != nil)
		is(t, tm.images[1].Data.Len(), 6)
		tm.counts(1, 1)
		is(t, tm.generation, g)

		tm.run(end)
		expect(t, tm.loading == nil)
		if n == 0 {
			tm.after(0, 0, pins)
		} else {
			tm.after(1, 0, pins)
			is(t, tm.images[1].Data.Len(), n)
		}
	}
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx delete then retransmit same id gets fresh generation
func TestExecDeleteRetransmit(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok("a=T,t=d,f=24,i=1,s=1,v=2,c=1,r=1;////////")
	g := tm.images[1].Generation
	tm.none("a=d,d=A")
	tm.counts(0, 0)
	deleted := tm.generation
	expect(t, deleted > g)
	tm.ok("a=t,t=d,f=24,i=1,s=1,v=2;////////")
	expect(t, tm.images[1].Generation > deleted)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx display clamps cell offsets
func TestExecOffsets(t *testing.T) {
	tm := newTermPx(t, 5, 5, 50, 100)
	tm.ok("a=T,t=d,f=24,i=1,s=1,v=1,c=2,r=1,X=99,Y=99,C=1;AAAA")
	p := tm.placements[internal(1, 0)]
	is(t, p.OffsetX, 9)
	is(t, p.OffsetY, 19)
	sizeOf(t, tm, p, 1, 1, 11, 1)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx placement bounds cursor movement for untrusted dimensions
func TestExecCursorBounds(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok("a=T,t=d,f=24,i=1,s=1,v=1,c=4294967295,r=4294967295;////")
	tm.counts(1, 1)
	is(t, tm.l.TotalRows(), 10)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx placement moves cursor past a tall image
func TestExecCursorTall(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok("a=t,t=d,f=24,i=1,s=1,v=1;////", "a=p,i=1,p=1,c=5,r=8", "a=p,i=1,p=2,C=1")
	is(t, tm.where(point.Screen, 1, 2).Y, tm.where(point.Screen, 1, 1).Y+8)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx unknown format responds with EINVAL
func TestExecUnknownFormat(t *testing.T) {
	tm := newTerm(t, 5, 5)
	is(t, tm.fails("a=t,f=42,t=d,i=31,s=1,v=1;AAAA", "EINVAL: unsupported format").ID, 31)
	tm.counts(0, 0)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx unknown format on query responds with EINVAL
func TestExecUnknownFormatQuery(t *testing.T) {
	r := newTerm(t, 5, 5).fails("a=q,f=42,t=d,i=31,s=1,v=1;AAAA", "EINVAL: unsupported format")
	is(t, r.ID, 31)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx zero format is rgba
func TestExecZeroFormat(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok("a=t,f=0,t=d,i=1,s=1,v=2,c=10,r=1;///////////")
	is(t, tm.images[1].Format, RGBA)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx unknown format with q=3 has no response
func TestExecUnknownFormatQuiet(t *testing.T) {
	newTerm(t, 5, 5).none("a=t,f=42,t=d,i=31,q=3,s=1,v=1;AAAA")
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx out of range display keys are tolerated
func TestExecDisplayKeys(t *testing.T) {
	tm := newTerm(t, 5, 5)
	is(t, tm.ok("a=T,f=24,t=d,i=31,s=1,v=1,C=2,U=2;AAAA").ID, 31)
	is(t, tm.placements[internal(31, 0)].Virtual(), true)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx number-based transmission assigns smallest free id
func TestExecNumbers(t *testing.T) {
	tm := newTerm(t, 5, 5)
	is(t, tm.ok("a=t,f=24,s=1,v=1,I=42;/wAA"), Response{ID: 1, ImageNumber: 42})
	tm.ok("a=t,f=24,s=1,v=1,i=2;/wAA")
	is(t, tm.ok("a=t,f=24,s=1,v=1,I=43;/wAA").ID, 3)
	tm.none("a=d,d=I,i=1")
	is(t, tm.ok("a=t,f=24,s=1,v=1,I=44;/wAA").ID, 1)
	tm.counts(3, 0)
	is(t, tm.images[1].Number, 44)
	is(t, tm.images[2].Number, 0)
	is(t, tm.images[3].Number, 43)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx number-based id assignment does not replace client image
func TestExecNumberKeeps(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok("a=t,f=24,s=1,v=1,i=2147483647;/wAA", "a=p,i=2147483647,C=1")
	is(t, tm.ok("a=t,f=24,s=1,v=1,I=42;AAD/").ID, 1)
	tm.counts(2, 1)
	tm.data(2147483647, 255, 0, 0)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx implicit id assignment does not replace client image
func TestExecImplicitKeeps(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok("a=t,f=24,s=1,v=1,i=2147483647;/wAA", "a=p,i=2147483647,C=1")
	tm.none("a=t,f=24,s=1,v=1;AAD/")
	tm.counts(2, 1)
	tm.data(2147483647, 255, 0, 0)
	is(t, tm.images[2147483648].ImplicitID, true)
	tm.data(2147483648, 0, 0, 255)
}

const (
	img1 = "a=t,f=24,s=1,v=1,i=1;AAAA"
	img2 = "a=t,f=24,s=1,v=1,i=2;AAAA"
)

// zig: terminal/kitty/graphics_exec.zig: kittygfx relative placement with missing parent image
func TestExecNoParentImage(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(img1)
	tm.fails("a=p,i=1,p=1,P=42,Q=1,H=2,V=2", "ENOPARENT: parent image not found")
	tm.counts(1, 0)
	is(t, tm.x, 0)
	is(t, tm.y, 0)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx relative placement with missing parent placement
func TestExecNoParentPlacement(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(img1, img2)
	tm.fails("a=p,i=1,P=2", "ENOPARENT: parent placement not found")
	tm.ok("a=p,i=2,p=1,C=1")
	tm.fails("a=p,i=1,P=2,Q=9", "ENOPARENT: parent placement not found")
	tm.counts(2, 1)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx relative placement cannot parent itself
func TestExecSelfParent(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(img1, "a=p,i=1,p=1,C=1")
	for _, s := range []string{"a=p,i=1,p=1,P=1,Q=1", "a=p,i=1,p=1,P=1"} {
		tm.fails(s, "EINVAL: placement cannot be its own parent")
	}
	expect(t, tm.placed(1, 1).Pin != nil)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx relative placement cycle
func TestExecCycle(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(img1, "a=p,i=1,p=1,C=1", "a=p,i=1,p=2,P=1,Q=1")
	tm.fails("a=p,i=1,p=1,P=1,Q=2", "ECYCLE: parent chain creates a cycle")
	expect(t, tm.placed(1, 1).Pin != nil)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx relative placement chain depth limit
func TestExecDepth(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(img1, "a=p,i=1,p=1,C=1")
	for id := 2; id < 10; id++ {
		tm.ok(fmt.Sprintf("a=p,i=1,p=%d,P=1,Q=%d", id, id-1))
	}
	tm.fails("a=p,i=1,p=10,P=1,Q=9", "ETOODEEP: parent chain too deep")
	tm.counts(1, 9)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx relative placement does not move cursor
func TestExecRelativeCursor(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(img1, "a=p,i=1,p=1,C=1", "a=p,i=1,p=2,P=1,Q=1,H=3,V=2,c=2,r=2")
	is(t, tm.x, 0)
	is(t, tm.y, 0)
	is(t, *tm.placed(1, 2).Relative, Relative{external(1, 1), 3, 2})
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx virtual placement with parent rejected before image lookup
func TestExecVirtualParent(t *testing.T) {
	newTerm(t, 5, 5).fails("a=p,i=42,U=1,P=1", "EINVAL: virtual placement cannot refer to a parent")
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx deleting a parent deletes relative placements transitively
func TestExecDeleteParent(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(img1, "a=p,i=1,p=1,C=1", "a=p,i=1,p=2,P=1,Q=1", "a=p,i=1,p=3,P=1,Q=2")
	tm.counts(1, 3)
	tm.none("a=d,d=i,i=1,p=2")
	tm.counts(1, 1)
	tm.placed(1, 1)
	tm.none("a=d,d=i,i=1,p=1")
	tm.counts(1, 0)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx retransmitting parent image deletes relative placements
func TestExecRetransmitParent(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(img1, img2, "a=p,i=1,p=1,C=1", "a=p,i=2,p=1,P=1,Q=1")
	tm.counts(2, 2)
	tm.ok(img1)
	tm.counts(1, 0)
	expect(t, !has(tm.images, 2))
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx relative placement parent fallback picks lowest external id
func TestExecParentFallback(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(img1, img2, "a=p,i=1,p=7,C=1", "a=p,i=1,p=3,C=1", "a=p,i=2,P=1")
	is(t, tm.placements[internal(2, 0)].Relative.Parent, external(1, 3))
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx relative placement with pruned parent is ENOPARENT
func TestExecPrunedParent(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(img1, "a=p,i=1,p=1,C=1")
	tm.placed(1, 1).Pin.Garbage = true
	tm.fails("a=p,i=1,p=2,P=1,Q=1", "ENOPARENT: parent placement not found")
	tm.counts(1, 0)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx uppercase delete frees image of cascaded placements
func TestExecDeleteCascade(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(img1, "a=p,i=1,p=1,C=1", "a=p,i=1,p=2,P=1,Q=1")
	tm.none("a=d,d=I,i=1,p=1")
	tm.counts(0, 0)
}

func (t *term) anim() *Animation { return t.images[1].Animation }

// zig: terminal/kitty/graphics_exec.zig: kittygfx animation: new frame with default gap responds with frame number
func TestExecFrame(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(red)
	r := tm.ok("a=f,i=1,f=24,s=1,v=1;AAD/")
	is(t, r, Response{ID: 1, Frame: 2})
	is(t, string(r.Append(nil)), "\x1b_Gi=1,r=2;OK\x1b\\")
	is(t, tm.images[1].Format, RGBA)
	tm.data(1, 255, 0, 0, 255)
	is(t, tm.anim().FrameCount(), 2)
	is(t, tm.anim().RootGap, 0)
	tm.gap(0, 40)
	tm.frame(0, 0, 0, 255, 255)
	b, _ := tm.images[1].RenderData().Bytes()
	pixels(t, b, 255, 0, 0, 255)
	is(t, tm.totalBytes, 8)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx animation: frame gap normalization on create
func TestExecFrameGap(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(red, "a=f,i=1,f=24,s=1,v=1,z=100;AAD/", "a=f,i=1,f=24,s=1,v=1,z=-5;AAD/")
	tm.gap(0, 100)
	tm.gap(1, 0)
}

const white2 = "a=t,f=24,s=2,v=1,i=1;////////"

// zig: terminal/kitty/graphics_exec.zig: kittygfx animation: background fill and offset composition
func TestExecFrameBackground(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(white2, "a=f,i=1,f=24,s=1,v=1,x=1,Y=4278190335;////")
	tm.frame(0, 255, 0, 0, 255, 255, 255, 255, 255)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx animation: create from base frame with overwrite
func TestExecFrameBase(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(red, "a=f,i=1,f=32,s=1,v=1,c=1,X=1;AAD/gA==")
	tm.frame(0, 0, 0, 255, 128)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx animation: alpha blend composes over base frame
func TestExecFrameBlend(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(red, "a=f,i=1,f=32,s=1,v=1,c=1;AAD//w==", "a=f,i=1,f=32,s=1,v=1,c=1;AAD/AA==")
	tm.frame(0, 0, 0, 255, 255)
	tm.frame(1, 255, 0, 0, 255)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx animation: edit root frame bumps generation
func TestExecFrameEditRoot(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(red)
	g := tm.images[1].Generation
	is(t, tm.ok("a=f,i=1,f=24,s=1,v=1,r=1;AAD/").Frame, 1)
	tm.data(1, 0, 0, 255, 255)
	expect(t, tm.images[1].Generation > g)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx animation: edit frame gap without data change
func TestExecFrameEditGap(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(red, "a=f,i=1,f=24,s=1,v=1,z=77;AAD/", "a=f,i=1,f=24,s=1,v=1,r=2;/wAA")
	tm.gap(0, 77)
	tm.ok("a=f,i=1,f=24,s=1,v=1,r=2,z=-1;/wAA")
	tm.gap(0, 0)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx animation: frame errors
func TestExecFrameErrors(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(red)
	tm.fails("a=f,i=9,f=24,s=1,v=1;AAD/", "ENOENT: image not found")
	tm.fails("a=f,i=1,f=24,s=2,v=1;////////", "EINVAL: frame dimensions exceed image")
	tm.fails("a=f,i=1,f=24,s=1,v=1,c=5;AAD/", "EINVAL: base frame not found")
	tm.fails("a=f,i=1,f=24,s=1,v=1;AA==", "ENODATA: insufficient data")
	is(t, len(tm.anim().Frames), 0)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx animation: excess frame data is truncated
func TestExecFrameExcess(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(red, "a=f,i=1,f=24,s=1,v=1;AAD/////")
	tm.frame(0, 0, 0, 255, 255)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx animation: chunked frame transmission
func TestExecFrameChunks(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(white2)
	tm.none("a=f,i=1,f=24,s=2,v=1,z=60,m=1;/wAA")
	expect(t, tm.loading != nil)
	is(t, tm.ok("a=f,m=0;AAD/"), Response{ID: 1, Frame: 2})
	expect(t, tm.loading == nil)
	tm.gap(0, 60)
	tm.frame(0, 255, 0, 0, 255, 0, 0, 255, 255)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx animation: chunked frame continuation without a=f
func TestExecFrameChunksTransmit(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(white2)
	tm.none("a=f,i=1,f=24,s=2,v=1,m=1;/wAA")
	is(t, tm.ok("m=0;AAD/").Frame, 2)
	is(t, len(tm.anim().Frames), 1)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx animation: non-direct transmission abandons chunked frame load
func TestExecFrameFileAbandons(t *testing.T) {
	tm := newTerm(t, 5, 5)
	payload := tm.file(0, 255, 0, 0, 255, 0)
	tm.ok(white2)
	tm.none("a=f,i=1,f=24,s=2,v=1,m=1;/wAA")
	expect(t, tm.loading != nil)
	is(t, tm.ok("a=f,t=f,i=1,f=24,s=2,v=1;"+payload).Frame, 2)
	expect(t, tm.loading == nil)
	is(t, len(tm.anim().Frames), 1)
	tm.frame(0, 0, 255, 0, 255, 0, 255, 0, 255)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx animation: control command sets gap current state and loops
func TestExecControl(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(red, "a=f,i=1,f=24,s=1,v=1;AAD/")
	g := tm.images[1].Generation
	tm.none("a=a,i=1,r=1,z=50,c=2,s=3,v=3")
	a := tm.anim()
	is(t, a.RootGap, 50)
	is(t, a.Current, 1)
	is(t, a.State, Running)
	is(t, a.MaxLoops, 2)
	expect(t, tm.images[1].Generation > g)
	b, _ := tm.images[1].RenderData().Bytes()
	pixels(t, b, 0, 0, 255, 255)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx animation: control command ignores invalid values
func TestExecControlInvalid(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(red)
	tm.none("a=a,i=1,r=9,z=50,c=9,s=7")
	is(t, tm.anim().RootGap, 0)
	is(t, tm.anim().Current, 0)
	is(t, tm.anim().State, Stopped)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx animation: control command missing image responds ENOENT
func TestExecControlNoImage(t *testing.T) {
	newTerm(t, 5, 5).fails("a=a,i=9,s=3", "ENOENT: image not found")
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx animation: compose frames
func TestExecCompose(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok("a=t,f=24,s=2,v=1,i=1;/wAAAAD/", "a=f,i=1,f=24,s=1,v=1;////")
	is(t, tm.ok("a=c,i=1,r=1,c=2,w=1,h=1,X=1,x=0").Frame, 0)
	tm.frame(0, 0, 0, 255, 255, 0, 0, 0, 0)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx animation: compose current frame bumps generation
func TestExecComposeCurrent(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(white2)
	g := tm.images[1].Generation
	tm.ok("a=c,i=1,r=1,c=1,w=1,h=1,x=1")
	expect(t, tm.images[1].Generation > g)
	tm.data(1, 255, 255, 255, 255, 255, 255, 255, 255)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx animation: compose errors
func TestExecComposeErrors(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(red)
	tm.fails("a=c,i=9,r=1,c=1", "ENOENT: image not found")
	tm.fails("a=c,i=1,r=2,c=1", "ENOENT: source frame not found")
	tm.fails("a=c,i=1,r=1,c=2", "ENOENT: destination frame not found")
	tm.fails("a=c,i=1,r=1,c=1,x=1", "EINVAL: destination rectangle out of bounds")
	tm.fails("a=c,i=1,r=1,c=1,X=1", "EINVAL: source rectangle out of bounds")
	tm.fails("a=c,i=1,r=1,c=1", "EINVAL: source and destination rectangles overlap")
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx animation: delete frame promotes root and fixes current
func TestExecDeleteFrame(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(red, "a=f,i=1,f=24,s=1,v=1,z=10;AAD/", "a=f,i=1,f=24,s=1,v=1,z=20;////")
	total := tm.totalBytes
	tm.none("a=d,d=f,i=1")
	is(t, tm.anim().FrameCount(), 2)
	is(t, tm.anim().RootGap, 10)
	tm.data(1, 0, 0, 255, 255)
	is(t, tm.totalBytes, total-4)
	tm.none("a=d,d=f,i=1,r=9")
	is(t, tm.anim().FrameCount(), 1)
	is(t, tm.totalBytes, total-8)
	tm.none("a=d,d=f,i=1")
	tm.counts(1, 0)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx animation: uppercase frame delete removes non-animated image
func TestExecDeleteFrameImage(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok("a=T,f=24,s=1,v=1,i=1,C=1;/wAA")
	tm.counts(1, 1)
	tm.none("a=d,d=F,i=1")
	tm.counts(0, 0)
	is(t, tm.totalBytes, 0)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx animation: deleting current frame refreshes display
func TestExecDeleteCurrentFrame(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(red, "a=f,i=1,f=24,s=1,v=1;AAD/", "a=f,i=1,f=24,s=1,v=1;////")
	tm.none("a=a,i=1,c=3")
	is(t, tm.anim().Current, 2)
	g := tm.images[1].Generation
	tm.none("a=d,d=f,i=1,r=3")
	is(t, tm.anim().Current, 1)
	expect(t, tm.images[1].Generation > g)
	b, _ := tm.images[1].RenderData().Bytes()
	pixels(t, b, 0, 0, 255, 255)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx animation: retransmitting base image resets animation
func TestExecRetransmitAnimation(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(red, "a=f,i=1,f=24,s=1,v=1;AAD/")
	is(t, tm.totalBytes, 8)
	tm.ok(red)
	expect(t, tm.anim() == nil)
	is(t, tm.totalBytes, 3)
}

// zig: terminal/kitty/graphics_exec.zig: kittygfx animation: control negative gap makes frame gapless
func TestExecControlGapless(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(red, "a=f,i=1,f=24,s=1,v=1;AAD/")
	tm.none("a=a,i=1,r=2,z=-1")
	tm.gap(0, 0)
}

// The rest is not from Ghostty.

func TestExecDisabled(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetLimit(tm.l, 0)
	tm.none("a=q,f=24,s=1,v=1,i=31;AAAA", red, "a=p,i=1")
}

func TestExecQuiet(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.none("q=1,f=24,s=1,v=1,i=1;/wAA", "q=2,f=24,s=1,v=1,i=1;/wAA", "q=2,f=24,s=1,v=1,i=1;/w==")
	tm.fails("q=1,f=24,s=1,v=1,i=1;/w==", "EINVAL: invalid data")
	// Errors without an ID are only there with q=1, as in the source.
	tm.none("a=p", "a=q;AAAA", "a=f", "a=a", "a=c")
	for s, m := range map[string]string{
		"a=p,q=1": "EINVAL: image ID or number required", "a=q,q=1": "EINVAL: image ID required",
		"a=f,q=1": "EINVAL: image ID or number required", "a=a,q=1": "EINVAL: image ID or number required",
		"a=c,q=1": "EINVAL: image ID or number required",
	} {
		r := tm.fails(s, m)
		is(t, string(r.Append(nil)), "")
	}
	tm.none("f=24,s=1,v=3,i=1,m=1;/wAA", "m=1;/wAA")
	tm.ok("m=0;/wAA")
	// The last setting is kept.
	tm.none("f=24,s=1,v=3,i=1,m=1;/wAA", "m=1,q=2;/wAA", "m=0;/w==")
	expect(t, tm.loading == nil)
}

func TestExecNoSpace(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetLimit(tm.l, 9)
	tm.fails("f=24,s=1,v=4,i=1;AAAAAAAAAAAAAAAA", "ENOMEM: out of memory")
	tm.ok(red)
	tm.ok("a=f,i=1,f=24,s=1,v=1;AAD/")
	tm.fails("a=f,i=1,f=24,s=1,v=1;AAD/", "ENOSPC: animation frame storage full")
	is(t, tm.totalBytes, 8)
	tm.ok("a=p,i=1,p=1,C=1")
	pins := tm.pins()
	tm.images[1].placements = maxPlacements
	tm.fails("a=p,i=1,p=2,C=1", "ENOMEM: out of memory")
	is(t, tm.pins(), pins)
	tm.images[1].placements = 1
}

func TestExecReplacedOnError(t *testing.T) {
	for _, bad := range []string{
		"f=24,s=1,v=1,i=1;AA==", "f=42,s=1,v=1,i=1;AAAA", "t=f,f=24,s=1,v=1,i=1;AAAA", "f=24,s=20000,v=1,i=1;AAAA",
	} {
		tm := newTerm(t, 5, 5)
		tm.ok("a=T,f=24,s=1,v=1,i=1,C=1;/wAA")
		if r, ok := tm.run(bad); !ok || r.OK() {
			t.Fatal(bad, r, ok)
		}
		tm.counts(0, 0)
	}
	// Others replace nothing.
	tm := newTerm(t, 5, 5)
	tm.ok(red)
	tm.fails("f=24,s=1,v=1,I=1;AA==", "EINVAL: invalid data")
	tm.none("f=24,s=1,v=1;AA==")
	tm.counts(1, 0)
	// A frame that is abandoned keeps its image.
	tm.none("a=f,i=1,f=24,s=1,v=1,m=1;AAD/", "a=d,d=I,i=9")
	tm.counts(1, 0)
	// So do loads with a number, and without.
	for _, s := range []string{"f=24,s=1,v=2,I=3,m=1;AAAA", "f=24,s=1,v=2,m=1;AAAA"} {
		tm.none(s, "a=d,d=I,i=99")
		tm.counts(1, 0)
	}
}

func TestExecChunkTooLarge(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.SetLimit(tm.l, 2*maxSize) // else the limit of the storage is first
	tm.ok(red)
	tm.none("f=24,s=1,v=2,i=1,m=1;AAAA")
	// The memory is never touched.
	tm.loading.data = make([]byte, maxSize)
	tm.fails("m=0;AAAA", "EINVAL: invalid data")
	tm.counts(0, 0)
	expect(t, tm.loading != nil)
	tm.loading.data = tm.loading.data[:3]
	tm.ok("m=0;AAAA")
	tm.counts(1, 0)

	tm.none("a=f,i=1,f=24,s=1,v=1,m=1;AAAA")
	tm.loading.data = make([]byte, maxSize)
	tm.fails("a=f,m=0;AAAA", "EINVAL: invalid data")
	expect(t, tm.loading != nil)
}

func TestExecFrameReplaced(t *testing.T) {
	for _, between := range []func(tm *term){
		func(tm *term) { tm.Delete(tm.View(), byID(1, 0, true)) },
		func(tm *term) {
			tm.add(Image{ID: 1, Width: 1, Height: 1, Format: RGB, Data: Complete([]byte{1, 2, 3})})
		},
		// The source also notices a change of the displayed frame.
		func(tm *term) { tm.markImageChanged(tm.images[1]) },
	} {
		tm := newTerm(t, 5, 5)
		tm.ok(red)
		tm.none("a=f,i=1,f=24,s=1,v=1,m=1;AAAA")
		between(tm)
		tm.fails("a=f,m=0;", "ENOENT: image not found")
		expect(t, tm.loading == nil)
	}
}

func TestExecPending(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.addPending(Image{ID: 1, Width: 1, Height: 1, Format: RGBA, Data: PendingData(4)})
	tm.fails("a=f,i=1,f=24,s=1,v=1;AAAA", "EINVAL: image data incomplete")
	tm.fails("a=c,i=1,r=1,c=1", "EINVAL: image data incomplete")
	tm.ok(red, "a=f,i=1,f=24,s=1,v=1;AAAA")
	tm.anim().Frames[0] = Frame{PendingLen: 4, Gap: 3}
	tm.fails("a=f,i=1,r=2,z=5,f=24,s=1,v=1;AAAA", "EINVAL: frame data incomplete")
	tm.gap(0, 3)
	tm.fails("a=f,i=1,c=2,f=24,s=1,v=1;AAAA", "EINVAL: base frame not found")
	tm.fails("a=c,i=1,r=2,c=1", "ENOENT: source frame not found")
	tm.fails("a=c,i=1,r=1,c=2", "ENOENT: destination frame not found")
}

func TestExecFrameNumbers(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok("a=t,f=24,s=1,v=1,I=9;/wAA")
	is(t, tm.ok("a=f,I=9,f=24,s=1,v=1,r=99;AAD/"), Response{ID: 1, ImageNumber: 9, Frame: 2})
	is(t, tm.ok("a=f,i=1,f=24,s=1,v=1,r=3;AAD/").Frame, 3)
	is(t, tm.ok("a=f,i=1,f=24,s=1,v=1,r=2;////").Frame, 2)
	tm.frame(0, 255, 255, 255, 255)
	is(t, tm.ok("a=f,i=1,f=24,s=1,v=1,r=5;AAD/").Frame, 4)
	tm.none("a=d,d=f,i=1,r=4")
	is(t, tm.fails("a=f,I=9,f=42;AAAA", "EINVAL: unsupported format").ID, 1)
	// An error has the number of the command.
	is(t, tm.fails("a=f,i=1,f=42,r=7;AAAA", "EINVAL: unsupported format").Frame, 7)
	is(t, tm.fails("a=f,i=1,f=24,s=1,v=1;AA==", "ENODATA: insufficient data").Frame, 0)
	// The base is copied.
	tm.ok("a=f,i=1,f=32,s=1,v=1,c=2;AAAAAA==")
	tm.ok("a=f,i=1,f=24,s=1,v=1,r=2;AAAA")
	tm.frame(2, 255, 255, 255, 255)
}

func TestExecFrameChanges(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(red)
	g := tm.images[1].Generation
	expect(t, tm.changes(func() { tm.ok("a=f,i=1,f=24,s=1,v=1;AAD/") }))
	// Converting to RGBA is a change.
	expect(t, tm.images[1].Generation != g)
	g = tm.images[1].Generation
	expect(t, tm.changes(func() { tm.ok("a=f,i=1,f=24,s=1,v=1,r=2;AAAA") }))
	expect(t, tm.changes(func() { tm.ok("a=f,i=1,f=24,s=1,v=1;AAD/") }))
	is(t, tm.images[1].Generation, g)
	tm.anim().Shown = true
	tm.none("a=a,i=1,c=2")
	is(t, tm.anim().Shown, false)
	tm.anim().Shown = true
	g = tm.images[1].Generation
	tm.ok("a=f,i=1,f=24,s=1,v=1,r=2;AAAA")
	is(t, tm.anim().Shown, false)
	expect(t, tm.images[1].Generation != g)
	g = tm.images[1].Generation
	expect(t, tm.changes(func() { tm.ok("a=c,i=1,r=2,c=1") }))
	is(t, tm.images[1].Generation, g)
	expect(t, tm.changes(func() { tm.ok("a=c,i=1,r=1,c=2") }))
	expect(t, tm.images[1].Generation != g)
}

func TestExecControlMore(t *testing.T) {
	tm := newTerm(t, 5, 5)
	tm.ok(red, "a=f,i=1,f=24,s=1,v=1;AAD/")
	a := tm.anim()
	expect(t, !tm.changes(func() { tm.none("a=a,i=1", "a=a,i=1,c=1", "a=a,i=1,r=1", "a=a,i=1,r=3,z=1", "a=a,i=1,c=3") }))
	for s, want := range map[string]AnimationState{"s=1": Stopped, "s=2": Loading, "s=3": Running} {
		a.Loop = 5
		expect(t, tm.changes(func() { tm.none("a=a,i=1," + s) }))
		is(t, a.State, want)
		is(t, a.Loop, 0)
	}
	a.State, a.Shown = Stopped, true
	tm.none("a=a,i=1,s=1")
	is(t, a.Shown, true)
	tm.none("a=a,i=1,s=2")
	is(t, a.Shown, false)
	a.Shown = true
	tm.none("a=a,i=1,s=3")
	is(t, a.Shown, true)
	expect(t, tm.changes(func() { tm.none("a=a,i=1,v=1") }))
	is(t, a.MaxLoops, 0)
	tm.none("a=a,i=1,v=4294967295")
	is(t, a.MaxLoops, math.MaxUint32-1)
	expect(t, tm.changes(func() { tm.none("a=a,i=1,r=2,z=9") }))
	tm.gap(0, 9)
	expect(t, tm.changes(func() { tm.none("a=a,i=1,c=2") }))
}

func TestExecComposeMore(t *testing.T) {
	// 3x2, with pixels 1 to 6.
	var raw []byte
	for i := range byte(6) {
		raw = append(raw, i+1, i+1, i+1, 255)
	}
	tm := newTerm(t, 5, 5)
	tm.ok("a=t,s=3,v=2,i=1;"+base64.StdEncoding.EncodeToString(raw), "a=f,i=1,s=1,v=1;AAAAAA==")
	tm.ok("a=c,i=1,r=1,c=2,w=2,X=1,h=1,Y=1,x=1,y=0,C=1")
	var got []byte
	for i, b := range tm.anim().Frames[0].Data {
		if i%4 == 0 {
			got = append(got, b)
		}
	}
	pixels(t, got, 0, 5, 6, 0, 0, 0)
	// All of it.
	tm.ok("a=c,i=1,r=1,c=2")
	pixels(t, tm.anim().Frames[0].Data, raw...)
	for s, m := range map[string]string{
		"w=3,x=1": "destination", "h=2,y=1": "destination", "w=4": "destination", "h=3": "destination",
		"w=4294967295,x=4294967295": "destination", "w=3,X=1": "source", "h=2,Y=1": "source",
		"w=1,h=1,X=4294967295": "source",
	} {
		tm.fails("a=c,i=1,r=1,c=2,"+s, "EINVAL: "+m+" rectangle out of bounds")
	}
	const overlap = "EINVAL: source and destination rectangles overlap"
	tm.fails("a=c,i=1,r=1,c=1,w=2,h=1,X=0,x=1", overlap)
	tm.fails("a=c,i=1,r=1,c=1,w=2,h=2,X=1,x=0", overlap)
	tm.fails("a=c,i=1,r=2,c=2,w=1,h=2", overlap)
	tm.ok("a=c,i=1,r=1,c=1,w=1,h=1,X=0,x=1", "a=c,i=1,r=1,c=1,w=3,h=1,Y=0,y=1", "a=c,i=1,r=1,c=1,w=1,h=2,X=2,x=1")
	r := tm.fails("a=c,I=7,r=1,c=1", "ENOENT: image not found")
	is(t, r.ImageNumber, 7)
}

func TestExecCursor(t *testing.T) {
	for _, c := range []struct {
		s            string
		x, y         int
		wantX, wantY int
	}{
		{"c=2,r=1", 1, 1, 3, 1}, {"c=2,r=3", 1, 1, 3, 3}, {"c=3,r=1", 1, 1, 4, 1},
		{"c=4,r=1", 1, 1, 0, 2}, {"c=9,r=2", 1, 1, 0, 3}, {"c=2,r=2,C=1", 1, 1, 1, 1},
		{"c=2,r=2,U=1", 1, 1, 1, 1},
		// Without a size of a cell, nothing is known.
		{"c=1", 1, 1, 1, 1}, {"", 4, 1, 4, 1},
	} {
		tm := newTerm(t, 5, 5)
		tm.ok(red)
		tm.x, tm.y = c.x, c.y
		tm.ok(strings.TrimSuffix("a=p,i=1,"+c.s, ","))
		is(t, tm.x, c.wantX)
		is(t, tm.y, c.wantY)
	}
}

// TestExecCursorLimit counts how often the cursor is moved.
func TestExecCursorLimit(t *testing.T) {
	for _, c := range []struct {
		x, y int
		r    point.Region
		want int
	}{
		{0, 0, point.Region{Bottom: 4, Right: 4}, 9}, {0, 3, point.Region{Bottom: 4, Right: 4}, 6},
		{0, 4, point.Region{Bottom: 4, Right: 4}, 5},
		{0, 1, point.Region{Top: 1, Bottom: 2, Right: 4}, 6}, {0, 0, point.Region{Top: 1, Bottom: 2, Right: 4}, 5},
		{0, 3, point.Region{Top: 1, Bottom: 2, Right: 4}, 5},
		{0, 0, point.Region{Bottom: 4, Left: 1, Right: 4}, 5}, {4, 0, point.Region{Bottom: 4, Right: 3}, 5},
		{1, 0, point.Region{Bottom: 4, Left: 1, Right: 4}, 9}, {3, 0, point.Region{Bottom: 4, Right: 3}, 9},
	} {
		tm := &countingTerm{term: newTerm(t, 5, 5)}
		tm.ok(red)
		tm.x, tm.y, tm.region = c.x, c.y, c.r
		cmd, _ := ParseCommand("a=p,i=1,c=1,r=4294967295")
		Execute(tm, cmd)
		is(t, tm.n, c.want)
	}
}

type countingTerm struct {
	*term
	n int
}

func (c *countingTerm) Index() { c.n++ }

func TestExecDisplayFields(t *testing.T) {
	tm := newTermPx(t, 5, 5, 50, 100)
	tm.ok("a=t,f=24,s=1,v=1,I=7;/wAA")
	is(t, tm.ok("a=p,I=7,p=3,x=1,y=2,w=3,h=4,X=5,Y=6,c=7,r=8,z=-9,C=1"), Response{ID: 1, ImageNumber: 7, PlacementID: 3})
	p := tm.placed(1, 3)
	p.Pin = nil
	is(t, p, Placement{
		SourceX: 1, SourceY: 2, SourceWidth: 3, SourceHeight: 4, OffsetX: 5, OffsetY: 6, Columns: 7, Rows: 8, Z: -9,
	})
	tm.size.Width, tm.size.Height = 5, 5
	tm.ok("a=p,I=7,p=3,X=9,Y=9,C=1")
	is(t, tm.placed(1, 3).OffsetX, 0)
	is(t, tm.placed(1, 3).OffsetY, 0)
	// Offsets are kept as they are without a size of a cell.
	tm.size.Width, tm.size.Height = 0, 0
	tm.ok("a=p,I=7,p=4,X=99,Y=98,C=1")
	is(t, tm.placed(1, 4).OffsetX, 99)
	is(t, tm.placed(1, 4).OffsetY, 98)
	// An implicit image has no response, also if it is displayed.
	tm.none("a=T,f=24,s=1,v=1,C=1;/wAA")
	tm.counts(2, 3)
	// A transmission with an error of the display.
	tm.fails("a=T,f=24,s=1,v=1,i=5,P=99;/wAA", "ENOPARENT: parent image not found")
}

func TestExecMessages(t *testing.T) {
	for _, e := range errorMessages {
		is(t, Response{}.failWith(e.err).Message, e.message)
	}
	is(t, Response{ID: 1}.failWith(nil), Response{ID: 1})
	is(t, len(parentErrors), 6)
}

func TestExecPNG(t *testing.T) {
	tm := newTerm(t, 5, 5)
	b := base64.StdEncoding.EncodeToString(pngData)
	tm.fails("f=100,i=1;"+b, "EINVAL: unsupported format")
	tm.DecodePNG = decodePNG
	tm.ok("f=100,i=1;" + b)
	is(t, tm.images[1].Width, 50)
	// It is kept.
	tm.Reset(tm.l)
	tm.ok("a=q,f=100,i=1;" + b)
	tm.SetLimit(tm.l, 0)
	tm.SetLimit(tm.l, 1<<20)
	tm.ok("a=q,f=100,i=1;" + b)
}

// A first chunk past the limit deletes the image that it would replace, as any
// load that fails does.
func TestExecFirstChunkPastLimitDeletesReplaced(t *testing.T) {
	tm := limited(t)
	tm.ok("a=t,f=24,s=1,v=1,i=1;AAAA")
	tm.fails("a=t,f=24,s=1,v=3,i=1,m=1;AAAAAAAAAAAA", noMemory)
	tm.counts(0, 0)
}
