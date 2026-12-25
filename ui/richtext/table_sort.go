package richtext

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// CanSortTable reports whether SortTable has rows to sort: the caret is in a
// table with two rows below its header, whose cells span no others.
func (d *Document) CanSortTable() bool {
	d.lock()
	defer d.unlock()
	first, last := sortableRows(d.text, d.text.paraAt(d.caret))
	return last > first
}

// sortableRows returns the first and last body rows of the table of paragraph
// p, or a last before the first when it has none that can be sorted.
func sortableRows(t Text, p int) (first, last int) {
	st := seqAt(t.seq(), p).style
	if st.Row == NoRow {
		return 0, -1
	}
	a, z := tableBounds(t, p)
	head := seqAt(t.seq(), a).style
	if head.HTMLTable.merged() {
		// A cell over two rows belongs to both, which sorting would part.
		return 0, -1
	}
	if head.Row == HeaderRow {
		a++
	}
	return a, z
}

// SortTable sorts the rows below the header by the caret's column. Cells that
// are all numbers compare as numbers, whatever their thousands separators,
// signs, percents and currencies; others as text, ignoring case, with the
// numbers in it by their value, so that "item 2" is before "item 10" and dates
// written year first are in order. Empty cells go last either way, and rows
// with equal cells keep their order.
//
// compare orders the text between numbers, as a collator of the reader's
// language does; nil compares code points. The caret stays in its cell. A
// table already in order is not edited.
func (d *Document) SortTable(descending bool, compare func(a, b string) int) {
	d.Edit(func(e *Edit) { e.sortTable(descending, compare) })
}

func (e *Edit) sortTable(descending bool, compare func(a, b string) int) {
	t := e.Text()
	anchor, caret := e.Selection()
	first, last := sortableRows(t, t.paraAt(caret))
	if last <= first {
		return
	}
	column := t.columnAt(caret)
	cells := make([]string, 0, last-first+1)
	for i := first; i <= last; i++ {
		cells = append(cells, t.cellPlainText(i, column))
	}
	order := sortedCells(cells, descending, compare)
	// Rows at either end that stay are left out of the edit.
	lo, hi := 0, len(order)
	for lo < hi && order[lo] == lo {
		lo++
	}
	for hi > lo && order[hi-1] == hi-1 {
		hi--
	}
	if lo == hi {
		return
	}
	head, rest := t.splitParagraphs(first + lo)
	body, tail := rest.splitParagraphs(hi - lo)
	rows := make([]Text, hi-lo)
	for i := range rows {
		rows[i], body = body.splitParagraphs(1)
	}
	sorted := head
	for _, from := range order[lo:hi] {
		sorted = joinParagraphs(sorted, rows[from-lo])
	}
	sorted = joinParagraphs(sorted, tail)
	start := t.paraStart(first + lo)
	end := t.paraStart(first+hi-1) + seqAt(t.seq(), first+hi-1).n
	// moved is where position i of the text before is after.
	moved := func(i int) int {
		p := t.paraAt(i)
		to := p
		if row := p - first; row >= lo && row < hi {
			to = first + slices.Index(order, row)
		}
		return sorted.paraStart(to) + i - t.paraStart(p)
	}
	if t.paraAt(anchor) != t.paraAt(caret) {
		// Rows selected together may be apart now.
		anchor = caret
	}
	anchor, caret = moved(anchor), moved(caret)
	e.d.apply(e.step, start, end-start, end-start, sorted)
	e.Select(anchor, caret)
}

// cellPlainText returns what a cell of row p says, a picture by its name.
func (t Text) cellPlainText(p, column int) string {
	start := t.paraStart(p)
	line := lineOf(t, p)
	if column > strings.Count(line, "\t") {
		return ""
	}
	from := start + cellStart(line, column)
	cell := strings.Split(line, "\t")[column]
	var b strings.Builder
	for _, r := range t.Runs(from, from+utf8.RuneCountInString(cell)) {
		if a := r.Attributes.Attachment; a == nil {
			b.WriteString(r.Text)
		} else if a.Kind == ImageObject {
			b.WriteString(a.Name)
		} else if a.Kind == MathObject || a.Kind == DisplayMathObject {
			b.WriteString(a.Source)
		}
	}
	return strings.TrimSpace(strings.ReplaceAll(b.String(), string(CellLineBreak), " "))
}

// sortedCells returns the indices of cells in order.
func sortedCells(cells []string, descending bool, compare func(a, b string) int) []int {
	keys := numberKeys(cells)
	by := func(i, j int) int { return compareNumbers(keys[i], keys[j]) }
	if keys == nil {
		if compare == nil {
			compare = strings.Compare
		}
		parts := make([][]string, len(cells))
		for i, c := range cells {
			parts[i] = naturalParts(strings.ToLower(c))
		}
		by = func(i, j int) int { return compareNatural(parts[i], parts[j], compare) }
	}
	order := make([]int, len(cells))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(i, j int) int {
		switch {
		case cells[i] == "" || cells[j] == "":
			return cmp.Compare(len(cells[j]), 0) - cmp.Compare(len(cells[i]), 0)
		case descending:
			return by(j, i)
		}
		return by(i, j)
	})
	return order
}

