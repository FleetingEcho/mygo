package richtext

import (
	"strings"
	"testing"
)

// Edits after which the source stopped following the editor: Markdown read back
// otherwise than the document, and every later edit waited with it. Each is
// written now, as is what is typed afterwards, and the lines nobody edited stay
// as the author wrote them.
func TestMarkdownSourceKeepsWritingAfterAwkwardEdits(t *testing.T) {
	const source = "Soft first\nsoft second\n\n" +
		"- [ ] task one\n- [x] task two\n\n" +
		"* __star__ item\n* _other_ item\n\n" +
		"|a|b|\n|---|--:|\n|c  |d|\n\n" +
		"Last paragraph.\n"
	for _, c := range []struct {
		name, at string
		edit     func(*Document)
		written  string
	}{
		{"heading of a soft-broken paragraph", "Soft first", func(d *Document) { d.SetHeading(2) }, "## Soft first<br>soft second"},
		{"tab on a list's first item", "task one", func(d *Document) { d.Indent(1) }, "- [ ] task one"},
		{"a new footnote, still empty", "task two", func(d *Document) {
			_, at := d.Selection()
			d.Edit(func(e *Edit) {
				note := func(kind ObjectKind) Attributes {
					return Attributes{Attachment: &Attachment{Kind: kind, Name: "1", Source: "1"}}
				}
				e.ReplaceString(at, at, string(ObjectReplacement), note(FootnoteReference))
				end := e.Text().Len()
				e.ReplaceString(end, end, "\n"+string(ObjectReplacement), note(FootnoteDefinition))
				e.ReplaceString(end, end+1, "\n", Attributes{})
				e.FormatParagraphs(end+1, end+1, func(p *ParagraphStyle) { *p = ParagraphStyle{} })
				e.Select(at+1, at+1)
			})
		}, "[^1]:"},
	} {
		doc := NewDocument(Text{})
		src, err := NewMarkdownSourceWithOptions(doc, nil, MarkdownSourceOptions{PreserveSoftBreaks: true, Extensions: true})
		if err != nil {
			t.Fatal(err)
		}
		src.Raw().Set(source)
		if _, err := src.Sync(); err != nil {
			t.Fatal(err)
		}
		find := func(s string) int {
			text := doc.Text().String()
			return len([]rune(text[:strings.Index(text, s)]))
		}
		at := find(c.at)
		doc.SetSelection(at, at)
		c.edit(doc)
		if _, err := src.Sync(); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		last := find("Last paragraph.")
		doc.Edit(func(e *Edit) {
			e.ReplaceString(last, last, "Typed. ", Attributes{})
			e.Select(last+7, last+7)
		})
		if _, err := src.Sync(); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		got := src.Raw().String()
		for _, want := range []string{c.written, "Typed. Last paragraph.", "* __star__ item\n* _other_ item", "|a|b|\n|---|--:|\n|c  |d|"} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: the source has no %q:\n%s", c.name, want, got)
			}
		}
	}
}
