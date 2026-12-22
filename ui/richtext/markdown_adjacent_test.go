package richtext

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Blocks of code next to each other stay apart, through edits of the text and
// of its source, and saving.
func TestAdjacentCodeBlocks(t *testing.T) {
	const source = "para\n\n```go\na\n```\n\n```go\nb\n```\n\n```\nc\n```\n\nend\n"
	open := func(t *testing.T) (*Document, *ui.TextBuffer, *MarkdownSource) {
		doc := NewDocument(ParseMarkdown(source))
		raw := new(ui.TextBuffer)
		raw.Replace(0, 0, source)
		s, err := NewMarkdownSource(doc, raw)
		if err != nil {
			t.Fatal(err)
		}
		return doc, raw, s
	}
	sync := func(t *testing.T, s *MarkdownSource) {
		if _, err := s.Sync(); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := ParseMarkdown(source).Markdown(), strings.TrimSuffix(source, "\n"); got != want {
		t.Errorf("written whole %q, want %q", got, want)
	}
	// Typing at the end of every line, one at a time.
	for _, word := range []string{"para", "a", "b", "c", "end"} {
		t.Run("text "+word, func(t *testing.T) {
			doc, raw, s := open(t)
			at := 0
			for start, p := range doc.Text().Paragraphs() {
				if plainOf(p) == word {
					at = start + len(word)
				}
			}
			doc.Edit(func(e *Edit) { e.ReplaceString(at, at, "Z", Attributes{}) })
			sync(t, s)
			if want := strings.TrimPrefix(strings.Replace("\n"+source, "\n"+word+"\n", "\n"+word+"Z\n", 1), "\n"); raw.String() != want {
				t.Errorf("source %q, want %q", raw.String(), want)
			}
		})
	}
	// Blocks coming and going in the source, as the document reads it.
	doc, raw, s := open(t)
	for _, edit := range []struct{ old, new string }{
		{"para\n\n", "para\n\n```go\nfirst\n```\n\n"},
		{"```go\na\n```\n\n", ""},
		{"```go\nb\n```", "```go\nb\n```\n\n```go\nmore\n```"},
		{"```go\nfirst\n```\n\n", "text\n\n"},
		{"text\n\n", ""},
		{"para\n\n", "```go\ntop\n```\n\n"},
	} {
		at := strings.Index(raw.String(), edit.old)
		raw.Replace(at, at+len(edit.old), edit.new)
		sync(t, s)
		if got, want := doc.Text(), ParseMarkdown(raw.String()); !got.Equal(want) {
			t.Fatalf("after %q to %q: %q, want %q (%s)", edit.old, edit.new, got.Markdown(), want.Markdown(), firstRichDifference(got, want))
		}
	}
}
