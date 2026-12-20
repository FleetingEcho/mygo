package richtext

import (
	"encoding/csv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// cellRange has inclusive paragraph and column bounds. A rectangle is
// independent of a linear text selection, which would include intervening cells.
type cellRange struct{ top, bottom, left, right int }

func (r cellRange) contains(t Text, at int) bool {
	i, k := t.paraAt(at), t.columnAt(at)
	return i >= r.top && i <= r.bottom && k >= r.left && k <= r.right
}

func (ed *editor) selectCells(anchor, caret int) bool {
	t := ed.text
	if t.ParagraphStyleAt(anchor).Row == NoRow || t.ParagraphStyleAt(caret).Row == NoRow {
		return false
	}
	a, z := t.paraAt(anchor), t.paraAt(caret)
	first, last := tableBounds(t, a)
	if z < first || z > last {
		return false
	}
	x, y := t.columnAt(anchor), t.columnAt(caret)
	if a == z && x == y {
		return false
	}
	if ed.anchor != ed.caret {
		ed.selectRange(anchor, anchor, ed.affinity, false)
	}
	ed.setCells(&cellRange{min(a, z), max(a, z), min(x, y), max(x, y)})
	return true
}

func (ed *editor) setCells(r *cellRange) {
	if ed.cells == r || ed.cells != nil && r != nil && *ed.cells == *r {
		return
	}
	ed.cells = r
	for _, pv := range ed.rows {
		if pv.key.style.Row != NoRow && pv.el.Valid() {
			pv.el.Repaint()
		}
	}
}

func (ed *editor) paintCells(p *ui.Painter, pv *paraView, row *rowText, x, y float32) {
	r := ed.cells
	if r == nil {
		return
	}
	i, ok := ed.index(pv.id)
	if !ok || i < r.top || i > r.bottom || r.right+1 >= len(row.edges) {
		return
	}
	x += row.edges[r.left]
	w := row.edges[r.right+1] - row.edges[r.left]
	ink := style.Palette.Accent
	p.Fill(ui.Rect{X: x, Y: y, W: w, H: row.h}, ink.Alpha(0.2), 0)
	p.Fill(ui.Rect{X: x, Y: y, W: 2, H: row.h}, ink, 0)
	p.Fill(ui.Rect{X: x + w - 2, Y: y, W: 2, H: row.h}, ink, 0)
	if i == r.top {
		p.Fill(ui.Rect{X: x, Y: y, W: w, H: 2}, ink, 0)
	}
	if i == r.bottom {
		p.Fill(ui.Rect{X: x, Y: y + row.h - 2, W: w, H: 2}, ink, 0)
	}
}

func (r cellRange) clipboard(t Text) string {
	var b strings.Builder
	for i := r.top; i <= r.bottom; i++ {
		if i > r.top {
			b.WriteByte('\n')
		}
		cells := strings.Split(lineOf(t, i), "\t")
		for k := r.left; k <= r.right; k++ {
			if k > r.left {
				b.WriteByte('\t')
			}
			if k >= len(cells) {
				continue
			}
			s := strings.ReplaceAll(cells[k], string(CellLineBreak), "\n")
			if s == "" || strings.ContainsAny(s, "\n\"") {
				s = "\"" + strings.ReplaceAll(s, "\"", "\"\"") + "\""
			}
			b.WriteString(s)
		}
	}
	return b.String()
}

func (ed *editor) cellCommand(name string) bool {
	r := *ed.cells
	var grid [][]string
	switch name {
	case "copy", "cut":
		ed.c.WriteClipboard(r.clipboard(ed.text))
		if name == "copy" {
			return true
		}
	case "delete":
	case "paste", "pasteAndMatchStyle":
		if ed.opts.ReadOnly {
			return true
		}
		s := ed.c.Clipboard().Text()
		if s == "" {
			return true
		}
		if name == "paste" && ed.opts.ParseCells != nil {
			grid = ed.opts.ParseCells(s)
		}
		// A selected column makes the intent of a multiline paste unambiguous.
		if name == "paste" && grid == nil && r.left == r.right {
			reader := csv.NewReader(strings.NewReader(s))
			reader.Comma = '\t'
			reader.FieldsPerRecord = 1
			if rows, err := reader.ReadAll(); err == nil && len(rows) == r.bottom-r.top+1 {
				grid = rows
			}
		}
		if !rectangular(grid) {
			row := make([]string, r.right-r.left+1)
			for k := range row {
				row[k] = s
			}
			grid = make([][]string, r.bottom-r.top+1)
			for i := range grid {
				grid[i] = row
			}
		}
	default:
		return false
	}
	if ed.opts.ReadOnly {
		return true
	}
	if grid == nil {
		grid = make([][]string, r.bottom-r.top+1)
		for i := range grid {
			grid[i] = make([]string, r.right-r.left+1)
		}
	}
	ed.setCells(nil)
	ed.doc.Edit(func(e *Edit) {
		at := e.Text().paraStart(r.top) + cellStart(lineOf(e.Text(), r.top), r.left)
		e.Select(at, at)
		e.pasteCells(grid)
	})
	ed.finishPaste()
	return true
}
