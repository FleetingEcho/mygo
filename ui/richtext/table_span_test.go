package richtext

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func htmlRows(s string) (texts, spans []string) {
	for _, p := range ParseMarkdownWith(s, MarkdownOptions{Extensions: true}).Paragraphs() {
		var b strings.Builder
		for _, r := range p.Runs {
			b.WriteString(r.Text)
		}
		texts, spans = append(texts, b.String()), append(spans, p.Style.CellSpans)
	}
	return texts, spans
}

// Cells go to the columns browsers put them in, past those that span theirs.
func TestHTMLTableSpans(t *testing.T) {
	for _, c := range []struct{ name, src, texts, spans string }{
		{"a row of one", `<tr><td>a</td><td>b</td></tr><tr><td colspan="2">c</td></tr>`, "a\tb|c\t", "|21"},
		{"cells after it", `<tr><td colspan="2">a</td><td>b</td></tr><tr><td>c</td><td>d</td><td>e</td></tr>`, "a\t\tb|c\td\te", "211|"},
		{"more than there are", `<tr><td>a</td><td>b</td></tr><tr><td colspan="100">c</td></tr>`, "a\tb|c\t", "|21"},
		{"every row", `<tr><td colspan="3">a</td></tr><tr><td colspan="3">b</td></tr>`, "a|b", "|"},
		{"rows", `<tr><td rowspan="2">a</td><td>b</td></tr><tr><td>c</td></tr><tr><td>d</td><td>e</td></tr>`, "a\tb|\tc|d\te", "||"},
		{"not a number", `<tr><td>a</td><td>b</td></tr><tr><td colspan="x">c</td></tr>`, "a\tb|c\t", "|"},
	} {
		texts, spans := htmlRows("<table>" + c.src + "</table>")
		if got := strings.Join(texts, "|"); got != c.texts {
			t.Errorf("%s: rows %q, want %q", c.name, got, c.texts)
		}
		if got := strings.Join(spans, "|"); got != c.spans {
			t.Errorf("%s: spans %q, want %q", c.name, got, c.spans)
		}
	}
}

const spanTable = "<table>\n  <tr>\n    <td>a</td>\n    <td>b</td>\n  </tr>\n  <tr>\n    <td colspan=\"2\">wide</td>\n  </tr>\n  <tr>\n    <td>c</td>\n    <td>d</td>\n  </tr>\n</table>"

func TestHTMLTableSpanIsWritten(t *testing.T) {
	text := ParseMarkdownWith(spanTable, MarkdownOptions{Extensions: true})
	if got := strings.TrimSpace(text.Markdown()); got != spanTable {
		t.Errorf("written as\n%s", got)
	}
	// Text in a cell it spans shows, in a cell of its own.
	at := strings.Index(text.String(), "wide") + len("wide\t")
	if got := text.ReplaceString(at, at, "x", Attributes{}).Markdown(); !strings.Contains(got, "<td>wide</td>\n    <td>x</td>") {
		t.Errorf("the text in the cell spanned is lost:\n%s", got)
	}
}

// A cell over two columns is as wide as both, and the caret passes over the
// cell it hides.
func TestTableSpanLayoutAndCaret(t *testing.T) {
	doc := NewDocument(ParseMarkdownWith(spanTable, MarkdownOptions{Extensions: true}))
	tt := ui.NewTester(func() { EditorBase(doc, EditorOptions{Label: "text", TableLayout: TableLayout{Mode: TableWidthFill}}) }, 600, 400)
	tt.Frame()
	tt.Focus("text")
	tt.Frame()
	ed := doc.shown
	row := ed.view(1, ed.layWidth()).t.(*rowText)
	if len(row.cells) != 2 || row.cells[0].span != 2 || !row.spanned(1) || row.cellAtX(row.w-5) != 0 {
		t.Fatalf("cells %+v", row.cells)
	}
	wide := strings.Index(doc.Text().String(), "wide")
	end := wide + len("wide")
	doc.SetSelection(end+1, end+1)
	if _, c := doc.Selection(); c != end {
		t.Errorf("the caret is at %d in the hidden cell, want %d", c, end)
	}
	tt.Frame()
	tt.KeyPress(0, ui.KeyRight)
	if _, c := doc.Selection(); c != end+2 {
		t.Errorf("Right went to %d, want the next row at %d", c, end+2)
	}
	tt.KeyPress(0, ui.KeyLeft)
	if _, c := doc.Selection(); c != end {
		t.Errorf("Left went to %d, want %d", c, end)
	}
	tt.KeyPress(0, ui.KeyTab)
	if _, c := doc.Selection(); c != end+3 {
		t.Errorf("Tab went to %d, want the end of the next row's first cell, %d", c, end+3)
	}
	tt.KeyPress(ui.Shift, ui.KeyTab)
	if _, c := doc.Selection(); c != end {
		t.Errorf("Shift+Tab went to %d, want %d", c, end)
	}
}
