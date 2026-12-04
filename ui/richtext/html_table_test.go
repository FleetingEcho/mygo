package richtext

import (
	"slices"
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
