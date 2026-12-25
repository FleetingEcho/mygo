package mdeditor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSortFromTableActions(t *testing.T) {
	doc := NewDocument("| Name | Size |\n| --- | --- |\n| b | 10 |\n| a | 9 |")
	doc.SetSelection(strings.Index(doc.Text().String(), "10"), strings.Index(doc.Text().String(), "10"))
	reversed := func(a, b string) int { return strings.Compare(b, a) }
	tt := ui.NewTester(func() { Editor(doc, Options{Preset: Notion, CompareText: reversed}) }, 900, 600)
	pick := func(item, want string) {
		t.Helper()
		tt.Frame() // the button goes beside the caret's row
		tt.Frame()
		if err := tt.Click("Table actions"); err != nil {
			t.Fatal(err)
		}
		if err := choose(tt, item); err != nil {
			t.Fatal(err)
		}
		if got := doc.Text().String(); got != want {
			t.Fatalf("%s: %q, want %q", item, got, want)
		}
	}
	pick("Sort ascending", "Name\tSize\na\t9\nb\t10")
	pick("Sort descending", "Name\tSize\nb\t10\na\t9")
	doc.SetSelection(10, 10)
	pick("Sort descending", "Name\tSize\na\t9\nb\t10") // by the app's order
}
