package mdeditor

import (
	"encoding/csv"
	"strings"

	"github.com/egoist/mygo/ui/richtext"
)

// pasteParser reads plain text pasted into doc as Markdown, when it looks like
// some: Markdown copied from a terminal or a web page then arrives formatted.
// Paste and match style leaves it as it is.
func pasteParser(doc *Document, opts Options) func(string) (richtext.Text, bool) {
	if opts.NoMarkdownPaste {
		return nil
	}
	return func(s string) (richtext.Text, bool) {
		if anchor, caret := doc.Selection(); min(anchor, caret) > 0 {
			// Not the start of the document, where front matter is.
			s = "\n" + s
		}
		text := richtext.ParseMarkdownWith(s, doc.options())
		return text, looksLikeMarkdown(s, text)
	}
}

// looksLikeMarkdown reports whether text, read from s, holds anything that
// Markdown made of its marks. Text without is pasted as it is, its characters
// and lines untouched.
func looksLikeMarkdown(s string, text richtext.Text) bool {
	fenced := strings.Contains(s, "```") || strings.Contains(s, "~~~")
	for _, p := range text.Paragraphs() {
		st := p.Style
		if st.Heading > 0 || st.List != richtext.NoList || st.Quote || st.Rule || st.Row != richtext.NoRow || st.CodeBlock && fenced {
			return true
		}
		for _, r := range p.Runs {
			a := r.Attributes
			if a.Bold() || a.Italic || a.Strikethrough || a.Code {
				return true
			}
			if a.Attachment != nil && a.Attachment.Kind != richtext.HTMLObject {
				return true
			}
			// An address alone becomes a link only where it was written as
			// one: pasted into [text]( ) it has to stay an address.
			if a.Link != "" && strings.Contains(s, "](") {
				return true
			}
		}
	}
	return false
}

// breakLine starts a line within the paragraph, as Shift-Enter does in Typora:
// a line of the Markdown, not a paragraph of its own. It reports false where
// there are no such lines, in code, tables and headings.
func breakLine(doc *Document) bool {
	anchor, caret := doc.Selection()
	from, to := min(anchor, caret), max(anchor, caret)
	st := doc.Text().ParagraphStyleAt(from)
	if st.CodeBlock || st.Row != richtext.NoRow || st.Heading > 0 || st.Rule {
		return false
	}
	attributes := doc.Formatting().Attributes
	attributes.Link, attributes.Code, attributes.Attachment, attributes.SoftBreak = "", false, nil, true
	doc.Edit(func(e *richtext.Edit) {
		e.ReplaceString(from, to, string(richtext.CellLineBreak), attributes)
		e.Select(from+1, from+1)
	})
	return true
}

// spreadsheetCells recognizes the tab-separated text spreadsheets put
// beside HTML. A single column is ambiguous with ordinary multiline prose.
func spreadsheetCells(s string) [][]string {
	if !strings.Contains(s, "\t") {
		return nil
	}
	reader := csv.NewReader(strings.NewReader(s))
	reader.Comma = '\t'
	rows, err := reader.ReadAll()
	if err != nil || len(rows) == 0 || len(rows[0]) < 2 {
		return nil
	}
	return rows
}
