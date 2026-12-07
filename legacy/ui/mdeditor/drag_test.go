package mdeditor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/legacy/ui"
	"github.com/egoist/mygo/legacy/ui/richtext"
)

func TestGripDragKeepsScrolledViewport(t *testing.T) {
	var markdown strings.Builder
	for i := range 140 {
		fmt.Fprintf(&markdown, "Paragraph %03d\n\n", i)
	}
	doc := NewDocument(markdown.String())
	var editorBox ui.Rect
	var frames [][]richtext.ParagraphBox
	tt := ui.NewTester(func(c *ui.Context) {
		view := Editor(c, doc, Options{Preset: Notion})
		editorBox = view.Bounds()
		frames = append(frames, doc.VisibleParagraphs())
	}, 900, 600)
	doc.ScrollToParagraph(47, ui.ScrollStart)
	doc.ScrollBy(9)
	tt.Frame()
	boxes := doc.VisibleParagraphs()
	first, source, target := boxes[0], boxes[2], boxes[6]
	below := boxes[8]
	pointY := func(box richtext.ParagraphBox, fraction float32) float32 {
		return editorBox.Y + box.Top + box.Height*fraction
	}
	tt.ClickAt(editorBox.X+30, pointY(boxes[1], 0.5))
	anchor, caret := doc.Selection()
	if !tt.Focused("Markdown document") {
		t.Fatal("editor did not take focus")
	}
	tt.Move(editorBox.X+80, pointY(source, 0.5))
	grip, ok := tt.Find("Block menu and drag")
	if !ok {
		t.Fatal("hovered block has no grip")
	}
	x, y := grip.X+grip.W/2, grip.Y+grip.H/2
	targetY := pointY(target, 0.75)
	tt.Press(x, y)
	frames = nil
	tt.Move(x, targetY)
	tt.Release(x, targetY)
	if got := doc.Text().Slice(target.Start, target.Start+13).String(); got != fmt.Sprintf("Paragraph %03d", source.Index) {
		t.Fatalf("moved paragraph at index %d = %q, want paragraph %d", target.Index, got, source.Index)
	}
	if a, z := doc.Selection(); a != anchor || z != caret || !tt.Focused("Markdown document") {
		t.Fatal("drag changed the focused position in an untouched paragraph")
	}
	for i, frame := range frames {
		if len(frame) == 0 {
			t.Fatalf("no visible paragraphs in frame %d", i)
		}
		if frame[0].Index != first.Index || frame[0].Top != first.Top {
			t.Fatalf("viewport moved in frame %d: first box %+v, want %+v", i, frame[0], first)
		}
		if len(frame) <= 8 || frame[8].Index != below.Index || frame[8].Top != below.Top {
			t.Fatalf("paragraph below the drop changed position in frame %d", i)
		}
	}
}

func TestGripDragStaysInGutter(t *testing.T) {
	doc := NewDocument("First\n\nSecond\n\nThird")
	var editorBox ui.Rect
	tt := ui.NewTester(func(c *ui.Context) {
		view := Editor(c, doc, Options{Preset: Notion})
		editorBox = view.Element.Bounds()
	}, 900, 600)
	boxes := doc.VisibleParagraphs()
	first, second := boxes[0], boxes[1]
	lineX, lineY := int(editorBox.X+editorBox.W/2), int(editorBox.Y+boxes[2].Top-1)
	background := tt.Image().At(lineX, lineY)
	tt.Move(editorBox.X+80, editorBox.Y+first.Top+first.Height/2)
	grip, ok := tt.Find("Block menu and drag")
	if !ok {
		t.Fatal("hovered block has no grip")
	}
	x, y := grip.X+grip.W/2, grip.Y+grip.H/2
	targetY := editorBox.Y + second.Top + second.Height*0.75
	tt.Press(x, y)
	tt.Move(x, (y+targetY)/2)
	tt.Move(x, targetY)
	if tt.Image().At(lineX, lineY) == background {
		t.Fatal("drop indicator did not appear before the third paragraph")
	}
	if got := doc.Text().String(); got != "First\nSecond\nThird" {
		t.Fatalf("text changed before release: %q", got)
	}
	tt.Release(x, targetY)
	if got := doc.Text().String(); got != "Second\nFirst\nThird" {
		t.Fatalf("vertical drag in gutter = %q", got)
	}
	if tt.Image().At(lineX, lineY) != background {
		t.Fatal("drop indicator remained after release")
	}
	doc.Undo()
	if got := doc.Text().String(); got != "First\nSecond\nThird" {
		t.Fatalf("undo vertical drag = %q", got)
	}
}

