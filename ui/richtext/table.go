package richtext

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/rope"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// TableRow is what row of a table a paragraph is (ParagraphStyle.Row).
type TableRow uint8

const (
	// NoRow is a paragraph that is not a row of a table.
	NoRow TableRow = iota
	// HeaderRow is a table's first row, which starts it.
	HeaderRow
	// BodyRow is a row after it.
	BodyRow
)

// HTMLTableKind says a table is HTML's (ParagraphStyle.HTMLTable).
type HTMLTableKind uint8

const (
	// NotHTMLTable is a table of the Markdown's pipes.
	NotHTMLTable HTMLTableKind = iota
	// HTMLCells is a <table> of <td> cells.
	HTMLCells
	// HTMLHeaderCells is a <table> whose first row has <th> cells.
	HTMLHeaderCells
	// HTMLMergedCells and HTMLMergedHeaderCells are the two with cells that
	// span rows or columns (colspan, rowspan), which the text has once, in
	// the first of their places. Such a table cannot be sorted.
	HTMLMergedCells
	HTMLMergedHeaderCells
)

// merged reports whether cells of the table span others.
func (k HTMLTableKind) merged() bool { return k == HTMLMergedCells || k == HTMLMergedHeaderCells }

// headed reports whether the table's first row has <th> cells.
func (k HTMLTableKind) headed() bool { return k == HTMLHeaderCells || k == HTMLMergedHeaderCells }

const (
	// CellSeparator parts a row's cells.
	CellSeparator = '\t'
	// CellLineBreak breaks a cell's line, as <br> in Markdown.
	CellLineBreak = ' '
)

// columnsOf returns a table's alignments as ParagraphStyle.Columns.
func columnsOf(aligns []parser.Align) string {
	var b strings.Builder
	for _, a := range aligns {
		switch a {
		case parser.AlignLeft:
			b.WriteByte('l')
		case parser.AlignCenter:
			b.WriteByte('c')
		case parser.AlignRight:
			b.WriteByte('r')
		default:
			b.WriteByte('-')
		}
	}
	return b.String()
}

// columnAlign returns how a column of columns aligns its cells' lines.
func columnAlign(columns string, k int) Alignment {
	if k < len(columns) {
		switch columns[k] {
		case 'c':
			return AlignCenter
		case 'r':
			return AlignEnd
		}
	}
	return AlignStart
}

// maxCellSpan is the most columns ParagraphStyle.CellSpans has a cell span: up
// to '~'.
const maxCellSpan = '~' - '0'

// CellSpan returns how many columns the row's cell in column k spans, 1 for
// its own alone. empty reports whether the row's cell in a column has no text:
// a cell spans only cells that are.
func (s ParagraphStyle) CellSpan(k int, empty func(k int) bool) int {
	if k < 0 || k >= len(s.CellSpans) {
		return 1
	}
	n := min(int(s.CellSpans[k])-'0', len(s.CellSpans)-k)
	for j := 1; j < n; j++ {
		if !empty(k + j) {
			return 1
		}
	}
	return max(n, 1)
}

// uncovered returns i, or where the cell spanning the one i is in ends, for a
// caret not to be in a cell that does not show.
func (t Text) uncovered(i int) int {
	p := t.paraAt(i)
	st := seqAt(t.seq(), p).style
	if st.CellSpans == "" {
		return i
	}
	cells := strings.Split(lineOf(t, p), string(CellSeparator))
	at, start := t.columnAt(i), t.paraStart(p)
	for k := 0; k < len(cells); {
		n := st.CellSpan(k, func(k int) bool { return k >= len(cells) || cells[k] == "" })
		if at > k && at < k+n {
			return start + utf8.RuneCountInString(cells[k])
		}
		for ; n > 0 && k < len(cells); n-- {
			start += utf8.RuneCountInString(cells[k]) + 1
			k++
		}
	}
	return i
}

// splitCells returns a row's runs as its cells' runs, at the tabs.
func splitCells(runs []Run) [][]Run { return splitRuns(runs, CellSeparator) }

