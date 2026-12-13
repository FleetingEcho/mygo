package mdeditor

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The status bar's slider sets the width of the text in percent of the
// editor's room, and the percent returns it to the default width.
func TestContentWidthSlider(t *testing.T) {
	doc := NewDocument("A paragraph.\n")
	var view View
	tt := ui.NewTester(func() {
		view = Editor(doc, Options{Preset: Notion, StatusBar: true})
	}, 1400, 600)
	tt.Frame()
	tt.Frame()
	state := view.state
	if state.contentWidth(doc) != 0 {
		t.Fatalf("a new editor's width is %v%%, want the default", state.contentWidth(doc))
	}
	if _, ok := tt.Find("Auto"); !ok {
		t.Fatalf("no Auto beside the slider: %q", tt.Texts())
	}
	if got := state.columnWidth(doc, Options{}, state.room); got != 720 {
		t.Fatalf("default column %v, want 720", got)
	}
	r, ok := tt.Find("Text width")
	if !ok {
		t.Fatalf("no slider: %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: r.X + r.W - 2, Y: r.Y + r.H/2})
	tt.Frame()
	tt.Frame()
	if got := state.contentWidth(doc); got != 100 {
		t.Fatalf("the slider's end chose %v%%, want 100", got)
	}
	if got := state.columnWidth(doc, Options{}, state.room); got != state.room || state.room < 1300 {
		t.Fatalf("at 100%% the column is %v of %v", got, state.room)
	}
	if err := tt.Click("Default text width"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if state.contentWidth(doc) != 0 {
		t.Fatal("the percent did not return to the default width")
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
