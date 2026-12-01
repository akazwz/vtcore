// Package vtcore is a terminal core: it interprets the bytes a program writes
// to a terminal and keeps the resulting screen state.
//
// It does not open terminals, draw, or communicate over a network. [Terminal]
// gets the output of a program, and [Events] what it answers:
//
//	o := vtcore.DefaultOptions(80, 24)
//	o.Events.Reply = func(b []byte) { pty.Write(b) }
//	t, err := vtcore.New(o)
//	if err != nil {
//		return err
//	}
//	t.Write(output)
//	for y, row := range t.Rows(vtcore.Active) {
//		for x, cell := range row.Cells() {
//			draw(x, y, cell)
//		}
//	}
//
// A terminal is not safe for concurrent use, see [Terminal].
package vtcore
