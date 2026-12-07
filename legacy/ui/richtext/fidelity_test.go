package richtext

import (
	"testing"

	"github.com/egoist/mygo/legacy/ui"
)

// Editing the source of a bound document keeps both in step as front matter
// comes and goes.
func TestMarkdownSourceFollowsFrontMatter(t *testing.T) {
	options := MarkdownSourceOptions{PreserveSoftBreaks: true, Extensions: true}
	read := func(s string) Text {
		return ParseMarkdownWith(s, MarkdownOptions{PreserveSoftBreaks: true, Extensions: true})
	}
	raw := "---\n\nintro\n\ntitle: x\n\nbody\n\nlast"
	doc := NewDocument(read(raw))
	source, err := NewMarkdownSourceWithOptions(doc, ui.NewTextBuffer(raw), options)
	if err != nil {
		t.Fatal(err)
	}
	step := func(what string, from, to int, text string) {
		t.Helper()
		source.Raw().Replace(from, to, text)
		if _, err := source.Sync(); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		want := read(source.Raw().String())
		if got := doc.Text(); got.String() != want.String() || got.Markdown() != want.Markdown() {
			t.Fatalf("%s: rich %q, source reads %q", what, got.Markdown(), want.Markdown())
		}
	}
	end := source.Raw().Len()
	step("closing fence far down", end, end, "\n---\n\nafter")
	if doc.Text().ParagraphStyleAt(0).Verbatim != YAMLFrontMatter {
		t.Fatal("no front matter")
	}
	step("typing inside", 4, 4, "a")
	step("typing after", source.Raw().Len(), source.Raw().Len(), "!")
	step("opening fence broken", 0, 1, "")
	step("and back", 0, 0, "-")
	if doc.Text().ParagraphStyleAt(0).Verbatim != YAMLFrontMatter {
		t.Fatal("no front matter again")
	}
	// A rule further down in a part parsed alone is no front matter.
	step("rules below", source.Raw().Len(), source.Raw().Len(), "\n\n---\n\nx\n\n---\n\ny")
}
