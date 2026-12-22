package mdeditor

import (
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

const modesSource = "before\n\n```mermaid\ngraph LR\n  a --> b\n```\n\nafter"

// What is typed or deleted around a diagram never reaches its source.
func TestDiagramKeepsItsSource(t *testing.T) {
	fence := "```mermaid\ngraph LR\n  a --> b\n```"
	for _, c := range []struct {
		name, at string
		keys     func(e *standsEditor)
		want     string
	}{
		{"arrow down passes over", "before", func(e *standsEditor) {
			e.tt.Key(0, ui.KeyDown)
			e.tt.Type("X")
		}, "before\n\n" + fence + "\n\nXafter"},
		{"arrow up passes over", "after", func(e *standsEditor) {
			e.tt.Key(0, ui.KeyUp)
			e.tt.Type("X")
		}, "Xbefore\n\n" + fence + "\n\nafter"},
		{"right at the end passes over", "before", func(e *standsEditor) {
			e.tt.Key(0, ui.KeyEnd)
			e.tt.Key(0, ui.KeyRight)
			e.tt.Type("X")
		}, "before\n\n" + fence + "\n\nXafter"},
		{"backspace below joins nothing", "after", func(e *standsEditor) {
			e.tt.Key(0, ui.KeyBackspace)
			e.tt.Type("X")
		}, "beforeX\n\n" + fence + "\n\nafter"},
		{"delete above joins nothing", "before", func(e *standsEditor) {
			e.tt.Key(0, ui.KeyEnd)
			e.tt.Key(0, ui.KeyDelete)
			e.tt.Type("X")
		}, "before\n\n" + fence + "\n\nXafter"},
		{"a new line below goes again", "after", func(e *standsEditor) {
			e.tt.Key(0, ui.KeyEnter)
			e.tt.Key(0, ui.KeyUp)
			e.tt.Key(0, ui.KeyBackspace)
		}, modesSource},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newStandsEditor(t, modesSource, Options{Preset: Notion})
			e.click(e.paragraph(c.at), 0)
			e.caretAt(c.at)
			c.keys(e)
			e.frame()
			if got := e.doc.Markdown(); got != c.want {
				t.Errorf("%q, want %q", got, c.want)
			}
			if h := e.height("a --> b"); h != 0 {
				t.Error("the source shows")
			}
		})
	}
}

// Edit and Render go back and forth, the source edited in between, and a
// source that cannot be drawn renders as the reason why.
func TestDiagramModes(t *testing.T) {
	e := newStandsEditor(t, modesSource, Options{Preset: Notion})
	m := DefaultMessages()
	e.press(m.EditDiagram)
	e.tt.Type("%% note")
	e.tt.Key(0, ui.KeyEnter)
	e.frame()
	if got := e.doc.Markdown(); !strings.Contains(got, "```mermaid\n%% note\ngraph LR") {
		t.Fatalf("typed: %q", got)
	}
	e.press(m.RenderDiagram)
	if h := e.height("a --> b"); h != 0 {
		t.Fatal("not rendered")
	}
	// The caret left the source with it.
	e.tt.Type("X")
	e.frame()
	if got := e.doc.Markdown(); !strings.HasSuffix(got, "```\n\nXafter") {
		t.Fatalf("typed after rendering: %q", got)
	}
	e.press(m.EditDiagram)
	e.tt.Type("oops ")
	e.frame()
	e.press(m.RenderDiagram)
	e.frame()
	if _, ok := e.tt.Find(m.RenderDiagram); ok || e.height("a --> b") != 0 {
		t.Fatal("a broken source did not render")
	}
}

// A block being written stays code, however soon it reads as a diagram, and a
// read-only document only shows diagrams.
func TestDiagramWhileWritten(t *testing.T) {
	e := newStandsEditor(t, "```mermaid\n\n```\n\nafter", Options{Preset: Notion})
	e.click(0, 20)
	for _, line := range []string{"graph LR", "  a --> b"} {
		e.tt.Type(line)
		e.frame()
		if e.height("graph LR") == 0 || e.height("graph LR") > 60 {
			t.Fatalf("after %q the block is %v high", line, e.height("graph LR"))
		}
		e.tt.Key(0, ui.KeyEnter)
		e.frame()
	}
	e.press(DefaultMessages().RenderDiagram)
	if h := e.height("a --> b"); h != 0 {
		t.Fatal("not rendered")
	}

	e = newStandsEditor(t, modesSource, Options{Preset: Notion, ReadOnly: true})
	if _, ok := e.tt.Find(DefaultMessages().EditDiagram); ok {
		t.Fatal("Edit in a read-only document")
	}
}

