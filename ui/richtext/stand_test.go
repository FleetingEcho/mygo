package richtext

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A hidden paragraph takes no room and the caret passes over it; a drawn one
// takes the room it asks for, and a click on it puts the caret in it.
func TestStand(t *testing.T) {
	doc := NewDocument(NewText("one\ntwo\nthree\nfour"))
	folded := true
	drawn := false
	version := ui.NewSignal(0)
	tester := ui.NewTester(func() {
		Editor(doc, EditorOptions{
			SpansVersion: version.Get,
			Stand: func(p int, width float32) (Stand, bool) {
				switch {
				case folded && (p == 1 || p == 2):
					return Stand{}, true
				case p == 3:
					return Stand{Height: 90, Draw: func(*ui.Painter, ui.Rect) { drawn = true }}, true
				}
				return Stand{}, false
			},
		})
	}, 400, 400)
	heights := func() map[int]float32 {
		out := map[int]float32{}
		for _, b := range doc.VisibleParagraphs() {
			out[b.Index] = b.Height
		}
		return out
	}
	h := heights()
	if h[1] != 0 || h[2] != 0 || h[3] != 90 || !drawn {
		t.Fatalf("heights %v, drawn %v", h, drawn)
	}
	// Down from the first paragraph goes past the hidden ones, and up and
	// left come back past them.
	boxes := doc.VisibleParagraphs()
	tester.ClickAt(ui.Point{X: 200, Y: boxes[0].Top + boxes[0].Height/2})
	at := func() int {
		_, caret := doc.Selection()
		start := 0
		for i, x := range []int{4, 4, 6, 4} {
			if caret < start+x {
				return i
			}
			start += x
		}
		return 3
	}
	for _, step := range []struct {
		key  ui.Key
		want int
	}{{ui.KeyDown, 3}, {ui.KeyUp, 0}, {ui.KeyEnd, 0}, {ui.KeyRight, 3}, {ui.KeyLeft, 0}} {
		tester.Key(0, step.key)
		tester.Frame()
		tester.Frame()
		if got := at(); got != step.want {
			t.Fatalf("after %v the caret is in paragraph %d, not %d", step.key, got, step.want)
		}
	}
	folded = false
	version.Set(1)
	tester.Frame()
	if h := heights(); h[1] == 0 || h[2] == 0 {
		t.Fatalf("unfolded heights %v", h)
	}
}
