package mdeditor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestOutlineFollowsScrollAndShowsAllHeadingsOnHover(t *testing.T) {
	section := strings.Repeat("A paragraph in a long section.\n\n", 32)
	doc := NewDocument("# First\n\n" + section + "## Middle\n\n" + section + "# Last\n\nShort final section.")
	doc.SetSelection(0, 0)
	var view View
	var editor ui.Rect
	tt := ui.NewTester(func(c *ui.Context) {
		view = Editor(c, doc, Options{Preset: Notion})
		editor = view.Bounds()
	}, 900, 600)
	rail, ok := tt.Find("Table of contents")
	if !ok || view.state.outlineExpanded || view.state.outlineCurrent != 0 {
		t.Fatalf("initial outline = %+v, expanded %v, current %d", rail, view.state.outlineExpanded, view.state.outlineCurrent)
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
	tt.Scroll(editor.X-75, editor.Y+80, 0, 1300)
	if view.state.outlineCurrent != 1 || view.state.outlineExpanded {
		t.Fatalf("scrolled outline: expanded %v, current %d", view.state.outlineExpanded, view.state.outlineCurrent)
	}
	if got, ok := tt.Find("Table of contents"); !ok || got != rail {
		t.Fatalf("rail moved with the document: got %+v, want %+v", got, rail)
	}
	tt.Move(rail.X+rail.W-4, rail.Y+12)
	if !view.state.outlineExpanded {
		t.Fatal("hover did not open the outline")
	}
	if panel, ok := tt.Find("Document outline"); !ok || panel.Y+panel.H/2 != rail.Y+rail.H/2 {
		t.Fatalf("expanded panel %+v is not centered on the rail %+v", panel, rail)
	}
	last, ok := tt.Find("Last")
	if !ok {
		t.Fatal("outline omitted the offscreen heading")
	}
	tt.Move(last.X+last.W/2, last.Y+last.H/2)
	if !view.state.outlineExpanded {
		t.Fatal("moving from the rail to a title closed the outline")
	}
	if err := tt.Click("Last"); err != nil {
		t.Fatal(err)
	}
	if view.state.outlineCurrent != 2 {
		t.Fatalf("heading click left the active tick at %d, first boxes %+v", view.state.outlineCurrent, doc.VisibleParagraphs()[:2])
	}
	tt.Move(editor.X+70, editor.Y+200)
	if view.state.outlineExpanded {
		t.Fatal("leaving the panel did not collapse it")
	}
	tt.Scroll(editor.X+80, editor.Y+70, 0, -1800)
	if view.state.outlineCurrent != 0 {
		t.Fatalf("scrolling back up highlighted heading %d", view.state.outlineCurrent)
	}
	tt.SetSize(900, 800)
	if resized, ok := tt.Find("Table of contents"); !ok || resized.Y+resized.H/2 != rail.Y+rail.H/2+100 {
		t.Fatalf("outline did not recenter after resizing: %+v", resized)
	}
}

func TestOutlineOpensWithATapWithoutHover(t *testing.T) {
	doc := NewDocument("# First\n\n# Last")
	var view View
	tt := ui.NewTester(func(c *ui.Context) { view = Editor(c, doc, Options{Preset: Notion}) }, 900, 600)
	tt.SetPreferences(ui.Preferences{NoHover: true, NoAnyHover: true})
	tt.UsePointer(ui.PointerTouch, 0.5)
	rail, ok := tt.Find("Table of contents")
	if !ok {
		t.Fatal("outline rail is missing")
	}
	x, y := rail.X+rail.W/2, rail.Y+rail.H/2
	tt.Press(x, y)
	tt.Release(x, y)
	if !view.state.outlineExpanded {
		t.Fatal("tap did not open the outline")
	}
	last, ok := tt.Find("Last")
	if !ok {
		t.Fatal("outline did not show its headings")
	}
	x, y = last.X+last.W/2, last.Y+last.H/2
	tt.Press(x, y)
	tt.Release(x, y)
	if view.state.outlineExpanded {
		t.Fatal("tapping a heading did not collapse the outline")
	}
}
