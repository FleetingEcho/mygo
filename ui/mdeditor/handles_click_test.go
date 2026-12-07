package mdeditor

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestClickingTheStartOfALineWithHandlesShown clicks the first characters of
// the line the caret is in, while the block handles beside it are shown: the
// handles' hidden menu anchor must not cover them.
func TestClickingTheStartOfALineWithHandlesShown(t *testing.T) {
	doc := NewDocument("# 第一梯队名单\n\n正文 text")
	tt := ui.NewTester(func() { Editor(doc, Options{Preset: Notion}) }, 900, 400)
	tt.Frame()
	box, _ := tt.Find("Markdown document")
	rects, _ := doc.RangeRects(0, 4)
	y := box.Y + rects[0].Y + rects[0].H/2
	tt.Click("Markdown document")
	doc.SetSelection(6, 6)
	tt.Frame()
	tt.Frame()
	for _, dx := range []float32{3, 70, 3, 12, 3} {
		x := box.X + dx
		tt.MoveTo(ui.Point{X: x, Y: y})
		tt.Frame()
		tt.Advance(1e9)
		tt.Press(ui.Point{X: x, Y: y}, 0)
		tt.Release(ui.Point{X: x, Y: y})
		tt.Frame()
		tt.Advance(1e9)
		if a, c := doc.Selection(); dx < 14 && (a > 1 || c > 1) {
			t.Fatalf("a click %v DIPs into the line left the caret at %d", dx, c)
		}
	}
}
