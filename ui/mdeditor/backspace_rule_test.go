package mdeditor

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Backspace at the start of a styled block takes away the divider above it
// first, and keeps the block's style.
func TestBackspaceAfterDividerDeletesItKeepingTheHeading(t *testing.T) {
	doc := NewDocument("para\n\n---\n\n## Title\n\ntext")
	tt := ui.NewTester(func(c *ui.Context) { Editor(c, doc, Options{Preset: Notion}) }, 900, 600)
	tt.Frame()
	r, ok := tt.Find("Markdown document")
	if !ok {
		t.Fatal("no document")
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	i := len([]rune("para\n\n"))
	doc.SetSelection(i, i)
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if got, want := doc.Markdown(), "para\n\n## Title\n\ntext"; got != want {
		t.Fatalf("after Backspace: %q, want %q", got, want)
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if got, want := doc.Markdown(), "para\n\nTitle\n\ntext"; got != want {
		t.Fatalf("after a second Backspace: %q, want %q", got, want)
	}
}
