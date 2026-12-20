package richtext

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestCellRange(t *testing.T) {
	d := NewDocument(ParseMarkdown("| H | I | J |\n|---|---|---|\n| a | b | c |\n| d | e | f |"))
	before := d.Text()
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			EditorBase(d, EditorOptions{Label: "table", TableLayout: TableLayout{Selectable: true, Mode: TableWidthFixed, Widths: []float32{90, 90, 90}}})
		})
	}, 420, 300)
	tt.Frame()
	point := func(i, k int) ui.Point {
		pv := d.shown.rows[seqAt(d.Text().seq(), i).id]
		b := pv.el.LayoutBounds()
		return ui.Point{X: b.X + pv.left + float32(90*k) + 12, Y: b.Y + pv.above + pv.t.(*rowText).h/2}
	}
	tt.Drag(point(1, 0), point(2, 0))
	tt.Key(ui.Cmd, ui.KeyC)
	tt.Drag(point(1, 1), point(2, 1))
	tt.Key(ui.Cmd, ui.KeyV)
	if got := d.Text().String(); got != "H\tI\tJ\na\ta\tc\nd\td\tf" {
		t.Fatalf("column paste %q", got)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Drag(point(2, 2), point(1, 1))
	tt.Key(ui.Cmd, ui.KeyC)
	if got := tt.Clipboard(); got != "b\tc\ne\tf" {
		t.Fatalf("copy %q, selection %+v", got, d.shown.cells)
	}
	tt.Key(0, ui.KeyDelete)
	if got := d.Text().String(); got != "H\tI\tJ\na\t\t\nd\t\t" {
		t.Fatalf("delete %q", got)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if !before.Equal(d.Text()) {
		t.Fatal("undo")
	}
	tt.Drag(point(1, 0), point(2, 1))
	tt.SetClipboard("value")
	tt.Key(ui.Cmd, ui.KeyV)
	if got := d.Text().String(); got != "H\tI\tJ\nvalue\tvalue\tc\nvalue\tvalue\tf" {
		t.Fatalf("fill %q", got)
	}
	tt.Drag(point(1, 0), point(2, 1))
	tt.Key(0, ui.KeyEscape)
	if d.shown.cells != nil {
		t.Fatal("escape")
	}
}
