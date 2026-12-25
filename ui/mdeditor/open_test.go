package mdeditor

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestDroppedMarkdownGoesToTheApp drops files on editors that take Markdown
// files, in the visual editor, its source, and read-only.
func TestDroppedMarkdownGoesToTheApp(t *testing.T) {
	for _, mode := range []string{"editor", "source", "read-only"} {
		t.Run(mode, func(t *testing.T) {
			doc := NewDocument("text")
			var opened []string
			var errors []error
			opts := Options{
				Preset: Notion, SourceMode: true, ReadOnly: mode == "read-only",
				OpenMarkdown: func(path string) { opened = append(opened, path) },
				OnError:      func(err error) { errors = append(errors, err) },
			}
			tt := ui.NewTester(func() { Editor(doc, opts) }, 900, 600)
			if mode == "source" {
				openSource(t, tt)
			}
			tt.DropFiles(ui.Point{X: 450, Y: 300}, "/a/picture.png", "/a/one.markdown", "/a/two.md")
			if want := []string{"/a/one.markdown", "/a/two.md"}; !slices.Equal(opened, want) {
				t.Errorf("opened %q, want %q", opened, want)
			}
			if len(errors) != 0 {
				t.Errorf("errors: %v", errors)
			}
			tt.DropFiles(ui.Point{X: 450, Y: 300}, "/a/archive.zip")
			if len(opened) != 2 || len(errors) != 1 || errors[0].Error() != "archive.zip is not a Markdown file" {
				t.Errorf("opened %q, errors %v", opened, errors)
			}
			if doc.Text().String() != "text" {
				t.Errorf("the editor changed the document: %q", doc.Text().String())
			}
		})
	}
}
