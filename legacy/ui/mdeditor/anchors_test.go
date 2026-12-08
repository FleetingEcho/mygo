package mdeditor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/legacy/ui"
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
			doc := NewDocument("[a link long enough to be clicked in the middle](" + c.link + ")\n\n# Alpha\n\n" + filler + c.heading + "\n\n" + filler)
			tt := ui.NewTester(func(ctx *ui.Context) { Editor(ctx, doc, Options{ReadOnly: readOnly}).Fill() }, 900, 600)
			tt.Frame()
			doc.SetSelection(0, 0)
			doc.ScrollToParagraph(0, ui.ScrollStart)
			tt.Frame()
			boxes := doc.VisibleParagraphs()
			view, ok := tt.Find("Markdown document")
			if !ok || len(boxes) == 0 || boxes[0].Index != 0 {
				t.Fatalf("the link is not in view: %v", boxes)
			}
			tt.ClickAt(view.X+100, view.Y+boxes[0].Top+boxes[0].Height/2)
			for range 60 {
				tt.Frame()
			}
			_, caret := doc.Selection()
			text := []rune(doc.Text().String())
			title := strings.TrimPrefix(c.heading, "# ")
			if !strings.HasSuffix(string(text[:caret]), title) || caret < 100 {
				t.Errorf("%s (read only %v): caret %d is not at the end of %q", c.link, readOnly, caret, title)
			}
			if doc.VisibleParagraphs()[0].Index == 0 {
				t.Errorf("%s (read only %v): the view did not move", c.link, readOnly)
			}
		}
	}
}
