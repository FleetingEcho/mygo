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

// States Markdown does not read back at all must not stop the source either:
// once the caret has gone on, they are written as well as Markdown can, with
// what is typed from then on, and the lines nobody touched stand.
func TestMarkdownSourceWritesWhatItCannotReadBack(t *testing.T) {
	const source = "Intro __kept__ line.\n\n" +
		"$$\nx^2\n$$\n\n" +
		"| a | b |\n|---|---|\n| c | d |\n\n" +
		"* __star__ item\n\n" +
		"Last paragraph.\n"
	for _, c := range []struct {
		name    string
		edit    func(d *Document, formula, cell int)
		written string
	}{
		{"a formula quoted", func(d *Document, formula, _ int) {
			d.SetSelection(formula, formula)
			d.ToggleQuote()
		}, "x^2"},
		{"a picture in a table's cell", func(d *Document, _, cell int) {
			d.SetSelection(cell, cell)
			d.Edit(func(e *Edit) {
				e.ReplaceString(cell, cell, "\n\n", Attributes{})
				e.FormatParagraphs(cell+1, cell+1, func(p *ParagraphStyle) { *p = ParagraphStyle{} })
				e.ReplaceString(cell+1, cell+1, string(ObjectReplacement),
					Attributes{Attachment: &Attachment{Kind: ImageObject, URL: "assets/new.png", Name: "new"}})
			})
		}, "assets/new.png"},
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
		formula := find(string(ObjectReplacement))
		c.edit(doc, formula, find("c\td"))
		if _, err := src.Sync(); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		for _, typed := range []string{"One. ", "Two. "} {
			last := find("Last paragraph.")
			doc.Edit(func(e *Edit) {
				e.ReplaceString(last, last, typed, Attributes{})
				e.Select(last+len(typed), last+len(typed))
			})
			if _, err := src.Sync(); err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
		}
		got := src.Raw().String()
		for _, want := range []string{c.written, "One. Two. Last paragraph.", "Intro __kept__ line.", "* __star__ item"} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: the source has no %q:\n%s", c.name, want, got)
			}
		}
		// The source edited by hand is read afresh.
		src.Raw().Set("Replaced.\n")
		if _, err := src.Sync(); err != nil || doc.Text().String() != "Replaced." {
			t.Errorf("%s: the source was not read again: %v %q", c.name, err, doc.Text().String())
		}
	}
}
