package richtext

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSortedCells(t *testing.T) {
	for _, tt := range []struct {
		name     string
		cells    string // apart by |
		up, down string
	}{
		{"numbers", "10|9|-2.5||1,200|+3", "-2.5|+3|9|10|1,200|", "1,200|10|9|+3|-2.5|"},
		{"money and percents", "$1,000.50|-$3|€20|5%|300 %", "-$3|5%|300 %|€20|$1,000.50", "$1,000.50|€20|300 %|5%|-$3"},
		{"decimal commas", "3,14|1.500,2|2,5", "2,5|3,14|1.500,2", "1.500,2|3,14|2,5"},
		{"numbers past a float", "10000000000000000000002|10000000000000000000001", "10000000000000000000001|10000000000000000000002", "10000000000000000000002|10000000000000000000001"},
		{"equal numbers stay", "1.0|01|1", "1.0|01|1", "1.0|01|1"},
		{"text with numbers", "item 10|Item 2|item 1b|item 1", "item 1|item 1b|Item 2|item 10", "item 10|Item 2|item 1b|item 1"},
		{"dates", "2024-10-01|2023-12-31|2024-9-30|2024-10-01 09:30", "2023-12-31|2024-9-30|2024-10-01|2024-10-01 09:30", "2024-10-01 09:30|2024-10-01|2024-9-30|2023-12-31"},
		{"versions", "1.10.0|1.9.2|1.9.10", "1.9.2|1.9.10|1.10.0", "1.10.0|1.9.10|1.9.2"},
		{"case", "b|A|a|B|", "A|a|b|B|", "b|B|A|a|"},
		{"a number among text", "12|n/a|7", "7|12|n/a", "n/a|12|7"},
		{"empty", "||", "||", "||"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cells := strings.Split(tt.cells, "|")
			for _, down := range []bool{false, true} {
				want := tt.up
				if down {
					want = tt.down
				}
				var got []string
				for _, i := range sortedCells(cells, down, nil) {
					got = append(got, cells[i])
				}
				if s := strings.Join(got, "|"); s != want {
					t.Errorf("descending=%v: %q, want %q", down, s, want)
				}
			}
		})
	}
	backwards := func(a, b string) int { return strings.Compare(b, a) }
	if got := sortedCells([]string{"a", "b"}, false, backwards); !slices.Equal(got, []int{1, 0}) {
		t.Errorf("the caller's order was not used: %v", got)
	}
}

func TestSortTable(t *testing.T) {
	// The author's own spelling: padding, a tight delimiter, a star for bold.
	const source = "Before\n\n| Name|Count |\n|:-|-:|\n|  __c__ |  10|\n| [a](https://example.org)|9 |\n|b   ||\n\n* After\n"
	const sorted = "Before\n\n| Name|Count |\n|:-|-:|\n| [a](https://example.org)|9 |\n|  __c__ |  10|\n|b   ||\n\n* After\n"
	doc := NewDocument(ParseMarkdown(source))
	ids := 0
	doc.IdentifyParagraphs(func() string { ids++; return string(rune('a' + ids - 1)) })
	raw := ui.NewTextBuffer(source)
	binding, err := NewMarkdownSource(doc, raw)
	if err != nil {
		t.Fatal(err)
	}
	before := doc.Text()
	at := strings.Index(before.String(), "10") + 1
	doc.SetSelection(at, at)
	if !doc.CanSortTable() {
		t.Fatal("cannot sort")
	}
	doc.SortTable(false, nil)
	text := doc.Text()
	if got := text.String(); got != "Before\nName\tCount\na\t9\nc\t10\nb\t\nAfter" {
		t.Fatalf("sorted: %q", got)
	}
	anchor, caret := doc.Selection()
	if want := strings.Index(text.String(), "10") + 1; anchor != want || caret != want {
		t.Errorf("the caret is at %d to %d, want %d", anchor, caret, want)
	}
	var names string
	for _, p := range text.Paragraphs() {
		names += p.Style.ID
	}
	if names != "abdcef" {
		t.Errorf("paragraph IDs %q", names)
	}
	link, bold := strings.Index(text.String(), "a\t9"), strings.Index(text.String(), "c\t10")
	if text.AttributesAt(link).Link != "https://example.org" || !text.AttributesAt(bold).Bold() || text.ParagraphStyleAt(bold).Columns != "lr" {
		t.Errorf("styles: %s", text.Markdown())
	}
	snapshot, err := binding.Snapshot()
	if err != nil || snapshot.String() != sorted {
		t.Errorf("source %q, want %q, %v", snapshot.String(), sorted, err)
	}
	version := doc.Version()
	doc.SortTable(false, nil)
	if doc.Version() != version {
		t.Error("sorting a sorted table edited it")
	}
	doc.Undo()
	if !doc.Text().Equal(before) || doc.CanUndo() {
		t.Error("undo did not bring the table back in one step")
	}
	if snapshot, err = binding.Snapshot(); err != nil || snapshot.String() != source {
		t.Errorf("source after undo %q, %v", snapshot.String(), err)
	}
}

func TestSortTableAtTheEnd(t *testing.T) {
	doc := NewDocument(ParseMarkdown("| A |\n| - |\n| 1 |\n| 2 |\n| 3 |"))
	doc.SetSelection(doc.Text().Len(), doc.Text().Len())
	doc.SortTable(true, nil)
	if got := doc.Text().String(); got != "A\n3\n2\n1" {
		t.Fatalf("got %q", got)
	}
	if _, caret := doc.Selection(); caret != 3 {
		t.Errorf("caret at %d", caret)
	}
}

func TestSortHTMLTable(t *testing.T) {
	table := func(cell string) *Document {
		return NewDocument(ParseMarkdownWith("<table>\n<tr><th>A</th><th>B</th></tr>\n<tr>"+cell+"</tr>\n<tr><td>a</td><td>1</td></tr>\n</table>", MarkdownOptions{Extensions: true}))
	}
	doc := table("<td>b</td><td>2</td>")
	doc.SortTable(false, nil)
	if got := doc.Text().String(); got != "A\tB\na\t1\nb\t2" || !strings.Contains(doc.Text().Markdown(), "<th>A</th>") {
		t.Errorf("sorted %q as %s", got, doc.Text().Markdown())
	}
	// Cells over others are the document's, and sorting would part them.
	doc = table(`<td colspan="2">b</td>`)
	version := doc.Version()
	doc.SortTable(false, nil)
	if doc.CanSortTable() || doc.Version() != version || !strings.Contains(doc.Text().Markdown(), "<th>A</th>") {
		t.Errorf("a table with merged cells was sorted: %s", doc.Text().Markdown())
	}
	doc = NewDocument(ParseMarkdown("No table"))
	doc.SortTable(false, nil)
	if doc.CanSortTable() || doc.CanUndo() {
		t.Error("sorted no table")
	}
}
