package richtext

import (
	"slices"
	"strconv"
	"strings"
	"unsafe"

	"github.com/egoist/mygo/internal/rope"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/ui"
)

// A table is its rows, paragraphs of style Row next to each other, each a
// row of the editor's list. Its columns are as wide as its widest cells
// fit, shared by its rows: they are worked out once for the table and the
// width, and again when a row of it changes.

// cellPadding is the room around a cell's text, in DIPs.
func (lk *look) cellPadding() (x, y float32) {
	return lk.size * lk.TableCellPadding[0], lk.size * lk.TableCellPadding[1]
}

// minColumnWidth is how narrow a column gets, in ems, its padding in it:
// an empty column stays wide enough to click into.
const minColumnWidth = 3

// measuredRows is how many of a table's rows its columns take their widths
// from, its first.
const measuredRows = 100

// rowColumns returns how many columns the table of a row of style st with
// cells cells has.
func rowColumns(st ParagraphStyle, cells int) int { return max(len(st.Columns), cells, 1) }

// tableSpan is a table's columns, for its rows and the width they were
// worked out in: first is its first row's id, sig the signature of its
// rows (tableSig), a and z its rows as last found.
type tableSpan struct {
	first                   uint64
	sig                     uint64
	width                   float32
	gen                     uint32
	a, z                    int
	offset, overflow, avail float32
	widths                  []float32
	// columns is the first row's style's, for the whole table, as Markdown
	// writes it: rows joined to it from another table hold that one's.
	columns string
	key     string
}

// tableOf returns the first and last rows of the table holding row p.
func tableOf(t Text, p int) (int, int) {
	s := t.seq()
	st := seqAt(s, p).style
	a, z := p, p
	if p > 0 {
		prev := st
		seqEachBack(s, p-1, func(i int, rp *richPara) bool {
			if !sameTable(rp.style, prev) {
				return false
			}
			a = i
			prev = rp.style
			return true
		})
	}
	if p+1 < t.ParagraphCount() {
		prev := st
		seqEach(s, p+1, func(i int, rp *richPara) bool {
			if !sameTable(prev, rp.style) {
				return false
			}
			z = i
			prev = rp.style
			return true
		})
	}
	return a, z
}

// tableSig returns a signature of the rows a to z of a table: how many
// they are, and the ids, runs and styles of those its columns are worked
// out from, which change as they are edited.
func tableSig(t Text, a, z int) uint64 {
	h := uint64(14695981039346656037)
	mix := func(v uint64) { h = (h ^ v) * 1099511628211 }
	mix(uint64(z - a))
	seqEach(t.seq(), a, func(i int, p *richPara) bool {
		runs, n := fingerprint(p)
		mix(p.id)
		mix(uint64(uintptr(unsafe.Pointer(runs))))
		mix(uint64(n))
		for _, c := range p.style.Columns {
			mix(uint64(c))
		}
		for _, c := range p.style.CellSpans {
			mix(uint64(c))
		}
		mix(uint64(p.style.Row))
		mix(uint64(p.style.List))
		mix(uint64(p.style.Indent))
		mix(uint64(p.style.quoteDepth()))
		return i < min(z, a+measuredRows-1)
	})
	return h
}

// tableKey returns the widths and alignments of the columns of row p's
// table, encoded, at the width the editor lays out at.
func (ed *editor) tableKey(t Text, p int) string {
	ts := ed.tableWidths(t, p, ed.width)
	if ts == nil {
		return ""
	}
	return ts.key
}

