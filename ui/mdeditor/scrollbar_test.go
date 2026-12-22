package mdeditor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The scroll bar runs down the editor's right edge, not the text column's, and
// its thumb drags the document.
func TestScrollbarAtTheRightEdge(t *testing.T) {
	doc := NewDocument(strings.Repeat("A paragraph.\n\n", 100))
	doc.SetSelection(0, 0)
	tt := ui.NewTester(func() { Editor(doc, Options{Preset: Notion}) }, 1400, 600)
	tt.Frame()
	tt.Frame()
	offset := func() float32 { o, _, _ := doc.Rich().ScrollExtent(); return o }
	_, view, content := doc.Rich().ScrollExtent()
	if content <= view || offset() != 0 {
		t.Fatalf("offset %v of %v in %v", offset(), content, view)
	}
	x := float32(1394)
	area, ok := tt.Find(DefaultMessages().Document)
	if !ok || area.X+area.W > x-50 {
		t.Fatalf("the text's column reaches %v", area.X+area.W)
	}
	tt.MoveTo(ui.Point{X: x, Y: area.Y + 10})
	tt.PressButton(ui.Point{X: x, Y: area.Y + 10}, 0, 1)
	tt.MoveTo(ui.Point{X: x, Y: area.Y + 200})
	tt.ReleaseButton(ui.Point{X: x, Y: area.Y + 200}, 0)
	tt.Frame()
	if offset() < view {
		t.Fatalf("dragging the thumb scrolled %v", offset())
	}
}
