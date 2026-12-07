package mdeditor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The controls of a block scrolled partly above the view stay within the
// editor, not over the toolbar and what is above it; they leave with it.
func TestBlockControlsStayWithinTheEditor(t *testing.T) {
	doc := NewDocument(strings.Repeat("a long paragraph that wraps ", 60) + "\n\n" + strings.Repeat("next\n\n", 60))
	doc.SetSelection(0, 0)
	var bounds ui.Rect
	tt := ui.NewTester(func() {
		trackBounds(&bounds, Editor(doc, Options{Preset: Notion}))
	}, 700, 500)
	tt.Frame()
	top := bounds.Y
	for _, by := range []float32{40, 80, 120} {
		doc.ScrollBy(by)
		tt.Frame()
		tt.Frame()
		tt.MoveTo(ui.Point{X: bounds.X + 40, Y: top + 10})
		tt.Frame()
		grip, ok := tt.Find("Block menu and drag")
		if !ok {
			t.Fatalf("scrolled by %v: no block controls ", by)
		}
		if grip.Y < top {
			t.Fatalf("scrolled by %v: controls at %v, above the editor at %v", by, grip.Y, top)
		}
	}
}
