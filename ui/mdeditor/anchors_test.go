package mdeditor

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// A hand-written table of contents links headings by their slugs, which a
// click follows whether the document is being edited or only read.
func TestAnchorLinkGoesToItsHeading(t *testing.T) {
	filler := strings.Repeat("filler line of text\n\n", 60)
	for _, c := range []struct{ link, heading string }{
		{"#beta", "# Beta"},
		{"#%E5%AE%89%E8%A3%85-%E6%8C%87%E5%8D%97", "# 安装 指南"},
		{"#alpha-1", "# Alpha"},
	} {
		for _, readOnly := range []bool{false, true} {
			doc := NewDocument("[a link](" + c.link + ")\n\n# Alpha\n\n" + filler + c.heading + "\n\n" + filler)
			tt := ui.NewTester(func() { Editor(doc, Options{ReadOnly: readOnly}) }, 900, 600)
			tt.Frame()
			r, ok := doc.RangeRects(1, 4)
			view, found := tt.Find("Markdown document")
			if !ok || !found || len(r) == 0 {
				t.Fatal("the link is not shown")
			}
			tt.ClickAt(ui.Point{X: view.X + r[0].X + r[0].W/2, Y: view.Y + r[0].Y + r[0].H/2})
			for range 60 {
				tt.Advance(16 * time.Millisecond)
				tt.Frame()
			}
			_, caret := doc.Selection()
			text := []rune(doc.Text().String())
			title := strings.TrimPrefix(c.heading, "# ")
			if !strings.HasSuffix(string(text[:caret]), title) || caret < 100 {
				t.Errorf("%s (read only %v): caret %d is not at the end of %q", c.link, readOnly, caret, title)
			}
			if boxes := doc.VisibleParagraphs(); len(boxes) == 0 || boxes[0].Index == 0 {
				t.Errorf("%s (read only %v): the view did not move", c.link, readOnly)
			}
		}
	}
}
