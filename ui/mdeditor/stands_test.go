package mdeditor

import (
	"bytes"
	"image/png"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

const standsSource = `# Title

Intro.

## Folds

Inside the section.

- an item

## Next

` + "```mermaid\ngraph LR\n  A[开始] --> B{好?}\n  B -->|是| C([结束])\n  B -->|否| A\n```" + `

<details>
<summary>More <b>here</b></summary>

Hidden body.

</details>

Last.`

type standsEditor struct {
	t    *testing.T
	tt   *ui.Tester
	doc  *Document
	view View
}

func newStandsEditor(t *testing.T, source string, opts Options) *standsEditor {
	e := &standsEditor{t: t, doc: NewDocument(source)}
	e.tt = ui.NewTester(func() { e.view = Editor(e.doc, opts) }, 900, 800)
	e.frame()
	return e
}

func (e *standsEditor) frame() { e.tt.Frame(); e.tt.Frame() }

// height returns how tall the paragraph holding word shows.
func (e *standsEditor) height(word string) float32 {
	e.t.Helper()
	p := e.paragraph(word)
	for _, b := range e.doc.VisibleParagraphs() {
		if b.Index == p {
			return b.Height
		}
	}
	e.t.Fatalf("paragraph %d of %q is out of view", p, word)
	return 0
}

func (e *standsEditor) paragraph(word string) int {
	e.t.Helper()
	text := e.doc.Text().String()
	i := strings.Index(text, word)
	if i < 0 {
		e.t.Fatalf("no %q", word)
	}
	return strings.Count(text[:i], "\n")
}

func (e *standsEditor) caretAt(word string) {
	e.t.Helper()
	text := e.doc.Text().String()
	at := utf8.RuneCountInString(text[:strings.Index(text, word)])
	e.doc.SetSelection(at, at)
	e.frame()
}

// click presses paragraph i, x DIPs into it.
func (e *standsEditor) click(i int, x float32) {
	e.t.Helper()
	text, ok := e.tt.Find("Markdown document")
	if !ok {
		e.t.Fatal("no document")
	}
	for _, b := range e.doc.VisibleParagraphs() {
		if b.Index == i {
			e.tt.ClickAt(ui.Point{X: text.X + x, Y: text.Y + b.Top + b.Height/2})
			e.frame()
			return
		}
	}
	e.t.Fatalf("paragraph %d is out of view", i)
}

// press clicks the button labeled label.
func (e *standsEditor) press(label string) {
	e.t.Helper()
	if err := e.tt.Click(label); err != nil {
		e.t.Fatal(err)
	}
	e.frame()
}

func (e *standsEditor) shot(name string) {
	if dir := os.Getenv("MDEDITOR_SHOTS"); dir != "" {
		f, err := os.Create(dir + "/" + name + ".png")
		if err != nil {
			e.t.Fatal(err)
		}
		png.Encode(f, e.tt.Image())
		f.Close()
	}
}

// A diagram and its source are two modes, which only their buttons go
// between, and neither changes the Markdown.
func TestDiagramStandsForItsSource(t *testing.T) {
	e := newStandsEditor(t, standsSource, Options{Preset: Notion})
	before := e.doc.Markdown()
	e.shot("stands")
	diagram := e.paragraph("graph LR")
	if h := e.height("graph LR"); h < 80 {
		t.Fatalf("the diagram is %v high", h)
	}
	if h := e.height("A[开始]"); h != 0 {
		t.Fatalf("a line of the source is %v high", h)
	}
	e.click(diagram, 200)
	if h := e.height("A[开始]"); h != 0 {
		t.Fatal("a click on the diagram showed its source")
	}
	e.press(DefaultMessages().EditDiagram)
	if h := e.height("A[开始]"); h == 0 {
		t.Fatal("Edit did not show the source")
	}
	e.shot("diagram_source")
	e.click(e.paragraph("Intro"), 20)
	if h := e.height("A[开始]"); h == 0 {
		t.Fatal("the source went as the caret left")
	}
	e.press(DefaultMessages().RenderDiagram)
	if h := e.height("A[开始]"); h != 0 {
		t.Fatal("Render did not show the diagram")
	}
	if got := e.doc.Markdown(); got != before {
		t.Fatalf("the Markdown changed:\n%s", got)
	}
}

// A heading folds its section, up to the next of its level, by the keyboard
// and by its triangle; the caret taken into it unfolds it.
func TestHeadingFolds(t *testing.T) {
	e := newStandsEditor(t, standsSource, Options{Preset: Notion})
	before := e.doc.Markdown()
	e.click(e.paragraph("Folds"), 40)
	e.tt.Key(ui.Cmd, ui.KeyEnter)
	e.frame()
	for _, word := range []string{"Inside", "an item"} {
		if h := e.height(word); h != 0 {
			t.Fatalf("%q is %v high in a folded section", word, h)
		}
	}
	if e.height("Next") == 0 {
		t.Fatal("the next section folded too")
	}
	e.shot("folded")
	if err := e.tt.Click("Unfold section"); err != nil {
		t.Fatal(err)
	}
	e.frame()
	if e.height("Inside") == 0 {
		t.Fatal("the triangle did not unfold")
	}
	e.click(e.paragraph("Folds"), 40)
	e.tt.Key(ui.Cmd, ui.KeyEnter)
	e.frame()
	e.caretAt("item")
	if e.height("Inside") == 0 {
		t.Fatal("the caret in a folded section did not unfold it")
	}
	if got := e.doc.Markdown(); got != before {
		t.Fatalf("the Markdown changed:\n%s", got)
	}
}

// A folded section is of its heading's block, which deletes all of it.
func TestFoldedSectionIsOneBlock(t *testing.T) {
	e := newStandsEditor(t, standsSource, Options{Preset: Notion})
	e.click(e.paragraph("Folds"), 40)
	e.tt.Key(ui.Cmd, ui.KeyEnter)
	e.frame()
	heading := e.paragraph("Folds")
	b, ok := blockAt(e.view.state.shownBlocks(e.doc.VisibleParagraphs()), heading)
	if !ok || b.Index != heading || b.End != e.paragraph("Next") {
		t.Fatalf("block %+v of heading %d", b, heading)
	}
	deleteBlock(e.doc, b)
	if got := e.doc.Markdown(); strings.Contains(got, "Inside") || strings.Contains(got, "Folds") || !strings.Contains(got, "## Next") {
		t.Fatalf("deleted to:\n%s", got)
	}
}

// A <details> shows its summary, closed, and opens at a press on its
// triangle, without a change to the Markdown.
func TestDetailsOpen(t *testing.T) {
	e := newStandsEditor(t, standsSource, Options{Preset: Notion})
	before := e.doc.Markdown()
	if h := e.height("Hidden body"); h != 0 {
		t.Fatalf("a closed <details> shows its body, %v high", h)
	}
	e.click(e.paragraph("<details>"), 8)
	if e.height("Hidden body") == 0 {
		t.Fatal("it did not open")
	}
	if e.height("summary") != 0 {
		t.Fatal("the summary's tags show")
	}
	e.shot("details_open")
	e.click(e.paragraph("<details>"), 8)
	if e.height("Hidden body") != 0 {
		t.Fatal("it did not close")
	}
	if got := e.doc.Markdown(); got != before {
		t.Fatalf("the Markdown changed:\n%s", got)
	}
}

// Escape selects the caret's block, arrows step and extend the selection, and
// what is selected is moved, duplicated and deleted as one.
func TestSelectBlocks(t *testing.T) {
	e := newStandsEditor(t, "# Title\n\nalpha\n\n* one\n* two\n\n```go\nx := 1\ny := 2\n```\n\nomega", Options{Preset: Notion})
	key := func(mods ui.Modifiers, k ui.Key) {
		e.tt.Key(mods, k)
		e.frame()
	}
	want := func(step, markdown string) {
		t.Helper()
		if got := e.doc.Markdown(); got != markdown {
			t.Fatalf("%s:\n%s\nnot:\n%s", step, got, markdown)
		}
	}
	e.click(e.paragraph("alpha"), 10)
	key(0, ui.KeyEscape)
	key(ui.Shift, ui.KeyDown)
	anchor, caret := e.doc.Selection()
	if got := e.doc.Text().Slice(anchor, caret).String(); got != "alpha\none" {
		t.Fatalf("selected %q", got)
	}
	e.frame()
	if _, ok := e.tt.Find(DefaultMessages().SelectionFormatting); ok {
		t.Fatal("the formatting toolbar covers selected blocks")
	}
	e.shot("blocks_selected")
	key(ui.Cmd|ui.Shift, ui.KeyUp)
	want("moved up", "alpha\n\n- one\n\n# Title\n\n- two\n\n```go\nx := 1\ny := 2\n```\n\nomega")
	key(ui.Cmd|ui.Shift, ui.KeyDown)
	want("moved down", "# Title\n\nalpha\n\n- one\n- two\n\n```go\nx := 1\ny := 2\n```\n\nomega")
	key(0, ui.KeyBackspace)
	want("deleted", "# Title\n\n- two\n\n```go\nx := 1\ny := 2\n```\n\nomega")
	// A block of code is selected whole.
	e.click(e.paragraph("y := 2"), 30)
	key(0, ui.KeyEscape)
	key(ui.Cmd, ui.KeyD)
	if got := strings.Count(e.doc.Markdown(), "x := 1\ny := 2\n```"); got != 2 {
		t.Fatalf("duplicated:\n%s", e.doc.Markdown())
	}
	key(0, ui.KeyBackspace)
	want("copy deleted", "# Title\n\n- two\n\n```go\nx := 1\ny := 2\n```\n\nomega")
}

// The block handle's menu acts on every block a selection is in.
func TestHandleActsOnSelectedBlocks(t *testing.T) {
	e := newStandsEditor(t, "alpha\n\nbravo\n\ncharlie", Options{Preset: Notion})
	e.click(e.paragraph("alpha"), 10)
	e.tt.Key(0, ui.KeyEscape)
	e.frame()
	e.tt.Key(ui.Shift, ui.KeyDown)
	e.frame()
	m := DefaultMessages()
	box, _ := e.tt.Find("alpha")
	e.tt.MoveTo(ui.Point{X: box.X + 5, Y: box.Y + box.H/2})
	e.frame()
	if err := e.tt.Click(m.BlockMenu); err != nil {
		t.Fatal(err)
	}
	e.frame()
	if err := e.tt.Click(m.Delete); err != nil {
		t.Fatal(err)
	}
	e.frame()
	if got := e.doc.Markdown(); got != "charlie" {
		t.Fatalf("left %q", got)
	}
}

// A pinch, or the wheel with Mod, zooms a diagram about the pointer; a drag
// then pans it, and the button puts it back. A click still goes to the source.
func TestDiagramZoom(t *testing.T) {
	e := newStandsEditor(t, "Intro.\n\n```mermaid\ngraph LR\n  A[Start] --> B[Middle] --> C[End]\n```\n\nLast.", Options{Preset: Notion})
	box, ok := e.tt.Find("Mermaid")
	if !ok {
		t.Fatal("no diagram")
	}
	reset := DefaultMessages().ResetZoom
	at := ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2}
	e.click(e.paragraph("Intro"), 10)
	view := func() diagramView {
		for _, v := range e.view.state.stands.views {
			return *v
		}
		return diagramView{}
	}
	e.tt.Pinch(at, 2)
	e.frame()
	e.frame()
	if view().zoom <= 1 {
		t.Fatal("a pinch did not zoom")
	}
	e.shot("zoomed")
	e.tt.Drag(at, ui.Point{X: at.X - 60, Y: at.Y})
	e.frame()
	e.shot("panned")
	if a, _ := e.doc.Selection(); a >= len("Intro.\n") {
		t.Fatalf("a drag went to the source: %d", a)
	}
	if now, ok := e.tt.Find("Mermaid"); !ok || now.H != box.H {
		t.Fatalf("zooming changed the box: %v, was %v", now, box)
	}
	if err := e.tt.Click(reset); err != nil {
		t.Fatal(err)
	}
	e.frame()
	if v := view(); v != (diagramView{zoom: 1}) {
		t.Fatalf("not back in the middle: %+v", v)
	}
	e.tt.ClickAt(at)
	e.frame()
	if _, ok := e.tt.Find("Mermaid"); !ok {
		t.Fatal("a click showed the source")
	}
}

// A drag of a diagram shows each of its steps, whatever the window shows of
// the document: the press moves the caret, which the scrollbar may be the
// first to notice, as it paints.
func TestDiagramDragShows(t *testing.T) {
	const source = "Intro.\n\n```mermaid\ngraph TD\n  A[Start] --> B[Middle] --> C[End]\n```\n\nLast.\n"
	for _, height := range []float32{300, 1500} {
		doc := NewDocument(source)
		tt := ui.NewTester(func() { Editor(doc, Options{Preset: Notion}) }, 1000, height)
		tt.Frame()
		box, ok := tt.Find("Mermaid")
		if !ok {
			t.Fatal("no diagram")
		}
		at := ui.Point{X: box.X + box.W/2, Y: box.Y + 60}
		tt.Press(at, 0)
		last := tt.Image()
		for i := range 5 {
			at.X, at.Y = at.X+9, at.Y+5
			tt.MoveTo(at)
			now := tt.Image()
			if bytes.Equal(now.Pix, last.Pix) {
				t.Errorf("in a window %v high, step %d of the drag does not show", height, i)
			}
			last = now
		}
		tt.Release(at)
		tt.Close()
	}
}
