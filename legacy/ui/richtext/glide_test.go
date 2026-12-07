package richtext

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/legacy/ui"
)

func TestGlideToParagraph(t *testing.T) {
	for _, reduce := range []bool{false, true} {
		doc := NewDocument(NewText(strings.Repeat("line\n", 400) + "end"))
		tt := ui.NewTesterWith(func(c *ui.Context) { Editor(c, doc).Fill() }, 400, 300,
			ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: reduce}})
		top := func() int { return doc.VisibleParagraphs()[0].Index }
		run := func() {
			for range 60 {
				tt.Advance(16 * time.Millisecond)
			}
		}
		doc.SetSelection(0, 0)
		tt.Frame()
		doc.GlideToParagraph(200, ui.ScrollStart)
		tt.Frame()
		tt.Advance(100 * time.Millisecond)
		way := top()
		// A long way starts near its end, and is not travelled at once.
		if !reduce && (way < 150 || way >= 199) {
			t.Fatalf("on the way at paragraph %d", way)
		}
		if reduce && way < 199 {
			t.Fatalf("less motion: at paragraph %d", way)
		}
		run()
		if got := top(); got < 199 || got > 200 {
			t.Fatalf("less motion %v: arrived at paragraph %d", reduce, got)
		}
		if reduce {
			continue
		}
		// A caret moved just before does not jump the view there first.
		doc.SetSelection(0, 0)
		doc.GlideToParagraph(190, ui.ScrollStart)
		tt.Frame()
		tt.Advance(50 * time.Millisecond)
		if got := top(); got < 189 {
			t.Fatalf("jumped to the caret: paragraph %d", got)
		}
		run()
		// Scrolling takes over.
		doc.GlideToParagraph(210, ui.ScrollStart)
		tt.Frame()
		tt.Advance(50 * time.Millisecond)
		tt.Scroll(200, 150, 0, -1000)
		at := top()
		run()
		if got := top(); got != at || got >= 200 {
			t.Fatalf("the glide went on over a scroll: from %d to %d", at, got)
		}
	}
}