// tableWidths returns the columns of row p's table, as a browser lays a
// table out: each column as wide as its widest cell unwrapped, as wide as
// that when it fits; when that's wider than width, the columns narrower
// than an equal share keep their width and the others share what's left,
// wrapping. They are worked out once for a table's rows and the width,
// whatever changes elsewhere, and found once for each version of the text.
func (ed *editor) tableWidths(t Text, p int, width float32) *tableSpan {
	if width <= 0 {
		return nil
	}
	if !ed.tableText.Same(t) {
		ed.tableText = t
		clear(ed.tableAt)
		ed.tableAt = ed.tableAt[:0]
	}
	i, at := slices.BinarySearchFunc(ed.tableAt, p, func(r tableRows, p int) int {
		switch {
		case r.z < p:
			return -1
		case r.a > p:
			return 1
		}
		return 0
	})
	if at {
		if ts := ed.tableAt[i].ts; ts.width == width && ts.gen == ed.lookGen {
			return ts
		}
	}
	a, z := tableOf(t, p)
	first := seqAt(t.seq(), a).id
	sig := tableSig(t, a, z)
	var found *tableSpan
	for _, ts := range ed.tables {
		if ts.first == first && ts.sig == sig && ts.width == width && ts.gen == ed.lookGen {
			found = ts
			break
		}
	}
	if found == nil {
		found = ed.workColumns(t, a, z, width)
		found.first, found.sig = first, sig
		// The table's columns as they were go.
		kept := ed.tables[:0]
		for _, ts := range ed.tables {
			if ts.first != first {
				kept = append(kept, ts)
			}
		}
		ed.tables = append(kept, found)
		if len(ed.tables) > 64 {
			ed.tables = ed.tables[1:]
		}
	}
	found.a, found.z = a, z
	if r := (tableRows{a, z, found}); at {
		ed.tableAt[i] = r
	} else {
		ed.tableAt = slices.Insert(ed.tableAt, i, r)
	}
	return found
}

// tableRows is a table's rows, a to z, of a version of the text, and its
// columns.
type tableRows struct {
	a, z int
	ts   *tableSpan
}

// workColumns works out the columns of the table of rows a to z.
func (ed *editor) workColumns(t Text, a, z int, width float32) *tableSpan {
	lk := &ed.look
	var want []float32
	// Cells over several columns widen those only by what they lack.
	type wide struct {
		k, n int
		w    float32
	}
	var spanning []wide
	limit := min(z, a+measuredRows-1)
	seqEach(t.seq(), a, func(q int, para *richPara) bool {
		ws := ed.naturalWidthsPara(t, q, para)
		for k, w := range ws {
			if k >= len(want) {
				want = append(want, 0)
			}
			if n := para.style.CellSpan(k, func(k int) bool { return k >= len(ws) || ws[k] == 0 }); n > 1 {
				spanning = append(spanning, wide{k, n, w})
				continue
			}
			want[k] = max(want[k], w)
		}
		return q < limit
	})
	columns := seqAt(t.seq(), a).style.Columns
	n := max(len(want), len(columns), 1)
	for len(want) < n {
		want = append(want, 0)
	}
	padX, _ := lk.cellPadding()
	for k := range want {
		want[k] = max(want[k]+2*padX, lk.size*minColumnWidth)
	}
	for _, c := range spanning {
		var have float32
		columns := want[c.k:min(c.k+c.n, n)]
		for _, w := range columns {
			have += w
		}
		if need := c.w + 2*padX; need > have {
			for k := range columns {
				columns[k] *= need / have
			}
		}
	}
	var sum float32
	for _, w := range want {
		sum += w
	}
	// The rows are laid out within their indentation, their list's marker
	// and their quotations' bars, as the text of other paragraphs is.
	leftInset, rightInset := lk.insets(seqAt(t.seq(), a).style)
	avail := max(width-leftInset-rightInset-1, 1)
	opts := ed.opts.TableLayout
	minW := lk.size * minColumnWidth
	view := ed.tableViews[seqAt(t.seq(), a).id]
	out := make([]float32, n)
	switch {
	case len(view.widths) == n:
		copy(out, view.widths)
		switch opts.Mode {
		case TableWidthFill:
			fitColumns(out, avail, minW)
		case TableWidthAuto:
			var requested float32
			for _, w := range out {
				requested += w
			}
			if requested > avail {
				fitColumns(out, avail, min(1, avail/float32(n)))
			}
		}
	case opts.Mode == TableWidthFixed:
		for k := range out {
			out[k] = want[k]
			if k < len(opts.Widths) && opts.Widths[k] > 0 {
				out[k] = max(minW, opts.Widths[k])
			}
		}
	case opts.Mode == TableWidthFill && sum <= avail:
		copy(out, want)
		fitColumns(out, avail, minW)
	case sum <= avail:
		copy(out, want)
		if lk.TableFill {
			for k := range out {
				out[k] += (avail - sum) * want[k] / sum
			}
		}
	case opts.Mode == TableWidthFill && avail < minW*float32(n):
		for k := range out {
			out[k] = minW
		}
	default:
		fixed := make([]bool, n)
		left, free := avail, n
		for changed := true; changed && free > 0; {
			changed = false
			share := left / float32(free)
			for k := range want {
				if !fixed[k] && want[k] <= share {
					fixed[k], out[k] = true, want[k]
					left -= want[k]
					free--
					changed = true
				}
			}
		}
		for k := range want {
			if !fixed[k] {
				out[k] = max(left/float32(free), 1)
			}
		}
	}
	var key strings.Builder
	var total float32
	for _, w := range out {
		total += w
		key.WriteString(strconv.FormatFloat(float64(w), 'f', 2, 32))
		key.WriteByte(' ')
	}
	overflow := max(0, total-avail)
	offset := min(view.offset, overflow)
	key.WriteString(strconv.FormatFloat(float64(offset), 'f', 2, 32))
	key.WriteString(columns)
	return &tableSpan{width: width, gen: ed.lookGen, widths: out, columns: columns, key: key.String(), offset: offset, overflow: overflow, avail: avail}
}

