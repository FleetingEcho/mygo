package richtext

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestDragTableRowsAndColumns(t *testing.T) {
	const source = "| A | B | C |\n| :--- | :---: | ---: |\n| **甲** | [link](https://example.org) | 3 |\n| 四 |  | 6 |\n\nAfter"
	doc := NewDocument(ParseMarkdown(source))
	before := doc.Text()
	raw := ui.NewTextBuffer(source)
	binding, err := NewMarkdownSource(doc, raw)
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			EditorBase(doc, EditorOptions{Label: "Table", TableLayout: TableLayout{Mode: TableWidthFixed, Widths: []float32{100, 100, 100}, Resizable: true, Reorderable: true}})
		})
	}, 480, 400)
	if err := tt.Focus("Table"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	rowPoint := func(i int) ui.Point {
		pv := doc.shown.rows[seqAt(doc.Text().seq(), i).id]
		b := pv.el.LayoutBounds()
		return ui.Point{X: b.X + pv.left + 4, Y: b.Y + pv.above + pv.t.(*rowText).h/2}
	}
	check := func(want string) {
		t.Helper()
		if got := doc.Text().String(); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
		snapshot, err := binding.Snapshot()
		if err != nil || ParseMarkdown(snapshot.String()).String() != want {
			t.Fatalf("source %q: %v", snapshot.String(), err)
		}
	}
	first, last := ui.Point{X: 50, Y: 3}, ui.Point{X: 250, Y: 3}
	tt.Drag(first, last)
	check("B\tC\tA\nlink\t3\t甲\n\t6\t四\nAfter")
	if doc.Text().ParagraphStyleAt(0).Columns != "crl" || !doc.Text().AttributesAt(13).Bold() || doc.Text().AttributesAt(6).Link != "https://example.org" {
		t.Fatalf("styles: %s", doc.Text().Markdown())
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if !doc.Text().Equal(before) {
		t.Fatal("column undo")
	}
	check(before.String())
	tt.Drag(rowPoint(1), rowPoint(2))
	check("A\tB\tC\n四\t\t6\n甲\tlink\t3\nAfter")
	tt.Key(ui.Cmd, ui.KeyZ)
	if !doc.Text().Equal(before) {
		t.Fatal("row undo")
	}
	check(before.String())
	version := doc.Version()
	tt.Drag(rowPoint(1), rowPoint(0))
	tt.Drag(first, ui.Point{X: 370, Y: 220})
	tt.PressButton(first, 0, 1)
	tt.MoveTo(last)
	tt.Key(0, ui.KeyEscape)
	tt.ReleaseButton(last, 0)
	if doc.Version() != version {
		t.Fatal("invalid or canceled drop edited document")
	}
	tt.Drag(last, first)
	check("C\tA\tB\n3\t甲\tlink\n6\t四\t\nAfter")
	tt.Drag(rowPoint(2), rowPoint(1))
	check("C\tA\tB\n6\t四\t\n3\t甲\tlink\nAfter")
}