// splitRuns returns runs cut at each sep, which goes.
func splitRuns(runs []Run, sep rune) [][]Run {
	parts := [][]Run{nil}
	for _, r := range runs {
		for {
			part, rest, cut := strings.Cut(r.Text, string(sep))
			if part != "" {
				parts[len(parts)-1] = append(parts[len(parts)-1], Run{Text: part, Attributes: r.Attributes})
			}
			if !cut {
				break
			}
			parts = append(parts, nil)
			r.Text = rest
		}
	}
	return parts
}

// cellText returns s as a cell's text: no tabs, its lines broken by line
// separators.
var cellTextReplacer = strings.NewReplacer("\t", " ", "\r\n", string(CellLineBreak), "\n", string(CellLineBreak))

func cellText(s string) string {
	if !strings.ContainsAny(s, "\t\r\n") {
		return s
	}
	return cellTextReplacer.Replace(s)
}

// sameTable reports whether a body row of style b, right after a row of
// style a, is a row of a's table: at the same depth of quotation and
// indentation. The editor lays tables out by it, and Markdown writes them.
func sameTable(a, b ParagraphStyle) bool {
	return a.Row != NoRow && b.Row == BodyRow && a.quoteDepth() == b.quoteDepth() && a.Indent == b.Indent
}

// tableEnd returns the paragraph after the table whose first row is
// paras[i].
func tableEnd(paras []Paragraph, i int) int {
	j := i + 1
	for j < len(paras) && sameTable(paras[i].Style, paras[j].Style) {
		j++
	}
	return j
}

// headerRow reports whether the row shows as its table's header: the first of a
// table of HTML with no <th> starts the table and is a row like the others.
func (s ParagraphStyle) headerRow() bool {
	return s.Row == HeaderRow && (s.HTMLTable == NotHTMLTable || s.HTMLTable.headed())
}

// writeHTMLTable writes the rows as a <table>, a row and a cell to a line, so
// that a table the document had as HTML stays one.
func writeHTMLTable(b *strings.Builder, rows []Paragraph, quote string) {
	n := len(rows[0].Style.Columns)
	cells := make([][][]Run, len(rows))
	for i, r := range rows {
		cells[i] = splitCells(r.Runs)
		n = max(n, len(cells[i]))
	}
	b.WriteString(quote + "<table>")
	for i, row := range cells {
		tag := "td"
		if i == 0 && rows[0].Style.HTMLTable.headed() {
			tag = "th"
		}
		b.WriteString("\n" + quote + "  <tr>")
		for k := 0; k < n; {
			span := rows[i].Style.CellSpan(k, func(k int) bool { return k >= len(row) || len(row[k]) == 0 })
			b.WriteString("\n" + quote + "    <" + tag)
			if span > 1 {
				b.WriteString(` colspan="` + strconv.Itoa(span) + `"`)
			}
			if columns := rows[i].Style.Columns; k < len(columns) {
				switch columns[k] {
				case 'c':
					b.WriteString(` align="center"`)
				case 'r':
					b.WriteString(` align="right"`)
				}
			}
			b.WriteString(">")
			if k < len(row) {
				writeHTMLRuns(b, row[k])
			}
			b.WriteString("</" + tag + ">")
			k += span
		}
		b.WriteString("\n" + quote + "  </tr>")
	}
	b.WriteString("\n" + quote + "</table>")
}

// writeMarkdownTable writes the rows as a GFM table: the first as its
// header, the delimiter row with the first row's alignments, every row as
// many cells as the table's widest. Markdown has no table without a
// header: rows with none before them go under an empty one, and stay
// body rows.
func writeMarkdownTable(b *strings.Builder, rows []Paragraph, quote string) {
	cols := rows[0].Style.Columns
	n := len(cols)
	cells := make([][][]Run, len(rows))
	for i, r := range rows {
		cells[i] = splitCells(r.Runs)
		n = max(n, len(cells[i]))
	}
	line := func(cs [][]Run) {
		b.WriteString(quote + "|")
		for k := range n {
			s := ""
			if k < len(cs) {
				s = cellMarkdown(cs[k])
			}
			b.WriteString(" " + s + " |")
		}
	}
	if rows[0].Style.Row != HeaderRow {
		cells = append([][][]Run{nil}, cells...)
	}
	for i := range cells {
		if i > 0 {
			b.WriteByte('\n')
		}
		line(cells[i])
		if i == 0 {
			b.WriteString("\n" + quote + "|")
			for k := range n {
				switch {
				case k < len(cols) && cols[k] == 'l':
					b.WriteString(" :--- |")
				case k < len(cols) && cols[k] == 'c':
					b.WriteString(" :---: |")
				case k < len(cols) && cols[k] == 'r':
					b.WriteString(" ---: |")
				default:
					b.WriteString(" --- |")
				}
			}
		}
	}
}

