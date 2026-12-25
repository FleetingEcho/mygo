package richtext

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// PlainTasksDone leaves the text of a task done as that of one to do.
func TestPlainTasksDone(t *testing.T) {
	for _, plain := range []bool{false, true} {
		doc := NewDocument(ParseMarkdown("- [x] done\n"))
		var ed *editor
		madeEditor = func(e *editor) { ed = e }
		tt := ui.NewTester(func() { Editor(doc, EditorOptions{Theme: &Theme{PlainTasksDone: plain}}) }, 300, 200)
		madeEditor = nil
		tt.Frame()
		if got := ed.look.PlainTasksDone; got != plain {
			t.Errorf("the look has %v, want %v", got, plain)
		}
		r, _ := ed.look.runLookOf(Attributes{}, doc.Text().ParagraphStyleAt(0))
		if r.strike == plain {
			t.Errorf("PlainTasksDone %v: struck through %v", plain, r.strike)
		}
		tt.Close()
	}
}
