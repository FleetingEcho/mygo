package richtext

import (
	"strings"
	"unicode/utf8"
)

func (ed *editor) inTableSelection() bool {
	a, z := ed.selection()
	if ed.text.ParagraphStyleAt(a).Row == NoRow {
		return false
	}
	if a == z {
		return true
	}
	_, last := tableBounds(ed.text, ed.text.paraAt(a))
	return ed.text.paraAt(z) <= last
}

func rectangular(rows [][]string) bool {
	if len(rows) == 0 || len(rows[0]) == 0 {
		return false
	}
	for _, row := range rows {
		if len(row) != len(rows[0]) {
			return false
		}
	}
	return true
}

// pasteCells replaces just the cells covered by the grid. Work backwards
// so the original row offsets stay valid as the table grows.
func (e *Edit) pasteCells(rows [][]string) {
	t := e.Text()
	at, _ := e.d.span()
	p, col := t.paraAt(at), t.columnAt(at)
	a, z := tableBounds(t, p)
	cols := tableColumns(t, a, z)
	end := col + len(rows[0])
	grow := max(0, end-len(cols))
	cols += strings.Repeat("-", grow)
	line := func(row []string) string {
		var b strings.Builder
		for k, s := range row {
			if k > 0 {
				b.WriteByte('\t')
			}
			b.WriteString(cellText(normalizeNewlines(s)))
		}
		return b.String()
	}
	last := p + len(rows) - 1
	if last > z {
		// Append all new rows in one splice, before the following paragraph.
		st := seqAt(t.seq(), z).style
		st.ID, st.Row, st.Columns, st.CellSpans = "", BodyRow, cols, ""
		prefix, suffix := strings.Repeat("\t", col), strings.Repeat("\t", len(cols)-end)
		extra := make([]Paragraph, last-z)
		for j := range extra {
			s := prefix + line(rows[z+1+j-p]) + suffix
			extra[j] = Paragraph{Style: st, Runs: []Run{{Text: s}}}
		}
		left, right := t.splitParagraphs(z + 1)
		updated := joinParagraphs(joinParagraphs(left, TextOf(extra...)), right)
		e.d.apply(e.step, t.paraStart(z)+seqAt(t.seq(), z).n, 0, updated.Len()-t.Len(), updated)
	}
	first, until := p, min(last, z)
	if grow > 0 {
		first, until = a, z
	}
	for i := until; i >= first; i-- {
		start := t.paraStart(i)
		old := lineOf(t, i)
		count := strings.Count(old, "\t") + 1
		if count < len(cols) {
			pos := start + utf8.RuneCountInString(old)
			padding := strings.Repeat("\t", len(cols)-count)
			e.ReplaceString(pos, pos, padding, Attributes{})
			old += padding
		}
		if i >= p && i <= last {
			from := cellStart(old, col)
			to := cellStart(old, end) - 1
			e.ReplaceString(start+from, start+to, line(rows[i-p]), Attributes{})
		}
		if grow > 0 {
			e.FormatParagraphs(start, start, func(st *ParagraphStyle) { st.Columns = st.rowColumns(cols) })
		}
	}
	updated := e.Text()
	caret := updated.paraStart(last) + cellStart(lineOf(updated, last), end) - 1
	e.Select(caret, caret)
}
