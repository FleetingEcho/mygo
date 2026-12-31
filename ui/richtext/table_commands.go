package richtext

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/rope"
)

// AddTableRow inserts an empty row above or below the caret's row.
// Above a header, the new row becomes the header and the old one becomes a body row.
func (d *Document) AddTableRow(above bool) {
	d.Edit(func(e *Edit) { e.addTableRow(e.Text().paraAt(e.d.caret), above) })
}

func (e *Edit) addTableRow(p int, above bool) {
	text := e.Text()
	style := seqAt(text.seq(), p).style
	if style.Row == NoRow {
		return
	}
	a, z := tableBounds(text, p)
	cols := tableColumns(text, a, z)
	at := p
	style.ID, style.Columns, style.CellSpans = "", cols, ""
	if above && style.Row == HeaderRow {
		start := text.paraStart(p)
		e.FormatParagraphs(start, start, func(s *ParagraphStyle) { s.Row = BodyRow })
	} else {
		style.Row = BodyRow
	}
	if !above {
		at++
	}
	text = e.Text()
	left, right := text.splitParagraphs(at)
	row := TextOf(Paragraph{Style: style, Runs: []Run{{Text: strings.Repeat("\t", len(cols)-1)}}})
	updated := joinParagraphs(joinParagraphs(left, row), right)
	e.d.apply(e.step, text.paraStart(at), 0, updated.Len()-text.Len(), updated)
	caret := updated.paraStart(at)
	e.Select(caret, caret)
}

// AddTableColumnAfter inserts an empty column to the right of the caret's
// cell, preserving the contents and alignment of the other columns.
func (d *Document) AddTableColumnAfter() {
	d.Edit(func(e *Edit) {
		text := e.Text()
		p := text.paraAt(d.caret)
		if seqAt(text.seq(), p).style.Row == NoRow {
			return
		}
		a, z := tableBounds(text, p)
		cols := tableColumns(text, a, z)
		column := strings.Count(text.Slice(text.paraStart(p), d.caret).String(), "\t") + 1
		for i := z; i >= a; i-- {
			start := text.paraStart(i)
			line := rope.TextOf(text.text).Line(i)
			cells := strings.Count(line, "\t") + 1
			if cells < len(cols) {
				end := start + seqAt(text.seq(), i).n
				e.ReplaceString(end, end, strings.Repeat("\t", len(cols)-cells), Attributes{})
				line += strings.Repeat("\t", len(cols)-cells)
			}
			end := start + cellStart(line, column) - 1
			e.ReplaceString(end, end, "\t", Attributes{})
			e.FormatParagraphs(start, start, func(s *ParagraphStyle) {
				own := s.rowColumns(cols)
				s.Columns = own[:column] + "-" + own[column:]
			})
		}
		text = e.Text()
		caret := text.paraStart(p) + cellStart(rope.TextOf(text.text).Line(p), column)
		e.Select(caret, caret)
	})
}

// AddTableColumnBefore inserts an empty column to the left of the caret's
// cell, preserving the contents and alignment of the other columns.
func (d *Document) AddTableColumnBefore() {
	d.Edit(func(e *Edit) {
		text := e.Text()
		p := text.paraAt(d.caret)
		if seqAt(text.seq(), p).style.Row == NoRow {
			return
		}
		a, z := tableBounds(text, p)
		cols := tableColumns(text, a, z)
		column := strings.Count(text.Slice(text.paraStart(p), d.caret).String(), "\t")
		for i := z; i >= a; i-- {
			start := text.paraStart(i)
			line := rope.TextOf(text.text).Line(i)
			cells := strings.Count(line, "\t") + 1
			if cells < len(cols) {
				end := start + seqAt(text.seq(), i).n
				e.ReplaceString(end, end, strings.Repeat("\t", len(cols)-cells), Attributes{})
				line += strings.Repeat("\t", len(cols)-cells)
			}
			at := start + cellStart(line, column)
			e.ReplaceString(at, at, "\t", Attributes{})
			e.FormatParagraphs(start, start, func(s *ParagraphStyle) {
				own := s.rowColumns(cols)
				s.Columns = own[:column] + "-" + own[column:]
			})
		}
		text = e.Text()
		caret := text.paraStart(p) + cellStart(rope.TextOf(text.text).Line(p), column)
		e.Select(caret, caret)
	})
}

// DeleteTableRow removes the caret's row. The next row becomes the header
// when the original header is removed.
func (d *Document) DeleteTableRow() {
	d.Edit(func(e *Edit) {
		text := e.Text()
		p := text.paraAt(d.caret)
		style := seqAt(text.seq(), p).style
		if style.Row == NoRow {
			return
		}
		promote := style.Row == HeaderRow && p+1 < text.ParagraphCount() && sameTable(style, seqAt(text.seq(), p+1).style)
		e.deleteTableRows(p, p)
		if promote {
			at, _ := e.Selection()
			e.FormatParagraphs(at, at, func(s *ParagraphStyle) { s.Row, s.Columns = HeaderRow, s.rowColumns(style.Columns) })
		}
	})
}

