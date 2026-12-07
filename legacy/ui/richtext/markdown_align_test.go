package richtext

import (
	"testing"

	"github.com/egoist/mygo/legacy/ui"
)

// An aligned paragraph is HTML in Markdown, so that what is copied or saved
// opens aligned again.
func TestMarkdownKeepsAlignment(t *testing.T) {
	for _, md := range []string{
		`<p align="center">A centered paragraph</p>`,
		`<p align="right">Right with <b>bold</b>, <i>italic</i>, <code>a &lt; b</code> and <a href="https://example.com/">a link</a></p>`,
		`<p align="justify">Justified * not a list [nor] a link</p>`,
		`<p style="text-align:justify;text-align-last:center">Justified, ending centered</p>`,
		`<h2 align="center">A heading</h2>`,
		`<p align="center"><img src="a.png" alt="logo" width="120"></p>`,
		`> <p align="center">quoted</p>`,
		"before\n\n<p align=\"center\">between</p>\n\nafter",
	} {
		for _, opts := range []MarkdownOptions{{}, {Extensions: true, PreserveSoftBreaks: true}} {
			text := ParseMarkdownWith(md, opts)
			if got := text.Markdown(); got != md {
				t.Errorf("%+v: %q was written %q", opts, md, got)
			}
		}
	}
	// As written before, and as the editor reads others'.
	text := ParseMarkdown(`<p style="text-align:center">A centered paragraph</p>`)
	if got := text.Markdown(); got != `<p align="center">A centered paragraph</p>` || text.ParagraphStyleAt(0).Align != ui.Center {
		t.Errorf("styled paragraph: %q", got)
	}
	// What was aligned in the editor.
	doc := NewDocument(NewText("title\nitem"))
	doc.Edit(func(e *Edit) {
		e.FormatParagraphs(0, 10, func(s *ParagraphStyle) { s.Align = ui.End })
		e.FormatParagraphs(6, 6, func(s *ParagraphStyle) { s.List = Bullets })
	})
	if got, want := doc.Text().Markdown(), "<p align=\"right\">title</p>\n\n- item"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Math in an aligned paragraph is kept, the alignment given up: HTML would not
// read the math back.
func TestMarkdownKeepsMathOverAlignment(t *testing.T) {
	text := ParseMarkdownWith("energy $E=mc^2$", MarkdownOptions{Extensions: true})
	doc := NewDocument(text)
	doc.Edit(func(e *Edit) { e.FormatParagraphs(0, 0, func(s *ParagraphStyle) { s.Align = ui.Center }) })
	if got := doc.Text().Markdown(); got != "energy $E=mc^2$" {
		t.Errorf("got %q", got)
	}
}

// An empty aligned paragraph stays one in the live source.
func TestEmptyAlignedParagraphReadsBack(t *testing.T) {
	doc := NewDocument(NewText("a\n\nb"))
	doc.Edit(func(e *Edit) { e.FormatParagraphs(2, 2, func(s *ParagraphStyle) { s.Align = ui.Center }) })
	md := doc.Text().markdown(true)
	back := ParseMarkdownWith(md, MarkdownOptions{Extensions: true, PreserveSoftBreaks: true})
	if back.ParagraphCount() != 3 || back.ParagraphStyleAt(2).Align != ui.Center || back.ParagraphStyleAt(2).CodeBlock {
		t.Errorf("%q read back as %q, %+v", md, back.String(), back.ParagraphStyleAt(2))
	}
}