func TestGripDragMovesBlockDownAndUp(t *testing.T) {
	doc := NewRichDocument(richtext.TextOf(
		richtext.Paragraph{Style: richtext.ParagraphStyle{ID: "first"}, Runs: []richtext.Run{{Text: "First"}}},
		richtext.Paragraph{Style: richtext.ParagraphStyle{ID: "second"}, Runs: []richtext.Run{{Text: "Second"}}},
		richtext.Paragraph{Style: richtext.ParagraphStyle{ID: "third"}, Runs: []richtext.Run{{Text: "Third"}}},
	))
	var boxes []richtext.ParagraphBox
	var editorBox ui.Rect
	var view View
	tt := ui.NewTester(func(c *ui.Context) {
		view = Editor(c, doc, Options{Preset: Notion})
		editorBox = view.Element.Bounds()
		boxes = doc.VisibleParagraphs()
	}, 900, 600)

	pointFor := func(index int) (float32, float32) {
		for _, box := range boxes {
			if box.Index == index {
				return editorBox.X + 80, editorBox.Y + box.Top + box.Height/2
			}
		}
		t.Fatalf("paragraph %d has no visible box: %#v", index, boxes)
		return 0, 0
	}
	drag := func(source int, targetX, targetY float32) {
		t.Helper()
		x, y := pointFor(source)
		tt.Move(x, y)
		tt.Frame()
		grip, ok := tt.Find("Block menu and drag")
		if !ok {
			t.Fatal("hovered block has no grip")
		}
		gx, gy := grip.X+grip.W/2, grip.Y+grip.H/2
		tt.Press(gx, gy)
		tt.Move(gx+16, gy)
		for i := 1; i <= 8; i++ {
			f := float32(i) / 8
			tt.Move(gx+(targetX-gx)*f, gy+(targetY-gy)*f)
		}
		tt.Release(targetX, targetY)
	}

	// Below the last visible line drops after the last block.
	drag(0, editorBox.X+80, editorBox.Y+editorBox.H-12)
	if got := doc.Text().String(); got != "Second\nThird\nFirst" {
		t.Fatalf("drag below = %q", got)
	}
	// The top edge drops before the first block again.
	drag(2, editorBox.X+80, editorBox.Y+1)
	if got := doc.Text().String(); got != "First\nSecond\nThird" {
		t.Fatalf("drag above = %q", got)
	}
	doc.Undo()
	if got := doc.Text().String(); got != "Second\nThird\nFirst" {
		t.Fatalf("undo second move = %q", got)
	}
	doc.Undo()
	if got := doc.Text().String(); got != "First\nSecond\nThird" {
		t.Fatalf("undo first move = %q", got)
	}

	// Closing a menu must release its block identity; the next drag belongs to
	// the newly hovered block, not to the one that owned that menu.
	x, y := pointFor(1)
	tt.Move(x, y)
	tt.Frame()
	if err := tt.Click("Block menu and drag"); err != nil {
		t.Fatal(err)
	}
	tt.CloseMenu()
	tt.Frame()
	if view.state.blockMenuOpen || view.state.menuBlockSet {
		t.Fatalf("menu state survived close: open %v, block %+v", view.state.blockMenuOpen, view.state.menuBlock)
	}
	drag(1, editorBox.X+80, editorBox.Y+editorBox.H-12)
	if got := doc.Text().String(); got != "First\nThird\nSecond" {
		t.Fatalf("drag after closing a menu = %q", got)
	}
}
