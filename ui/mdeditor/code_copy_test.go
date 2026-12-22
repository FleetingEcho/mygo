package mdeditor

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestCodeBlockCopyButton(t *testing.T) {
	for _, readOnly := range []bool{false, true} {
		doc := NewDocument("Intro.\n\n```go\nfunc main() {\n\tprintln(\"你好\")\n}\n```\n\nBetween.\n\n```\nsecond\n```\n\nEnd.")
		doc.SetSelection(0, 0)
		tt := ui.NewTester(func() { Editor(doc, Options{Preset: Notion, ReadOnly: readOnly}) }, 900, 600)
		tt.Frame()
		if _, ok := tt.Find("Copy code"); ok {
			t.Fatalf("read only %v: a copy button shows away from code", readOnly)
		}
		boxes := doc.VisibleParagraphs()
		text, ok := tt.Find("Markdown document")
		if !ok {
			t.Fatal("no document")
		}
		over := func(paragraph int) {
			box := boxes[paragraph]
			tt.MoveTo(ui.Point{X: text.X + text.W/2, Y: text.Y + box.Top + box.Height/2})
			tt.Frame()
		}
		over(2) // the second line of the first block
		if err := tt.Click("Copy code"); err != nil {
			t.Fatalf("read only %v: %v", readOnly, err)
		}
		if got, want := tt.Clipboard(), "func main() {\n\tprintln(\"你好\")\n}"; got != want {
			t.Fatalf("read only %v: copied %q", readOnly, got)
		}
		tt.Frame()
		if _, ok := tt.Find("Copied"); !ok {
			t.Fatalf("read only %v: the button does not say it copied", readOnly)
		}
		tt.Advance(2 * time.Second)
		if _, ok := tt.Find("Copied"); ok {
			t.Fatalf("read only %v: still says it copied", readOnly)
		}
		over(5) // the second block
		if err := tt.Click("Copy code"); err != nil {
			t.Fatalf("read only %v: %v", readOnly, err)
		}
		if got := tt.Clipboard(); got != "second" {
			t.Fatalf("read only %v: copied %q", readOnly, got)
		}
		over(0)
		if _, ok := tt.Find("Copied"); ok {
			t.Fatalf("read only %v: the button stays after the pointer left", readOnly)
		}
		// The caret's block has one without a pointer over it.
		tt.Advance(2 * time.Second)
		at, _ := doc.Text().ParagraphRange(boxes[5].Start)
		doc.SetSelection(at, at)
		tt.Frame()
		tt.Frame()
		if _, ok := tt.Find("Copy code"); !ok {
			t.Fatalf("read only %v: the caret's block has no copy button", readOnly)
		}
	}
}
