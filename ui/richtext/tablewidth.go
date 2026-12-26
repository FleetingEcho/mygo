package richtext

import (
	"slices"

	"github.com/egoist/mygo/ui"
)

// TableWidthMode is how the editor divides the space available to a table.
type TableWidthMode uint8

const (
	// TableWidthAuto fits the contents, wrapping long cells when needed.
	TableWidthAuto TableWidthMode = iota
	// TableWidthFill expands columns proportionally to fill the text width.
	TableWidthFill
	// TableWidthFixed uses TableLayout.Widths, with natural widths for missing entries.
	TableWidthFixed
)

// TableLayout controls the presentation of tables in an editor. Fill and
// fixed tables scroll horizontally when they cannot fit at their minimum width.
type TableLayout struct {
	Mode TableWidthMode
	// Widths gives fixed column widths in DIPs, including cell padding.
	Widths []float32
	// Resizable allows dragging a divider to redistribute the two adjacent
	// columns. Double-clicking restores the table's initial sizing policy.
	// Changes belong to the view and do not edit the document.
	Resizable bool
	// Reorderable shows drag handles for header columns and body rows.
	// The header stays at the top. Each drop is a single undoable edit.
	Reorderable bool
	// Selectable lets a drag across cells select a rectangle for copy, cut,
	// paste and deletion. Dragging within a cell still selects text.
	Selectable bool
}

// fitColumns scales a set of widths, reserving the minimum for columns
// that would otherwise shrink below it.
func fitColumns(widths []float32, room, minimum float32) {
	var total float32
	for _, w := range widths {
		total += w
	}
	if room <= minimum*float32(len(widths)) {
		for i := range widths {
			widths[i] = minimum
		}
		return
	}
	for {
		scale := room / total
		fixed := false
		for i, w := range widths {
			if w > 0 && w*scale < minimum {
				widths[i] = 0
				room -= minimum
				total -= w
				fixed = true
			}
		}
		if !fixed {
			for i, w := range widths {
				if w == 0 {
					widths[i] = minimum
				} else {
					widths[i] = w * scale
				}
			}
			return
		}
	}
}

type tableView struct {
	widths []float32
	offset float32
}

type columnDrag struct {
	id     uint64
	k      int
	x      float32
	widths []float32
	before tableView
}

func (ed *editor) setTableView(id uint64, v tableView) {
	if ed.tableViews == nil {
		ed.tableViews = make(map[uint64]tableView)
	}
	ed.tableViews[id] = v
	ed.tables = slices.DeleteFunc(ed.tables, func(s *tableSpan) bool { return s.first == id })
	ed.tableAt = slices.DeleteFunc(ed.tableAt, func(r tableRows) bool { return r.ts.first == id })
	ed.refresh()
}

func (ed *editor) divider(p ui.Point) (*tableSpan, int) {
	if !ed.opts.TableLayout.Resizable || ed.opts.ReadOnly {
		return nil, 0
	}
	row, ok := ed.tablePointAt(p)
	if !ok {
		return nil, 0
	}
	for k := 1; k < len(row.edges)-1; k++ {
		if row.spanned(k) {
			continue
		}
		if dx := row.x - row.edges[k]; dx >= -4 && dx <= 4 {
			return ed.tableWidths(ed.text, row.index, ed.width), k
		}
	}
	return nil, 0
}

func (ed *editor) beginColumnDrag(ts *tableSpan, k int, ev ui.PointerEvent) {
	if ev.Clicks >= 2 {
		ed.setTableView(ts.first, tableView{})
		return
	}
	if k >= len(ts.widths) {
		return
	}
	ed.resizing = &columnDrag{id: ts.first, k: k, x: ev.Window.X, widths: ts.widths, before: ed.tableViews[ts.first]}
}

func (ed *editor) dragColumn(x float32) {
	d := ed.resizing
	widths := slices.Clone(d.widths)
	k := d.k
	minW := ed.look.size * minColumnWidth
	leftRoom := max(0, widths[k-1]-minW)
	rightRoom := max(0, widths[k]-minW)
	dx := max(-leftRoom, min(x-d.x, rightRoom))
	widths[k-1] += dx
	widths[k] -= dx
	ed.setTableView(d.id, tableView{widths: widths, offset: d.before.offset})
}

func (ed *editor) scrollTable(pv *paraView, ev ui.ScrollEvent) bool {
	if _, ok := pv.t.(*rowText); !ok {
		return false
	}
	dx, dy := ev.Distance()
	if dx == 0 && ev.Mods&ui.Shift != 0 {
		dx = dy
	}
	if dx == 0 {
		return false
	}
	i, ok := ed.index(pv.id)
	if !ok {
		return false
	}
	ts := ed.tableWidths(ed.text, i, ed.width)
	if ts == nil || ts.overflow <= 0 {
		return false
	}
	return ed.panTable(ts, ts.offset+dx)
}

func (ed *editor) panTable(ts *tableSpan, x float32) bool {
	offset := min(ts.overflow, max(0, x))
	if offset == ts.offset {
		return false
	}
	v := ed.tableViews[ts.first]
	v.offset = offset
	ed.setTableView(ts.first, v)
	return true
}

func (ed *editor) revealColumn(i int, row *rowText, x float32) {
	ts := ed.tableWidths(ed.text, i, ed.width)
	if ts == nil || ts.overflow <= 0 {
		return
	}
	// Reveal the whole cell when it fits, otherwise follow the caret within it.
	k := row.cellAtRune(ed.caret - ed.text.paraStart(i))
	left, right := row.edges[k], row.edges[min(k+row.cells[k].span, len(row.edges)-1)]
	if right-left > ts.avail {
		pad, _ := ed.look.cellPadding()
		left, right = x-pad, x+pad
	}
	if left < ts.offset {
		ed.panTable(ts, left)
	} else if right > ts.offset+ts.avail {
		ed.panTable(ts, right-ts.avail)
	}
}
