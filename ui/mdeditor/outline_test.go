package mdeditor

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func TestOutlineFollowsScrollAndNamesTheTickUnderThePointer(t *testing.T) {
	section := strings.Repeat("A paragraph in a long section.\n\n", 32)
	doc := NewDocument("# First\n\n" + section + "## Middle\n\n" + section + "# Last\n\nShort final section.")
	doc.SetSelection(0, 0)
	var view View
	var editor ui.Rect
	tt := ui.NewTester(func() {
		view = Editor(doc, Options{Preset: Notion})
		trackBounds(&editor, view)
	}, 900, 600)
	tt.Frame() // what is beside the text shows once it is measured
	expanded := func() bool {
		_, ok := tt.Find("Document outline")
		return ok
	}
	current := func() int { return ui.Untrack(view.state.outlineCurrent.Get) }
	rail, ok := tt.Find("Table of contents")
	if !ok || expanded() || current() != 0 {
		t.Fatalf("initial outline = %+v, expanded %v, current %d", rail, expanded(), current())
	}
	if _, visible := tt.Find("Last"); visible {
		t.Fatal("outline titles are visible before hovering")
	}
	if right := rail.X + rail.W; right < 875 {
		t.Fatalf("outline ends at %v in a 900-DIP viewport", right)
	}
	if offset := rail.Y + rail.H/2 - (editor.Y + editor.H/2); offset < -8 || offset > 8 {
		t.Fatalf("outline is %v DIPs from the vertical center of the editor", offset)
	}
	// Wheel input should reach the document from beyond the block handle gutter.
	tt.Scroll(ui.Point{X: editor.X - 75, Y: editor.Y + 80}, 0, 1300)
	if current() != 1 || expanded() {
		t.Fatalf("scrolled outline: expanded %v, current %d", expanded(), current())
	}
	if got, ok := tt.Find("Table of contents"); !ok || got != rail {
		t.Fatalf("rail moved with the document: got %+v, want %+v", got, rail)
	}
	// The pointer over a tick names its heading alone, level with the tick.
	x, middle := rail.X+rail.W-12, rail.Y+rail.H/2
	named := func(title string, at float32) {
		t.Helper()
		tt.Frame()
		tip, ok := tt.Find(title)
		if !ok || expanded() || tip.X+tip.W > rail.X {
			t.Fatalf("%q: tip %+v %v beside the rail %+v, expanded %v", title, tip, ok, rail, expanded())
		}
		if off := tip.Y + tip.H/2 - at; off < -6 || off > 6 {
			t.Fatalf("%q is %v from its tick", title, off)
		}
		for _, other := range []string{"First", "Middle", "Last"} {
			if _, ok := tt.Find(other); ok && other != title {
				t.Fatalf("%q shows beside %q", other, title)
			}
		}
	}
	tt.Advance(time.Second) // the drum comes to rest
	tt.MoveTo(ui.Point{X: x, Y: middle - outlineSpacing})
	named("First", middle-outlineSpacing)
	tt.MoveTo(ui.Point{X: x, Y: middle + outlineSpacing})
	named("Last", middle+outlineSpacing)
	tt.MoveTo(ui.Point{X: x, Y: middle})
	named("Middle", middle)
	// The wheel over the rail scrolls the document, and the name follows the
	// tick that comes under the pointer.
	tt.Scroll(ui.Point{X: x, Y: middle}, 0, -1300)
	tt.Advance(time.Second)
	if current() != 0 {
		t.Fatalf("the wheel over the rail: current %d", current())
	}
	named("First", middle)
	tt.Scroll(ui.Point{X: x, Y: middle}, 0, 1300)
	tt.Advance(time.Second)
	if current() != 1 {
		t.Fatalf("the wheel back over the rail: current %d", current())
	}
	// A click on a tick goes to its heading: the one below the current, then
	// the one above.
	for _, step := range []struct {
		y    float32
		want int
	}{{outlineSpacing, 2}, {-outlineSpacing, 1}} {
		tt.Advance(time.Second)
		tt.ClickAt(ui.Point{X: x, Y: middle + step.y})
		tt.Advance(time.Second)
		if current() != step.want || view.state.outlinePinned.Peek() {
			t.Fatalf("a click %v from the middle of the rail: current %d, pinned %v", step.y, current(), view.state.outlinePinned.Peek())
		}
	}
	tt.MoveTo(ui.Point{X: editor.X + 70, Y: editor.Y + 200})
	tt.Frame()
	for _, title := range []string{"First", "Middle", "Last"} {
		if _, ok := tt.Find(title); ok {
			t.Fatalf("%q still shows after the pointer left the rail", title)
		}
	}
	tt.Scroll(ui.Point{X: editor.X + 80, Y: editor.Y + 70}, 0, -1800)
	if current() != 0 {
		t.Fatalf("scrolling back up highlighted heading %d", current())
	}
	tt.Resize(900, 800)
	if resized, ok := tt.Find("Table of contents"); !ok || resized.Y+resized.H/2 != rail.Y+rail.H/2+100 {
		t.Fatalf("outline did not recenter after resizing: %+v", resized)
	}
}

