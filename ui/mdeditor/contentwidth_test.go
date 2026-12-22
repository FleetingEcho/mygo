package mdeditor

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Dragging the left edge of the text sets its width in percent of the
// editor's room, and a double click returns it to the default width.
func TestContentWidthDrag(t *testing.T) {
	doc := NewDocument("A paragraph.\n")
	var view View
	tt := ui.NewTester(func() {
		view = Editor(doc, Options{Preset: Notion, StatusBar: true})
	}, 1400, 600)
	tt.Frame()
	tt.Frame()
	state := view.state
	column := func() float32 { return state.columnWidth(doc, Options{}, state.room) }
	if got := column(); got != 720 {
		t.Fatalf("default column %v, want 720", got)
	}
	edge := func() ui.Point {
		r, ok := tt.Find("Text width")
		if !ok {
			t.Fatalf("no handle: %q", tt.Texts())
		}
		return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	}
	at := edge()
	if text, ok := tt.Find(DefaultMessages().Document); !ok || text.X-at.X < 10 || text.X-at.X > 30 {
		t.Fatalf("the handle is %v from the text", text.X-at.X)
	}
	tt.ClickAt(at)
	tt.Frame()
	if state.contentWidth(doc) != 0 {
		t.Fatal("a click alone chose a width")
	}
	tt.Drag(at, ui.Point{X: at.X - 140, Y: at.Y})
	tt.Frame()
	tt.Frame()
	// The column is in the middle, so it grows by twice the drag.
	if got := column(); got < 990 || got > 1010 {
		t.Fatalf("dragged out, the column is %v, want about 1000", got)
	}
	if now := edge(); now.X > at.X-130 || now.X < at.X-150 {
		t.Fatalf("the handle is at %v, was at %v", now.X, at.X)
	}
	at = edge()
	tt.Drag(at, ui.Point{X: 0, Y: at.Y})
	tt.Frame()
	tt.Frame()
	if got := column(); got != state.room || state.room < 1300 {
		t.Fatalf("at 100%% the column is %v of %v", got, state.room)
	}
	at = edge()
	tt.PressButton(at, 0, 2)
	tt.ReleaseButton(at, 0)
	tt.Frame()
	if state.contentWidth(doc) != 0 {
		t.Fatalf("a double click left %v%%", state.contentWidth(doc))
	}
}

// A narrow percent of a narrow room keeps the text at least minContentWidth
// wide, and the app keeps the choice when it asks to.
func TestContentWidthKeepsAMinimumAndReportsTheChoice(t *testing.T) {
	doc := NewDocument("A paragraph.\n")
	var got []float32
	s := &editorState{onContentWidth: func(p float32) { got = append(got, p) }, optionContentWidth: 40}
	if w := s.columnWidth(doc, Options{}, 800); w != minContentWidth {
		t.Fatalf("40%% of 800 is %v, want the minimum %v", w, float32(minContentWidth))
	}
	if w := s.columnWidth(doc, Options{}, 2000); w != 800 {
		t.Fatalf("40%% of 2000 is %v, want 800", w)
	}
	for in, want := range map[float32]float32{0: 0, -3: 0, 10: 40, 72.4: 72, 150: 100} {
		if c := clampContentWidth(in); c != want {
			t.Errorf("clamp(%v) = %v, want %v", in, c, want)
		}
	}
	s.setContentWidth(doc, 60)
	if len(got) != 1 || got[0] != 60 || doc.contentWidth != 0 {
		t.Fatalf("reported %v, document kept %v", got, doc.contentWidth)
	}
}

// A chosen percent holds from the editor's first frame, before the room it has
// is measured: an app that builds an editor per file must not show the default
// width and then jump to the chosen one.
func TestContentWidthHoldsFromTheFirstFrame(t *testing.T) {
	for _, percent := range []float32{100, 80} {
		doc := NewDocument("A paragraph.\n")
		var view View
		show := ui.NewSignal(false)
		tt := ui.NewTester(func() {
			ui.Show(show.Get, func() {
				view = Editor(doc, Options{Preset: Notion, ContentWidth: percent, OnContentWidth: func(float32) {}})
			}, func() {})
		}, 1400, 600)
		tt.Frame()
		show.Set(true)
		tt.Frame()
		first := view.state.text.Bounds()
		tt.Frame()
		tt.Frame()
		if settled := view.state.text.Bounds(); first.X != settled.X || first.W != settled.W {
			t.Errorf("at %v%% the text moved after its first frame: %v then %v", percent, first, settled)
		}
	}
}
