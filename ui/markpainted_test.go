package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// An element marked while its parent has painted and what holds both has
// not, as a list's row by a scrollbar drawn after the list, paints again in
// the next frame, and so does what is marked beside it from then on: the
// marks made again after the paint reach the root.
func TestRepaintWhilePainting(t *testing.T) {
	var row, beside Element
	rows, besides, mark := 0, 0, false
	size := style.Of(style.Width(50), style.Height(20))
	tt := NewTester(func() {
		Column().Children(func() {
			Column().Children(func() {
				row = Box().Style(size).Draw(func(*Painter, Rect) { rows++ })
				beside = Box().Style(size).Draw(func(*Painter, Rect) { besides++ })
			})
			Box().Style(size).Label("bar").Draw(func(*Painter, Rect) {
				if mark {
					mark = false
					row.Repaint()
				}
			})
		})
	}, 200, 200)
	defer tt.Close()
	tt.Frame()

	mark = true
	tt.e.mark(tt.find("bar"), dirtyRedraw)
	tt.Frame()
	if mark {
		t.Fatal("the bar did not paint")
	}
	before := rows
	tt.Frame()
	if rows != before+1 {
		t.Fatalf("the row marked while painting painted %d times in the next frame, want 1", rows-before)
	}
	for range 3 {
		before := besides
		beside.Repaint()
		tt.Frame()
		if besides != before+1 {
			t.Fatalf("beside it, a repaint painted %d times, want 1", besides-before)
		}
	}
	if tt.FrameRequested() {
		t.Fatal("frames go on with nothing to paint")
	}
}