// A diagram moves as it is dragged or scrolled sideways, zoomed or not, and
// its button puts it back.
func TestDiagramMoves(t *testing.T) {
	e := newStandsEditor(t, modesSource, Options{Preset: Notion})
	box, ok := e.tt.Find("Mermaid")
	if !ok {
		t.Fatal("no diagram")
	}
	at := ui.Point{X: box.X + 40, Y: box.Y + box.H/2}
	view := func() diagramView {
		for _, v := range e.view.state.stands.views {
			return *v
		}
		t.Fatal("no view")
		return diagramView{}
	}
	e.tt.Drag(at, ui.Point{X: at.X + 120, Y: at.Y})
	e.frame()
	if v := view(); v.x < 100 || v.zoom != 1 {
		t.Fatalf("dragged: %+v", v)
	}
	e.tt.Pinch(at, 1.5)
	e.frame()
	before := view().x
	e.tt.Drag(at, ui.Point{X: at.X - 90, Y: at.Y})
	e.frame()
	if v := view(); v.x > before-60 {
		t.Fatalf("dragged when zoomed: %+v, was at %v", v, before)
	}
	before = view().x
	e.tt.Scroll(at, 80, 0)
	e.frame()
	if v := view(); v.x == before {
		t.Fatalf("scrolled sideways: %+v", v)
	}
	// It does not leave its box.
	e.tt.Drag(at, ui.Point{X: at.X + 5000, Y: at.Y})
	e.frame()
	if v := view(); v.x > box.W {
		t.Fatalf("dragged away: %+v", v)
	}
	e.press(DefaultMessages().ResetZoom)
	if v := view(); v != (diagramView{zoom: 1}) {
		t.Fatalf("reset: %+v", v)
	}
}

// A diagram's buttons show only while the pointer is on it.
func TestDiagramButtonsShowOnHover(t *testing.T) {
	e := newStandsEditor(t, modesSource, Options{Preset: Notion})
	// The row of the buttons is as opaque as the pointer's being there.
	shown := func() float32 {
		button, ok := e.tt.Find(DefaultMessages().EditDiagram)
		if !ok {
			t.Fatal("no button")
		}
		img := e.tt.Image()
		at := img.RGBAAt(int(button.X)+1, int(button.Y+button.H/2))
		beside := img.RGBAAt(int(button.X)-3, int(button.Y+button.H/2))
		if at == beside {
			return 0
		}
		return 1
	}
	if shown() != 0 {
		t.Fatal("shown with the pointer elsewhere")
	}
	if err := e.tt.Hover("Mermaid"); err != nil {
		t.Fatal(err)
	}
	e.frame()
	if shown() != 1 {
		t.Fatal("hidden with the pointer on the diagram")
	}
	// On a button the pointer is still on the diagram.
	if err := e.tt.Hover(DefaultMessages().EditDiagram); err != nil {
		t.Fatal(err)
	}
	e.frame()
	if shown() != 1 {
		t.Fatal("hidden with the pointer on a button")
	}
	e.tt.MoveTo(ui.Point{X: 2, Y: 2})
	e.frame()
	if shown() != 0 {
		t.Fatal("still shown once the pointer left")
	}
}

// A diagram keeps its colors in a window in the background.
func TestDiagramKeepsColorInBackground(t *testing.T) {
	e := newStandsEditor(t, modesSource, Options{Preset: Notion})
	box, ok := e.tt.Find("Mermaid")
	if !ok {
		t.Fatal("no diagram")
	}
	pixels := func() (out []color.RGBA) {
		img := e.tt.Image()
		for y := int(box.Y) + 2; y < int(box.Y+box.H)-2; y++ {
			for x := int(box.X) + 2; x < int(box.X+box.W)-2; x++ {
				out = append(out, img.RGBAAt(x, y))
			}
		}
		return out
	}
	front := pixels()
	e.tt.SetWindowActive(false)
	e.frame()
	if !slices.Equal(front, pixels()) {
		t.Fatal("the diagram dims with the window")
	}
}

// Rendering a source that cannot be drawn shows why in the drawing's place,
// and Edit goes back to the source.
func TestDiagramErrorShows(t *testing.T) {
	source := "```mermaid\ngraph LR\n  A -> B\n```\n\nAfter."
	e := newStandsEditor(t, "```mermaid\ngraph LR\n  A --> B\n```\n\nAfter.", Options{Preset: Notion})
	e.frame()
	m := DefaultMessages()
	e.press(m.EditDiagram)
	e.doc.SetSelection(len("graph LR\n  A -"), len("graph LR\n  A --"))
	e.tt.Key(0, ui.KeyBackspace)
	e.frame()
	if got := e.doc.Markdown(); got != source {
		t.Fatalf("source = %q", got)
	}
	e.press(m.RenderDiagram)
	e.frame()
	why := `line 2: expected a link at "-> B"`
	if _, ok := e.tt.Find(why); !ok {
		t.Fatalf("no reason shows: %q", e.tt.Texts())
	}
	if e.doc.Markdown() != source {
		t.Fatalf("rendering changed the source: %q", e.doc.Markdown())
	}
	e.press(m.EditDiagram)
	e.frame()
	if _, ok := e.tt.Find(why); ok {
		t.Fatal("the reason stays over the source")
	}
	if _, ok := e.tt.Find(m.RenderDiagram); !ok {
		t.Fatal("no source to render again")
	}
}