// cellMarkdown returns a cell's runs as Markdown in a table: each of its
// lines written on its own and joined by <br>, as a code span or a mark
// can't hold one, and the pipes escaped, in code spans too, as GFM's
// tables have them.
func cellMarkdown(runs []Run) string {
	lines := splitRuns(runs, CellLineBreak)
	out := make([]string, len(lines))
	for i, l := range lines {
		var c strings.Builder
		writeMarkdownRuns(&c, l)
		out[i] = strings.ReplaceAll(withoutBlockEscape(c.String()), "|", "\\|")
	}
	return strings.Join(out, "<br>")
}

// withoutBlockEscape is s without the backslash that escapeBlockStart put before
// what would start a block ("#", "1.", "-"): a table's cell is inline text, in
// which "# Name" is a header cell, not a heading. A backslash of the text is
// written doubled, and stays.
func withoutBlockEscape(s string) string {
	if len(s) >= 2 && s[0] == '\\' && strings.IndexByte("#>-+=", s[1]) >= 0 {
		return s[1:]
	}
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i > 0 && i+1 < len(s) && s[i] == '\\' && (s[i+1] == '.' || s[i+1] == ')') {
		return s[:i] + s[i+1:]
	}
	return s
}

// keepCells returns how to replace the runes from start to end with s and
// keep a table's shape: the spans of the range to delete, between the tabs
// of its rows and the newlines at its rows, which stay, and what goes at
// start, s made a cell's text when start is in a row that stays. ok is
// false where the range touches no row, for the plain replace. A table the
// range holds whole, from its first row's start to its last row's end,
// goes with its rows' tabs and newlines, as select all and Delete take it
// away; plain is set when the row at start goes so, for its paragraph to
// be one no more. Leading or trailing empty paragraphs at the ends of the
// range go beside a kept row, so Backspace and Delete take an empty
// paragraph away and keep the row, without merging surrounding paragraphs
// or tables across it.
func keepCells(t Text, start, end int, s string) (spans [][2]int, ins string, plain, ok bool) {
	seq := t.seq()
	n := t.ParagraphCount()
	pa, pz := t.paraAt(start), t.paraAt(end)
	isRow := func(p int) bool { return seqAt(seq, p).style.Row != NoRow }
	row := false
	seqEach(seq, pa, func(p int, rp *richPara) bool {
		if rp.style.Row != NoRow {
			row = true
			return false
		}
		return p < pz
	})
	if !row {
		return nil, s, false, false
	}
	// kept reports whether row p stays: a paragraph that is a row of a
	// table the range doesn't hold whole.
	type tableRange struct {
		a, z  int
		whole bool
	}
	var tables []tableRange
	kept := func(p int) bool {
		if p >= n || !isRow(p) {
			return false
		}
		// The range goes forward: the table last found first.
		for i := len(tables) - 1; i >= 0; i-- {
			if r := tables[i]; r.a <= p && p <= r.z {
				return !r.whole
			}
		}
		// If the range does not even span row p whole, it cannot span the
		// table holding row p whole; skip walking the table.
		rp := seqAt(seq, p)
		// If row p directly continues the previous non-whole table range, extend
		// it in O(1) so multi-row partial selections stay linear.
		if k := len(tables) - 1; k >= 0 && !tables[k].whole && p == tables[k].z+1 && sameTable(seqAt(seq, p-1).style, rp.style) {
			tables[k].z = p
			return true
		}
		ps := t.paraStart(p)
		if start > ps || end < ps+rp.n {
			tables = append(tables, tableRange{p, p, false})
			return true
		}
		// Walk only within [pa, pz]: if the table extends outside the edited
		// paragraph span, the range cannot hold it whole.
		a, z := p, p
		ruledOut := false
		if p > 0 {
			prev := rp.style
			seqEachBack(seq, p-1, func(i int, q *richPara) bool {
				if !sameTable(q.style, prev) {
					return false
				}
				if i < pa {
					ruledOut = true
					return false
				}
				a = i
				prev = q.style
				return true
			})
		}
		if !ruledOut && p+1 < n {
			prev := rp.style
			seqEach(seq, p+1, func(i int, q *richPara) bool {
				if !sameTable(prev, q.style) {
					return false
				}
				if i > pz {
					ruledOut = true
					return false
				}
				z = i
				prev = q.style
				return true
			})
		}
		w := !ruledOut && start <= t.paraStart(a) && end >= t.paraStart(z)+seqAt(seq, z).n
		tables = append(tables, tableRange{a, z, w})
		return !w
	}
	plain = isRow(pa) && !kept(pa)
	if kept(pa) {
		s = cellText(s)
	}
	if start >= end {
		return nil, s, plain, true
	}
	// Leading and trailing empty non-row paragraphs within [pa, pz] can be
	// removed beside a kept row without bridging across to another paragraph.
	emptyBefore, emptyAfter := pa-1, pz+1
	if pa < pz {
		seqEach(seq, pa, func(i int, q *richPara) bool {
			if q.style.Row != NoRow || q.n != 0 {
				return false
			}
			emptyBefore = i
			return i < pz
		})
		seqEachBack(seq, pz, func(i int, q *richPara) bool {
			if q.style.Row != NoRow || q.n != 0 {
				return false
			}
			emptyAfter = i
			return i > pa
		})
	}
	// stays reports whether the newline after paragraph p stays.
	stays := func(p int) bool {
		switch {
		case p <= emptyBefore:
			return false // leading empty paragraphs go, their newlines with them
		case kept(p) && p+1 >= emptyAfter:
			return false // the row takes trailing empty paragraphs after it
		}
		return kept(p) || kept(p+1)
	}
	from, p, at := start, pa, start
	b0 := rope.ByteOfRune(t.text, start)
	b1 := rope.ByteOfRune(t.text, end)
	rope.Chunks(t.text, b0, b1, func(chunk string) bool {
		if !strings.ContainsAny(chunk, "\t\n") {
			at += rope.CountRunes(chunk)
			return true
		}
		for _, r := range chunk {
			stay := false
			switch r {
			case CellSeparator:
				stay = kept(p)
			case '\n':
				stay = stays(p)
				p++
			}
			if stay {
				if at > from {
					spans = append(spans, [2]int{from, at})
				}
				from = at + 1
			}
			at++
		}
		return true
	})
	if end > from {
		spans = append(spans, [2]int{from, end})
	}
	// Deleting from a paragraph's start through the end of a removed table
	// joins that paragraph onto the table's last row, inheriting its Row
	// style in Text.Replace; clear it unless that row stayed. Conversely,
	// deleting leading empty paragraphs onto a kept row lands start in that
	// row, so s must be sanitized for a cell.
	if len(spans) > 0 && spans[0][0] == start && start == t.paraStart(pa) {
		p0 := t.paraAt(spans[0][1])
		if !plain {
			plain = isRow(p0) && !kept(p0)
		}
		if kept(p0) {
			s = cellText(s)
		}
	}
	return spans, s, plain, true
}

// unrow makes the paragraph at i no row, as what's left where a row went
// whole.
func unrow(e *Edit, i int) {
	e.FormatParagraphs(i, i, func(s *ParagraphStyle) { s.Row, s.Columns = NoRow, "" })
}

// cellOf returns t as the text of one cell of a row of style st, as a
// paste puts it there: its paragraphs the cell's lines, its tabs spaces.
func cellOf(t Text, st ParagraphStyle) Text {
	st.ID = ""
	p := Paragraph{Style: st}
	first := true
	for _, q := range t.Paragraphs() {
		if !first {
			p.Runs = append(p.Runs, Run{Text: string(CellLineBreak)})
		}
		first = false
		for _, r := range q.Runs {
			r.Text = cellText(r.Text)
			p.Runs = append(p.Runs, r)
		}
	}
	return TextOf(p)
}
