package mermaid

import "github.com/egoist/mygo/ui"

// nodeTable is a class or an entity: a title over sections of rows, whose
// cells line up in columns.
type nodeTable struct {
	stereotype, title string
	sections          [][][]string

	head, name label
	cells      [][][]label
	columns    []float32
}

const (
	tablePad = 10
	cellGap  = 10
	rowPad   = 4
)

func (d *Diagram) measureTable(t *nodeTable) (w, h float32) {
	if t.stereotype != "" {
		t.head = d.measure("«"+t.stereotype+"»", 0.85, false)
	}
	t.name = d.measure(t.title, 1, true)
	h = t.head.h + t.name.h + 2*rowPad
	t.cells, t.columns = nil, nil
	for _, section := range t.sections {
		var rows [][]label
		for _, row := range section {
			var cells []label
			var height float32
			for i, cell := range row {
				l := d.measure(cell, 0.9, false)
				if i == len(t.columns) {
					t.columns = append(t.columns, 0)
				}
				t.columns[i] = max(t.columns[i], l.w)
				height = max(height, l.h)
				cells = append(cells, l)
			}
			rows = append(rows, cells)
			h += height
		}
		t.cells = append(t.cells, rows)
		h += 2 * rowPad
	}
	var row float32
	for _, c := range t.columns {
		row += c + cellGap
	}
	return max(t.name.w, t.head.w, row-cellGap, d.size*5) + 2*tablePad, h
}

func (d *Diagram) drawTable(t *nodeTable, r ui.Rect) {
	d.shape(shapeRect, r, colorFill, colorBorder)
	y := r.Y + rowPad
	if t.head.h > 0 {
		d.text(t.head, r.X+r.W/2, y+t.head.h/2, colorMuted)
		y += t.head.h
	}
	d.text(t.name, r.X+r.W/2, y+t.name.h/2, colorText)
	y += t.name.h + rowPad
	for _, rows := range t.cells {
		d.line([]point{{r.X, y}, {r.X + r.W, y}}, 1, false, false, colorBorder)
		y += rowPad
		for _, cells := range rows {
			x, height := r.X+tablePad, float32(0)
			for i, l := range cells {
				d.text(l, x+l.w/2, y+l.h/2, colorText)
				x += t.columns[i] + cellGap
				height = max(height, l.h)
			}
			y += height
		}
		y += rowPad
	}
}
