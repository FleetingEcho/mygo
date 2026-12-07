package mdeditor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/legacy/ui"
)

func TestDocumentScrollbarAtViewportEdge(t *testing.T) {
	doc := NewDocument("# First\n\n" + strings.Repeat("A paragraph to scroll through.\n\n", 70))
	doc.SetSelection(2, 2)
	chrome := ui.LightTheme()
	thumb := ui.RGB(240, 20, 100)
	chrome.ScrollbarStyle.Thumb = thumb
	var text ui.Rect
	tt := ui.NewTester(func(c *ui.Context) {
		text = Editor(c, doc, Options{Preset: Notion, Theme: &Theme{Chrome: chrome}}).Bounds()
	}, 900, 600)
	track, ok := tt.Find("Document scrollbar")
	if !ok || track.X+track.W != 900 || track.X <= text.X+text.W {
		t.Fatalf("scrollbar box = %+v, text box = %+v", track, text)
	}
	rail, ok := tt.Find("Table of contents")
	if !ok || rail.X+rail.W >= track.X {
		t.Fatalf("outline overlaps scrollbar: %+v and %+v", rail, track)
	}
	tt.Move(text.X+30, text.Y+40)
	x, y := track.X+track.W/2, track.Y+10
	shot := tt.Image()
	r, g, b, _ := shot.At(int(x), int(y)).RGBA()
	if uint8(r>>8) != thumb.R || uint8(g>>8) != thumb.G || uint8(b>>8) != thumb.B {
		t.Fatalf("thumb not painted at the right edge: got RGB(%d, %d, %d)", r>>8, g>>8, b>>8)
	}
	tt.Press(x, y)
	tt.Move(x, y+track.H/2)
	tt.Release(x, y+track.H/2)
	if doc.VisibleParagraphs()[0].Index == 0 {
		t.Fatal("dragging the thumb did not scroll the document")
	}
	if a, z := doc.Selection(); a != 2 || z != 2 {
		t.Fatalf("using the scrollbar moved the selection to %d..%d", a, z)
	}
	tt.ClickAt(x, track.Y+1)
	if doc.VisibleParagraphs()[0].Index != 0 {
		t.Fatal("clicking the top of the track did not scroll back to the start")
	}
}