// naturalParts parts s into its runs of digits and what is between them.
func naturalParts(s string) []string {
	var parts []string
	start := 0
	for i := 1; i < len(s); i++ {
		if isDigit(s[i]) != isDigit(s[i-1]) {
			parts = append(parts, s[start:i])
			start = i
		}
	}
	return append(parts, s[start:])
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func compareNatural(a, b []string, compare func(a, b string) int) int {
	for i := range min(len(a), len(b)) {
		x, y := a[i], b[i]
		dx, dy := x != "" && isDigit(x[0]), y != "" && isDigit(y[0])
		c := 0
		switch {
		case dx && dy:
			c = compareDigits(strings.TrimLeft(x, "0"), strings.TrimLeft(y, "0"))
		case dx:
			c = -1
		case dy:
			c = 1
		default:
			c = compare(x, y)
		}
		if c != 0 {
			return c
		}
	}
	return cmp.Compare(len(a), len(b))
}

// compareDigits compares whole numbers without leading zeros, however long.
func compareDigits(a, b string) int {
	return cmp.Or(cmp.Compare(len(a), len(b)), strings.Compare(a, b))
}

// numberKey is a number as its digits, which compare exactly: the whole part
// without leading zeros and the fraction without trailing ones.
type numberKey struct {
	negative        bool
	whole, fraction string
}

func compareNumbers(a, b numberKey) int {
	if a.negative != b.negative {
		if a.negative {
			return -1
		}
		return 1
	}
	c := cmp.Or(compareDigits(a.whole, b.whole), strings.Compare(a.fraction, b.fraction))
	if a.negative {
		return -c
	}
	return c
}

// numberKeys reads the cells as numbers, or returns nil when one that is not
// empty is none. The column decides what a comma is: 3,14 among them makes
// 1,500 one and a half.
func numberKeys(cells []string) []numberKey {
	for _, decimal := range []byte{'.', ','} {
		keys := make([]numberKey, len(cells))
		all, some := true, false
		for i, c := range cells {
			if c == "" {
				continue
			}
			some = true
			if keys[i], all = parseNumber(c, decimal); !all {
				break
			}
		}
		if all && some {
			return keys
		}
	}
	return nil
}

// parseNumber reads s, as "-$1,234.50", "12 %" or "1 234,5 €", with decimal
// before its fraction.
func parseNumber(s string, decimal byte) (k numberKey, ok bool) {
	signed, percent := false, false
	// mark takes what may stand around the digits.
	mark := func(r rune) bool {
		switch {
		case (r == '-' || r == '−' || r == '+') && !signed:
			signed, k.negative = true, r != '+'
			return true
		case unicode.Is(unicode.Sc, r) || unicode.IsSpace(r):
			return true
		}
		return false
	}
	for s != "" {
		r, n := utf8.DecodeRuneInString(s)
		if !mark(r) {
			break
		}
		s = s[n:]
	}
	signed = true // a sign goes before the number
	for s != "" {
		r, n := utf8.DecodeLastRuneInString(s)
		if (r == '%' || r == '％') && !percent {
			percent = true
		} else if !mark(r) {
			break
		}
		s = s[:len(s)-n]
	}
	whole, fraction, _ := strings.Cut(s, string(decimal))
	whole, ok = ungrouped(whole, decimal)
	if !ok || whole == "" && fraction == "" || strings.Trim(fraction, "0123456789") != "" {
		return numberKey{}, false
	}
	if percent {
		whole = "00" + whole
		whole, fraction = whole[:len(whole)-2], whole[len(whole)-2:]+fraction
	}
	k.whole, k.fraction = strings.TrimLeft(whole, "0"), strings.TrimRight(fraction, "0")
	if k.whole == "" && k.fraction == "" {
		k.negative = false
	}
	return k, true
}

// ungrouped returns the digits of a whole number without the separators of
// its thousands, or of India's lakhs.
func ungrouped(s string, decimal byte) (string, bool) {
	if strings.Trim(s, "0123456789") == "" {
		return s, true
	}
	separator := ','
	if decimal == ',' {
		separator = '.'
	}
	for _, r := range s {
		if r == '\'' || r == '’' || unicode.IsSpace(r) {
			separator = r
			break
		}
	}
	groups := strings.Split(s, string(separator))
	for i, g := range groups {
		n := len(g)
		if strings.Trim(g, "0123456789") != "" || n == 0 || n > 3 || i > 0 && n < 2 || i == len(groups)-1 && n != 3 {
			return "", false
		}
	}
	return strings.Join(groups, ""), true
}
