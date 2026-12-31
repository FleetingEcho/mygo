package richtext

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// tableDrag uses paragraph indices for rows and cell indices for columns.
// The document is changed only on a valid drop into the original table.
type tableDrag struct {
	version     uint64
	first, last int
	column      bool
	from, to    int
}

func (ed *editor) canMoveCells() bool {
	return ed.opts.TableLayout.Reorderable && !ed.opts.ReadOnly
}

// tablePoint resolves window coordinates through the same insets and
// horizontal scroll offset used to paint the row.
type tablePoint struct {
	*rowText
	index  int
	header bool
	x, y   float32
}

func (ed *editor) tablePointAt(p ui.Point) (tablePoint, bool) {
	pv, i, b, ok := ed.rowAt(p)
	if !ok {
		return tablePoint{}, false
	}
	row, ok := pv.t.(*rowText)
	if !ok {
		return tablePoint{}, false
	}
	x, y := p.X-b.X-pv.left, p.Y-b.Y-pv.above
	return tablePoint{row, i, pv.key.style.Row == HeaderRow, x, y}, x >= 0 && x < row.w && y >= 0 && y < row.h
}

// The handles occupy the padding at the top of a header cell or the
// left edge of a body row. The column dividers remain available for sizing.
func (ed *editor) tableHandle(p ui.Point) *tableDrag {
	if !ed.canMoveCells() {
		return nil
	}
	row, ok := ed.tablePointAt(p)
	if !ok {
		return nil
	}
	x, y := row.x, row.y
	column, from := row.header, row.index
	if column {
		if y > 7 {
			return nil
		}
		from = row.cellAtX(x)
		mid := (row.edges[from] + row.edges[from+1]) / 2
		if x < mid-12 || x > mid+12 {
			return nil
		}
	} else if x > 8 || y < row.h/2-10 || y > row.h/2+10 {
		return nil
	}
	ts := ed.tableWidths(ed.text, row.index, ed.width)
	if ts == nil {
		return nil
	}
	return &tableDrag{version: ed.version, first: ts.a, last: ts.z, column: column, from: from, to: from}
}

func (ed *editor) moveTableDrag(p ui.Point) {
	d := ed.tableDrag
	target := -1
	row, ok := ed.tablePointAt(p)
	if ok && row.index >= d.first && row.index <= d.last && ed.version == d.version {
		if d.column {
			target = row.cellAtX(row.x)
		} else if !row.header {
			target = row.index
		}
	}
	if d.to != target {
		d.to = target
		ed.repaintTable(d)
	}
}

func (ed *editor) repaintTable(d *tableDrag) {
	for id, pv := range ed.rows {
		if i, ok := ed.index(id); ok && i >= d.first && i <= d.last && pv.el.Valid() {
			pv.el.Repaint()
		}
	}
}

func (ed *editor) endTableDrag(cancel bool) {
	d := ed.tableDrag
	ed.tableDrag = nil
	ed.repaintTable(d)
	if cancel || d.to < 0 || d.from == d.to || d.version != ed.doc.Version() {
		return
	}
	ed.doc.Edit(func(e *Edit) {
		if d.column {
			e.moveTableColumn(d.first, d.last, d.from, d.to)
			return
		}
		before := d.to
		if d.to > d.from {
			before++
		}
		e.MoveParagraphs(d.from, d.from+1, before)
		pos := e.Text().paraStart(d.to)
		e.Select(pos, pos)
	})
	ed.sync()
	ed.changed()
}

// moveItem places the element at from at its final index to.
func moveItem[T any](items []T, from, to int) {
	v := items[from]
	if from < to {
		copy(items[from:to], items[from+1:to+1])
	} else {
		copy(items[to+1:from+1], items[to:from])
	}
	items[to] = v
}

// Move runs with their cell, including links and attachments. Replacing one
// row at a time preserves paragraph IDs and the table's surrounding text.
func (e *Edit) moveTableColumn(first, last, from, to int) {
	t := e.Text()
	cols := tableColumns(t, first, last)
	if from >= len(cols) || to >= len(cols) {
		return
	}
	for i := last; i >= first; i-- {
		start := t.paraStart(i)
		para := seqAt(t.seq(), i)
		end := start + para.n
		var runs []Run
		for _, r := range t.Runs(start, end) {
			runs = append(runs, r)
		}
		cells := splitCells(runs)
		for len(cells) < len(cols) {
			cells = append(cells, nil)
		}
		moveItem(cells, from, to)
		out := Paragraph{Style: para.style}
		own := []byte(para.style.rowColumns(cols))
		moveItem(own, from, to)
		out.Style.Columns, out.Style.CellSpans = string(own), ""
		for k, rs := range cells {
			if k > 0 {
				out.Runs = append(out.Runs, Run{Text: "\t"})
			}
			out.Runs = append(out.Runs, rs...)
		}
		e.Replace(start, end, TextOf(out))
	}
	pos := e.Text().paraStart(first) + cellStart(lineOf(e.Text(), first), to)
	e.Select(pos, pos)
}

func (ed *editor) paintTableHandles(p *ui.Painter, pv *paraView, row *rowText, x, y float32) {
	if !ed.canMoveCells() {
		return
	}
	ink := style.Palette.TextMuted.Alpha(0.55)
	if pv.key.style.Row == HeaderRow {
		for k := 1; k < len(row.edges); k++ {
			mid := (row.edges[k-1] + row.edges[k]) / 2
			p.Fill(ui.Rect{X: x + mid - 8, Y: y + 2, W: 16, H: 2}, ink, 1)
		}
	} else {
		p.Fill(ui.Rect{X: x + 3, Y: y + row.h/2 - 6, W: 2, H: 12}, ink, 1)
	}
	d := ed.tableDrag
	if d == nil || d.to < 0 || d.from == d.to {
		return
	}
	i, ok := ed.index(pv.id)
	if !ok || i < d.first || i > d.last {
		return
	}
	if d.column {
		edge := d.to
		if d.to > d.from {
			edge++
		}
		if edge < len(row.edges) {
			p.Fill(ui.Rect{X: x + row.edges[edge] - 1, Y: y, W: 2, H: row.h}, style.Palette.Accent, 0)
		}
	} else if i == d.to {
		if d.to > d.from {
			y += row.h - 2
		}
		p.Fill(ui.Rect{X: x, Y: y, W: row.w, H: 2}, style.Palette.Accent, 0)
	}
}
