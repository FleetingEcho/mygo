package richtext

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/legacy/ui"
)

// A change to the shape of a table writes the cells and rows it adds or takes
// away, and leaves how the author wrote the others.
func TestMarkdownSourceTableShapeKeepsTheAuthorsCells(t *testing.T) {
	const table = "| 日期 | 完成内容 |\n" +
		"|------|----------|\n" +
		"| 2026-07-10 |   制定本计划   |\n" +
		"| 2026-07-11 | 10.5 倍 |\n"
	const source = "## 进度记录\n\n" + table + "\n尾段 R&D。\n"
	for _, c := range []struct {
		name, at string
		edit     func(*Document)
		want     string
	}{
		{"column right of the last", "完成内容", (*Document).AddTableColumnAfter,
			"| 日期 | 完成内容 |  |\n|------|----------|---|\n| 2026-07-10 |   制定本计划   |  |\n| 2026-07-11 | 10.5 倍 |  |\n"},
		{"column in the middle", "日期", (*Document).AddTableColumnAfter,
			"| 日期 |  | 完成内容 |\n|------|---|----------|\n| 2026-07-10 |  |   制定本计划   |\n| 2026-07-11 |  | 10.5 倍 |\n"},
		{"delete a column", "日期", (*Document).DeleteTableColumn,
			"| 完成内容 |\n|----------|\n|   制定本计划   |\n| 10.5 倍 |\n"},
		{"row below", "2026-07-10", func(d *Document) { d.AddTableRow(false) },
			"| 日期 | 完成内容 |\n|------|----------|\n| 2026-07-10 |   制定本计划   |\n|  |  |\n| 2026-07-11 | 10.5 倍 |\n"},
		{"delete a row", "2026-07-10", (*Document).DeleteTableRow,
			"| 日期 | 完成内容 |\n|------|----------|\n| 2026-07-11 | 10.5 倍 |\n"},
		{"align a column", "完成内容", func(d *Document) { d.SetAlign(ui.End) },
			"| 日期 | 完成内容 |\n|------|---:|\n| 2026-07-10 |   制定本计划   |\n| 2026-07-11 | 10.5 倍 |\n"},
		{"type in a cell", "制定", func(d *Document) {
			_, caret := d.Selection()
			d.Edit(func(e *Edit) { e.ReplaceString(caret, caret, "新", Attributes{}) })
		},
			"| 日期 | 完成内容 |\n|------|----------|\n| 2026-07-10 | 新制定本计划 |\n| 2026-07-11 | 10.5 倍 |\n"},
	} {
		doc := NewDocument(Text{})
		src, err := NewMarkdownSourceWithOptions(doc, nil, MarkdownSourceOptions{PreserveSoftBreaks: true})
		if err != nil {
			t.Fatal(err)
		}
		src.Raw().Set(source)
		if _, err := src.Sync(); err != nil {
			t.Fatal(err)
		}
		text := doc.Text().String()
		at := len([]rune(text[:strings.Index(text, c.at)]))
		doc.SetSelection(at, at)
		c.edit(doc)
		if _, err := src.Sync(); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		want := strings.Replace(source, table, c.want, 1)
		if got := src.Raw().String(); strings.TrimSuffix(got, "\n") != strings.TrimSuffix(want, "\n") {
			t.Errorf("%s:\n%q\nwant\n%q", c.name, got, want)
		}
	}
}

// From every cell of tables written in several ways, a row or a column added
// and taken away again leaves the file as it was.
func TestMarkdownSourceTableRowsAndColumnsComeAndGo(t *testing.T) {
	const source = "# T\n\n" +
		"| # | 日期 | 完成内容 |\n" +
		"|:-:|------|---------:|\n" +
		"| 1 | 2026-07-10 |   `a\\|b` 与 **粗** |\n" +
		"| 2 |  | 10.5 倍 &T < 100 |\n" +
		"\n中间。\n\n" +
		"> | a | b |\n" +
		"> |---|---|\n" +
		"> | c   | d |\n" +
		"\n尾段。\n"
	open := func() (*Document, *MarkdownSource) {
		doc := NewDocument(Text{})
		src, err := NewMarkdownSourceWithOptions(doc, nil, MarkdownSourceOptions{PreserveSoftBreaks: true})
		if err != nil {
			t.Fatal(err)
		}
		src.Raw().Set(source)
		if _, err := src.Sync(); err != nil {
			t.Fatal(err)
		}
		return doc, src
	}
	probe, _ := open()
	var places []int
	for i := range probe.Text().Len() + 1 {
		if probe.Text().ParagraphStyleAt(i).Row != NoRow {
			places = append(places, i)
		}
	}
	if len(places) < 40 {
		t.Fatalf("only %d places in the tables", len(places))
	}
	for _, op := range []struct {
		name     string
		do, back func(*Document)
	}{
		{"column", (*Document).AddTableColumnAfter, (*Document).DeleteTableColumn},
		{"column before", (*Document).AddTableColumnBefore, (*Document).DeleteTableColumn},
		{"row", func(d *Document) { d.AddTableRow(false) }, (*Document).DeleteTableRow},
	} {
		failed := 0
		for _, at := range places {
			doc, src := open()
			doc.SetSelection(at, at)
			op.do(doc)
			_, err := src.Sync()
			added := src.Raw().String()
			op.back(doc)
			_, backErr := src.Sync()
			got := strings.TrimSuffix(src.Raw().String(), "\n")
			if err == nil && backErr == nil && added != source && got == strings.TrimSuffix(source, "\n") {
				continue
			}
			if failed++; failed <= 2 {
				t.Errorf("%s at %d (errors %v, %v):\nadded %q\nback  %q", op.name, at, err, backErr, added, got)
			}
		}
		if failed > 0 {
			t.Errorf("%s: %d of %d places", op.name, failed, len(places))
		}
	}
}

// A column added before the caret's cell comes to its left, and the caret
// goes into it; the other cells keep their text and alignment.
func TestMarkdownSourceTableColumnBefore(t *testing.T) {
	const source = "| a | b |\n|---|--:|\n| c | d |\n"
	doc := NewDocument(Text{})
	src, err := NewMarkdownSourceWithOptions(doc, nil, MarkdownSourceOptions{PreserveSoftBreaks: true})
	if err != nil {
		t.Fatal(err)
	}
	src.Raw().Set(source)
	if _, err := src.Sync(); err != nil {
		t.Fatal(err)
	}
	at := strings.Index(doc.Text().String(), "b")
	doc.SetSelection(at, at)
	doc.AddTableColumnBefore()
	if _, err := src.Sync(); err != nil {
		t.Fatal(err)
	}
	got := src.Raw().String()
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "| a |") || !strings.HasSuffix(lines[0], "| b |") ||
		strings.Count(lines[0], "|") != 4 || !strings.HasSuffix(lines[1], "--:|") || !strings.HasSuffix(lines[2], "| d |") {
		t.Fatalf("column before b:\n%s", got)
	}
	caret, _ := doc.Selection()
	if doc.Text().Slice(caret, caret+2).String() != "\tb" {
		t.Fatalf("caret at %d in %q", caret, doc.Text().String())
	}
}
