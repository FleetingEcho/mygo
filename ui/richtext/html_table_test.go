package richtext

import (
	"slices"
	"strings"
	"testing"
)

// An HTML table, as a README lays out its pictures, is a table of the text:
// a row a paragraph, a cell's lines joined by line breaks.
func TestParseHTMLTableIsATable(t *testing.T) {
	text := ParseHTML(`<table>
  <tr><td width="50%"><img src="a.png" alt="A"><br><sub>Overview</sub></td><td>History</td></tr>
  <tr><td>Graph</td><td>Branches</td></tr>
</table>`)
	paras := slices.Collect(func(yield func(Paragraph) bool) {
		for _, p := range text.Paragraphs() {
			if !yield(p) {
				return
			}
		}
	})
	if len(paras) != 2 {
		t.Fatalf("%d paragraphs, want a row each", len(paras))
	}
	if paras[0].Style.Row != HeaderRow || paras[1].Style.Row != BodyRow {
		t.Errorf("rows %v, %v", paras[0].Style.Row, paras[1].Style.Row)
	}
	var plain [2]string
	for i, p := range paras {
		for _, r := range p.Runs {
			plain[i] += r.Text
		}
	}
	if got := plain[1]; got != "Graph\tBranches" {
		t.Errorf("second row %q", got)
	}
	if n := len(splitCells(paras[0].Runs)); n != 2 {
		t.Errorf("first row has %d cells, want 2", n)
	}
}

// A table the document has as HTML stays HTML when its text is edited: the
// pictures side by side are not made a table of pipes.
func TestHTMLTableIsWrittenAsHTML(t *testing.T) {
	const src = "<table>\n  <tr>\n    <td><img src=\"a.png\" alt=\"A\"><br><sub>One</sub></td>\n    <td><sub>Two</sub></td>\n  </tr>\n</table>"
	got := ParseMarkdownWith(src, MarkdownOptions{Extensions: true}).Markdown()
	for _, want := range []string{"<table>", `<img src="a.png" alt="A">`, "<br><sub>One</sub></td>", "<td><sub>Two</sub></td>", "</table>"} {
		if !strings.Contains(got, want) {
			t.Errorf("Markdown lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "| ---") {
		t.Errorf("written as pipes:\n%s", got)
	}
}
