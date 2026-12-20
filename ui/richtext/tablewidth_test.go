package richtext

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func tableWindow(layout TableLayout, width float32) (*ui.Tester, *Document) {
	d := NewDocument(ParseMarkdown("| A | A longer column | C |\n|---|---|---|\n| 1 | 2 | 3 |"))
	d.SetSelection(0, 0)
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			EditorBase(d, EditorOptions{TableLayout: layout, FontSize: 14, Label: "Table"})
		})
	}, width, 300)
	tt.Frame()
	return tt, d
}

func TestTableWidthFillAndDrag(t *testing.T) {
	_, a := tableWindow(TableLayout{}, 720)
	auto := a.shown.tableWidths(a.Text(), 0, a.shown.width)
	tt, d := tableWindow(TableLayout{Mode: TableWidthFill, Resizable: true}, 720)
	ed := d.shown
	span := func() *tableSpan { return ed.tableWidths(d.Text(), 0, ed.width) }
	s := span()
	w := s.widths
	if !near(w[0]+w[1]+w[2], ed.width-1) || w[0] <= auto.widths[0] || !near(w[1]/w[0], auto.widths[1]/auto.widths[0]) {
		t.Fatalf("auto %v fill %v width %v", auto.widths, w, ed.width)
	}
	before := d.Version()
	p := ui.Point{X: w[0], Y: 14}
	tt.Drag(p, ui.Point{X: p.X + 38, Y: p.Y})
	resized := span()
	if !near(resized.widths[0], w[0]+38) || !near(resized.widths[1], w[1]-38) || d.Version() != before {
		t.Fatalf("drag %v -> %v, changed %v", w, resized.widths, d.Version() != before)
	}
	for _, pv := range ed.rows {
		if row, ok := pv.t.(*rowText); ok && !near(row.edges[1], resized.widths[0]) {
			t.Errorf("stale row %v", row.edges)
		}
	}
	tt.Resize(600, 300)
	if !near(span().widths[0]/span().avail, resized.widths[0]/resized.avail) {
		t.Fatal("lost dragged ratio")
	}
	tt.ClickCount(ui.Point{X: span().widths[0], Y: 14}, 2)
	tt.Frame()
	if !near(span().widths[0]/span().avail, w[0]/s.avail) {
		t.Fatal("reset failed")
	}
}

func TestTableHorizontalScroll(t *testing.T) {
	for _, layout := range []TableLayout{{Mode: TableWidthFixed, Widths: []float32{80, 100, 90}}, {Mode: TableWidthFill}} {
		tt, d := tableWindow(layout, 110)
		ed := d.shown
		span := func() *tableSpan { return ed.tableWidths(d.Text(), 0, ed.width) }
		s := span()
		if s.overflow <= 0 || s.widths[0] < 42 {
			t.Fatalf("expected overflow, got %v", s)
		}
		if layout.Mode == TableWidthFixed && s.widths[1] != 100 {
			t.Fatal("fixed width lost")
		}
		tt.Scroll(ui.Point{X: 30, Y: 16}, 12, 0)
		if !near(span().offset, 12) {
			t.Fatalf("scroll %v: %v", layout.Mode, span())
		}
		d.SetSelection(d.Text().Len(), d.Text().Len())
		tt.Frame()
		if span().offset <= 12 {
			t.Fatalf("caret not revealed: %v", span())
		}
		d.SetSelection(0, 0)
		tt.Frame()
		if !near(span().offset, 0) {
			t.Fatalf("caret at start: %v", span())
		}
	}
}