func TestOutlineOpensWithATapWithoutHover(t *testing.T) {
	doc := NewDocument("# First\n\n# Last")
	tt := ui.NewTester(func() { Editor(doc, Options{Preset: Notion}) }, 900, 600)
	tt.Frame()
	tt.SetPreferences(ui.Preferences{NoHover: true, NoAnyHover: true})
	tt.UsePointer(ui.PointerTouch, 0.5)
	expanded := func() bool {
		_, ok := tt.Find("Document outline")
		return ok
	}
	rail, ok := tt.Find("Table of contents")
	if !ok {
		t.Fatal("outline rail is missing")
	}
	x, y := rail.X+rail.W/2, rail.Y+rail.H/2
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.Release(ui.Point{X: x, Y: y})
	if !expanded() {
		t.Fatal("tap did not open the outline")
	}
	last, ok := tt.Find("Last")
	if !ok {
		t.Fatal("outline did not show its headings")
	}
	x, y = last.X+last.W/2, last.Y+last.H/2
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.Release(ui.Point{X: x, Y: y})
	if expanded() {
		t.Fatal("tapping a heading did not collapse the outline")
	}
}

// The rail is a drum: the heading facing the reader is in its middle, the ones
// around it crowd and turn away, and only the side facing the reader is drawn.
func TestOutlineWheel(t *testing.T) {
	w := newOutlineWheel(10_000, 210)
	if y, facing := w.tick(500, 500); y != 0 || facing != 1 {
		t.Fatalf("the current heading is at %v, facing %v", y, facing)
	}
	from, to := w.visible(10_000, 500)
	if from >= 500 || to <= 501 || to-from > 40 {
		t.Fatalf("the drum shows headings %d to %d", from, to)
	}
	gap, last, faced := float32(outlineSpacing+1), float32(0), float32(1)
	for i := 501; i < to; i++ {
		y, facing := w.tick(i, 500)
		above, _ := w.tick(1000-i, 500)
		if y-last <= 0 || y-last >= gap || facing >= faced || math.Abs(float64(y+above)) > 0.01 || y > w.height/2 {
			t.Fatalf("heading %d is at %v (above %v), %v after the last, facing %v", i, y, above, y-last, facing)
		}
		gap, last, faced = y-last, y, facing
	}
	// A short document has a short rail, which holds its furthest heading
	// when the other end faces the reader.
	short := newOutlineWheel(3, 210)
	if y, _ := short.tick(2, 0); short.height >= 100 || y > short.height/2 {
		t.Fatalf("three headings: a rail of %v, the last at %v", short.height, y)
	}
	if one := newOutlineWheel(1, 210); one.height != 14 {
		t.Fatalf("one heading: a rail of %v", one.height)
	}
}

// The card of a tick shows how its section starts: its words alone, up to the
// next heading.
func TestSectionPreview(t *testing.T) {
	doc := NewDocument("# One\n\nSome **bold** [words](https://example.com).\n\n```\ncode\n```\n\n- an item\n\n## Two\n\nMore.\n\n## Empty")
	at := func(title string) string {
		var h richtext.HeadingIndex
		for _, head := range h.Update(doc.Rich()) {
			if head.Title == title {
				return sectionPreview(doc.Text(), head.Paragraph)
			}
		}
		t.Fatalf("no heading %q", title)
		return ""
	}
	for title, want := range map[string]string{"One": "Some bold words. an item", "Two": "More.", "Empty": ""} {
		if got := at(title); got != want {
			t.Errorf("%s: %q, not %q", title, got, want)
		}
	}
	long := NewDocument("# Long\n\n" + strings.Repeat("word ", 500))
	if n := len(sectionPreview(long.Text(), 0)); n < 150 || n > 260 {
		t.Fatalf("a long section previews %d bytes", n)
	}
}