// hasStyledSpans reports whether any span overrides the base text.Style or
// carries object/box metrics. Plain default spans behave identically to empty
// Params.Spans while avoiding EncodeSpans/DecodeSpans overhead.
func hasStyledSpans(spans []text.Span) bool {
	for i := range spans {
		sp := spans[i]
		sp.End = 0
		if sp != (text.Span{}) {
			return true
		}
	}
	return false
}

// naturalWidthsPara returns the width of each of row q's cells on one line,
// its widest line where it breaks, kept until the row's runs change.
func (ed *editor) naturalWidthsPara(t Text, q int, para *richPara) []float32 {
	runs, nruns := fingerprint(para)
	if c, ok := ed.natural[para.id]; ok && c.runs == runs && c.nruns == nruns && c.style == para.style && c.gen == ed.lookGen {
		return c.widths
	}
	lk := &ed.look
	ts := lk.paraStyle(para.style)
	var ws []float32
	cell := func(s string, spans []text.Span) {
		p := text.Params{Text: strings.ReplaceAll(s, string(CellLineBreak), "\n"), Style: ts}
		if hasStyledSpans(spans) {
			p.Spans = text.EncodeSpans(spans)
		}
		ws = append(ws, ed.ts.Layout(p).Width)
	}
	line := lineOf(t, q)
	oneByte := len(line) == para.n
	var b strings.Builder
	var spans []text.Span
	end := 0
	off, at := 0, 0
	for r := range eachRun(para.runs) {
		if at >= para.n {
			break
		}
		n := min(r.n, para.n-at)
		var e int
		if at+n >= para.n {
			e = len(line)
		} else if oneByte {
			e = min(off+n, len(line))
		} else {
			e = advanceRunes(line, off, n)
		}
		look, sp := lk.runLookOf(r.a, para.style)
		if look.attachment != nil && look.attachment.Kind == ImageObject {
			// A picture is part of what its column has to hold.
			sp.ObjectWidth, sp.ObjectHeight = look.ow, look.oh
		}
		for rest := line[off:e]; ; {
			part, after, cut := strings.Cut(rest, string(CellSeparator))
			if part != "" {
				b.WriteString(part)
				end += rope.CountRunes(part)
				sp.End = end
				spans = append(spans, sp)
			}
			if !cut {
				break
			}
			cell(b.String(), spans)
			b.Reset()
			spans, end = spans[:0], 0
			rest = after
		}
		off, at = e, at+n
	}
	cell(b.String(), spans)
	if ed.natural == nil || len(ed.natural) > 4096 {
		ed.natural = map[uint64]naturalCells{}
	}
	ed.natural[para.id] = naturalCells{runs: runs, nruns: nruns, style: para.style, gen: ed.lookGen, widths: ws}
	return ws
}

// naturalCells are a row's cells' widths on one line, for the runs and
// style they were measured for.
type naturalCells struct {
	runs   *seq[attrRun]
	nruns  int
	style  ParagraphStyle
	gen    uint32
	widths []float32
}