// DeleteTableColumn removes the caret's column from every row. Removing the
// only column removes the table.
func (d *Document) DeleteTableColumn() {
	d.Edit(func(e *Edit) {
		text := e.Text()
		p := text.paraAt(d.caret)
		if seqAt(text.seq(), p).style.Row == NoRow {
			return
		}
		a, z := tableBounds(text, p)
		cols := tableColumns(text, a, z)
		if len(cols) == 1 {
			e.deleteTableRows(a, z)
			return
		}
		column := strings.Count(text.Slice(text.paraStart(p), d.caret).String(), "\t")
		lines := rope.TextOf(text.text)
		for i := z; i >= a; i-- {
			start, line := text.paraStart(i), lines.Line(i)
			cells := strings.Count(line, "\t") + 1
			if column < cells {
				from := cellStart(line, column)
				to := utf8.RuneCountInString(line)
				if column+1 < cells {
					to = cellStart(line, column+1)
				} else if column > 0 {
					from-- // the last cell takes its preceding tab
				}
				if from < to {
					e.ReplaceString(start+from, start+to, "", Attributes{})
				}
			}
			e.FormatParagraphs(start, start, func(s *ParagraphStyle) {
				own := s.rowColumns(cols)
				s.Columns = own[:column] + own[column+1:]
			})
		}
		text = e.Text()
		line := rope.TextOf(text.text).Line(p)
		caret := text.paraStart(p) + cellStart(line, min(column, strings.Count(line, "\t")))
		e.Select(caret, caret)
	})
}

// DeleteTable removes the table containing the caret in one undo step.
func (d *Document) DeleteTable() {
	d.Edit(func(e *Edit) {
		text := e.Text()
		p := text.paraAt(d.caret)
		if seqAt(text.seq(), p).style.Row != NoRow {
			a, z := tableBounds(text, p)
			e.deleteTableRows(a, z)
		}
	})
}

func (e *Edit) deleteTableRows(first, last int) {
	text := e.Text()
	left, rest := text.splitParagraphs(first)
	_, right := rest.splitParagraphs(last - first + 1)
	updated := joinParagraphs(left, right)
	cut := text.paraStart(first)
	if last+1 == text.ParagraphCount() && first > 0 {
		cut-- // removing the trailing rows also removes their preceding newline
	}
	e.d.apply(e.step, cut, text.Len()-updated.Len(), 0, updated)
	caret := updated.paraStart(min(first, updated.ParagraphCount()-1))
	e.Select(caret, caret)
}

// tableBounds returns the first and last rows of the table of paragraph p.
func tableBounds(t Text, p int) (a, z int) {
	a, z = p, p
	s := t.seq()
	for a > 0 && sameTable(seqAt(s, a-1).style, seqAt(s, a).style) {
		a--
	}
	for z+1 < t.ParagraphCount() && sameTable(seqAt(s, z).style, seqAt(s, z+1).style) {
		z++
	}
	return a, z
}

func tableColumns(t Text, a, z int) string {
	cols := strings.ReplaceAll(seqAt(t.seq(), a).style.Columns, "|", "-")
	n := max(1, len(cols))
	for i := a; i <= z; i++ {
		n = max(n, rowColumns(seqAt(t.seq(), i).style, strings.Count(rope.TextOf(t.text).Line(i), "\t")+1))
	}
	return cols + strings.Repeat("-", n-len(cols))
}

// rowColumns returns how a row of style s aligns its cells, in a table whose
// columns are cols: as they are, but for a row of HTML's, which has its own.
func (s ParagraphStyle) rowColumns(cols string) string {
	if s.HTMLTable == NotHTMLTable {
		return cols
	}
	n := min(len(s.Columns), len(cols))
	return s.Columns[:n] + strings.Repeat("-", len(cols)-n)
}

func cellStart(line string, column int) int {
	start := 0
	for range column {
		cell, rest, _ := strings.Cut(line, "\t")
		start += utf8.RuneCountInString(cell) + 1
		line = rest
	}
	return start
}

// columnAt returns the column of the cell holding rune i of a table.
func (t Text) columnAt(i int) int {
	return strings.Count(t.Slice(t.paraStart(t.paraAt(i)), i).String(), "\t")
}

// alignColumns aligns the columns of the cells selected, when the selection is
// within one table, whose columns align rather than its paragraphs. It reports
// whether it was.
func (d *Document) alignColumns(a Alignment) bool {
	from, to := d.span()
	first, last := d.text.paragraphSpan(from, to)
	if seqAt(d.text.seq(), first).style.Row == NoRow {
		return false
	}
	top, bottom := tableBounds(d.text, first)
	if last > bottom {
		return false
	}
	k, end := d.text.columnAt(from), d.text.columnAt(to)
	cols := tableColumns(d.text, top, bottom)
	if first != last {
		// Rows between hold every column.
		k, end = 0, len(cols)-1
	}
	letter := byte('l')
	switch a {
	case AlignCenter:
		letter = 'c'
	case AlignEnd:
		letter = 'r'
	}
	anchor, caret, typing := d.anchor, d.caret, d.typing
	start := d.text.paraStart(top)
	_, stop := d.text.ParagraphRange(d.text.paraStart(bottom))
	d.edit(false, func(e *Edit) {
		e.FormatParagraphs(start, stop, func(s *ParagraphStyle) {
			own := []byte(s.rowColumns(cols))
			for i := k; i <= end && i < len(own); i++ {
				own[i] = letter
			}
			s.Columns = string(own)
		})
	})
	d.anchor, d.caret, d.typing = anchor, caret, typing
	return true
}
