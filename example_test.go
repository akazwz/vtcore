package vtcore_test

import (
	"bytes"
	"fmt"

	"github.com/akazwz/vtcore"
)

func ExampleTerminal() {
	tm, err := vtcore.New(vtcore.DefaultOptions(40, 4))
	if err != nil {
		panic(err)
	}
	_, _ = tm.Write([]byte("Hello, \x1b[1;32mvtcore\x1b[0m!\r\nSecond line"))
	fmt.Println(tm.Text(vtcore.Active))
	// Output:
	// Hello, vtcore!
	// Second line
}

func ExampleRenderState() {
	tm, _ := vtcore.New(vtcore.DefaultOptions(20, 2))
	_, _ = tm.Write([]byte("line 0\r\nline 1"))

	rs := vtcore.NewRenderState()
	rs.Update(tm)
	fmt.Printf("initial=%v rows=%d\n", rs.Dirty() == vtcore.RenderDirtyFull, rs.Rows())
	rs.Clean()

	_, _ = tm.Write([]byte("!"))
	rs.Update(tm)
	fmt.Printf("partial=%v row0=%v row1=%v\n",
		rs.Dirty() == vtcore.RenderDirtyPartial,
		rs.Row(0).Dirty(),
		rs.Row(1).Dirty(),
	)
	// Output:
	// initial=true rows=2
	// partial=true row0=false row1=true
}

func ExampleDecodeSnapshot() {
	tm, _ := vtcore.New(vtcore.DefaultOptions(20, 2))
	_, _ = tm.Write([]byte("saved\x1b[31")) // cut mid-CSI

	var buf bytes.Buffer
	_ = tm.EncodeSnapshot(&buf)

	restored, _ := vtcore.DecodeSnapshot(bytes.NewReader(buf.Bytes()), vtcore.DefaultSnapshotDecodeOptions())
	_, _ = restored.Write([]byte("m!"))
	fmt.Println(restored.Text(vtcore.Active))
	// Output:
	// saved!
}

func ExampleSearch() {
	tm, _ := vtcore.New(vtcore.DefaultOptions(20, 2))
	_, _ = tm.Write([]byte("alpha\r\nbeta\r\nALPHA"))

	s := vtcore.NewSearch("alpha")
	defer s.Close(tm)
	s.Run(tm)
	fmt.Printf("matches=%d\n", s.MatchesLen())
	// Output:
	// matches=2
}