// layRow lays a row's text out in its table's columns: its runs' spans
// cut at the tabs, each cell's lines broken at its line separators.
func (ed *editor) layRow(p int, s string, spans []text.Span, looks []runLook, ts text.Style, st ParagraphStyle, width float32) *rowText {
	lk := &ed.look
	var widths []float32
	columns := st.Columns
	if tw := ed.tableWidths(ed.text, p, ed.width); tw != nil {
		widths, columns = tw.widths, tw.columns
	}
	type cellRange struct{ b0, b1, r0, r1 int }
	var cellsBuf [8]cellRange
	cells := cellsBuf[:0]
	b0, r0 := 0, 0
	for rest := s; ; {
		part, after, cut := strings.Cut(rest, string(CellSeparator))
		b1 := b0 + len(part)
		r1 := r0 + rope.CountRunes(part)
		cells = append(cells, cellRange{b0: b0, b1: b1, r0: r0, r1: r1})
		if !cut {
			break
		}
		b0 = b1 + 1
		r0 = r1 + 1
		rest = after
	}
	if len(widths) == 0 {
		n := rowColumns(st, len(cells))
		widths = make([]float32, n)
		for k := range widths {
			widths[k] = max(width/float32(n), 1)
		}
	}
	n := len(widths)
	padX, padY := lk.cellPadding()
	edges := make([]float32, n+1)
	for i, w := range widths {
		edges[i+1] = edges[i] + w
	}
	t := &rowText{
		edges: edges,
		w:     edges[n],
		cells: make([]rowCell, 0, len(cells)),
	}
	styled := hasStyledSpans(spans)
	var csBuf [8]text.Span
	var tallest float32
	lead, until := 0, 0 // the cell before that spans up to column until
	for k, c := range cells {
		span := 1
		if k >= until {
			span = st.CellSpan(k, func(k int) bool { return k >= len(cells) || cells[k].r0 == cells[k].r1 })
			lead, until = k, k+span
		}
		colW := widths[min(k, n-1)]
		for j := k + 1; j < min(k+span, n); j++ {
			colW += widths[j]
		}
		inner := max(colW-2*padX, 1)
		params := text.Params{
			Text:       strings.ReplaceAll(s[c.b0:c.b1], string(CellLineBreak), "\n"),
			Style:      ts,
			Width:      inner,
			KeepSpaces: true,
		}
		switch columnAlign(columns, k) {
		case AlignCenter:
			params.Align = text.Center
		case AlignEnd:
			params.Align = text.End
		}
		if styled {
			cs := csBuf[:0]
			for i, sp := range spans {
				if sp.End <= c.r0 {
					continue
				}
				x := sp
				if r := &looks[i]; r.attachment != nil && r.ow > inner {
					// Wider than its cell: it shrinks to it, keeping its shape.
					k := inner / r.ow
					r.ow, r.oh, r.od = inner, r.oh*k, r.od*k
					x.ObjectWidth, x.ObjectHeight, x.ObjectDescent = r.ow, r.oh, r.od
				}
				x.End = min(sp.End, c.r1) - c.r0
				if x.End > 0 {
					cs = append(cs, x)
				}
				if sp.End >= c.r1 {
					break
				}
			}
			if hasStyledSpans(cs) {
				params.Spans = text.EncodeSpans(cs)
			}
		}
		l := ed.ts.Layout(params)
		h := l.Height
		if len(l.Lines) == 0 {
			_, _, h = ed.ts.Metrics(ts)
		}
		tallest = max(tallest, h)
		x := t.edges[min(k, n-1)] + padX
		t.cells = append(t.cells, rowCell{l: l, x: x, y: padY, r0: c.r0, r1: c.r1, lead: lead, span: span})
	}
	t.h = tallest + 2*padY
	return t
}

// paintRow paints a row's grid behind its text: the header's fill, its
// lines between cells and around the table.
func (ed *editor) paintRow(p *ui.Painter, pv *paraView, t *rowText, x, y float32) {
	lk := &ed.look
	line := lk.TableBorder
	if pv.key.style.Row == HeaderRow {
		p.Fill(ui.Rect{X: x, Y: y, W: t.w, H: t.h}, lk.TableHeaderBackground, 0)
	}
	if pv.key.ctx.header {
		p.Fill(ui.Rect{X: x, Y: y, W: t.w, H: 1}, line, 0)
	}
	p.Fill(ui.Rect{X: x, Y: y + t.h - 1, W: t.w, H: 1}, line, 0)
	for k, e := range t.edges {
		if t.spanned(k) {
			continue
		}
		ex := min(x+e, x+t.w-1)
		p.Fill(ui.Rect{X: ex, Y: y, W: 1, H: t.h}, line, 0)
	}
}
