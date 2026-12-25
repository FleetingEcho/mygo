package richtext

import (
	"slices"
	"strings"
)

// sourceTable is a table's lines in parts: what stands before the first pipe of
// each line (a quotation's marks, indentation) and the cells as written, with
// their padding. The second row is the delimiter's.
type sourceTable struct {
	prefix []string
	cells  [][]string
}

// keepTableCells is now, the export of an edited table, with the cells, rows and
// delimiters that did not change as old, the source, writes them. was is the
// export of the table before the edit: its rows and columns are old's, and tell
// which of now's are the same. It returns nil unless the three each hold one
// table and nothing but it differs, or when rows and columns both changed in
// number.
func keepTableCells(old, was, now []string) []string {
	oldFrom, oldTo, ok := tableLines(old)
	if !ok {
		return nil
	}
	wasFrom, wasTo, ok := tableLines(was)
	if !ok {
		return nil
	}
	nowFrom, nowTo, ok := tableLines(now)
	if !ok || !slices.Equal(was[:wasFrom], now[:nowFrom]) || !slices.Equal(was[wasTo:], now[nowTo:]) {
		return nil
	}
	o, ok1 := parseSourceTable(old[oldFrom:oldTo])
	w, ok2 := parseSourceTable(was[wasFrom:wasTo])
	n, ok3 := parseSourceTable(now[nowFrom:nowTo])
	if !ok1 || !ok2 || !ok3 || len(o.cells) != len(w.cells) || len(o.cells[0]) != len(w.cells[0]) {
		return nil
	}
	rows, columns := len(n.cells), len(n.cells[0])
	// rowOf and columnOf give the row and column of was that one of now was, or
	// -1 for one that is new.
	var rowOf, columnOf []int
	switch {
	case rows == len(w.cells) && columns == len(w.cells[0]):
		rowOf, columnOf = counting(rows), counting(columns)
		if moved := movedKeys(w.rowKeys(), n.rowKeys()); moved != nil && moved[1] == 1 {
			rowOf = moved // sorted, or a row dragged
		} else if moved := movedKeys(w.columnKeys(), n.columnKeys()); moved != nil {
			columnOf = moved
		}
	case rows == len(w.cells):
		rowOf = counting(rows)
		columnOf = matchKeys(w.columnKeys(), n.columnKeys())
	case columns == len(w.cells[0]):
		columnOf = counting(columns)
		rowOf = matchKeys(w.rowKeys(), n.rowKeys())
		// The delimiter stays second, whichever row heads the table.
		rowOf[1] = 1
	default:
		return nil
	}
	// A delimiter written tight, "|---|", gets its new columns so.
	tight := !slices.ContainsFunc(o.cells[1], func(c string) bool { return strings.TrimSpace(c) != c })
	out := slices.Clone(old[:oldFrom])
	for r := range rows {
		from := rowOf[r]
		prefix := n.prefix[r]
		if from >= 0 {
			prefix = o.prefix[from]
		}
		var line strings.Builder
		line.WriteString(prefix + "|")
		for k := range columns {
			cell := n.cells[r][k]
			if r == 1 && tight {
				cell = strings.TrimSpace(cell)
			}
			if j := columnOf[k]; from >= 0 && j >= 0 && sameCell(w.cells[from][j], n.cells[r][k]) {
				cell = o.cells[from][j]
			}
			line.WriteString(cell + "|")
		}
		out = append(out, line.String())
	}
	return append(out, old[oldTo:]...)
}

// tableLines finds the one run of lines of a table among lines.
func tableLines(lines []string) (from, to int, ok bool) {
	row := func(line string) bool { return strings.HasPrefix(strings.TrimLeft(line, "> \t"), "|") }
	from = slices.IndexFunc(lines, row)
	if from < 0 {
		return 0, 0, false
	}
	for to = from; to < len(lines) && row(lines[to]); to++ {
	}
	return from, to, to-from >= 2 && !slices.ContainsFunc(lines[to:], row)
}

// parseSourceTable parts a table's lines at the pipes that are not escaped. It
// takes rows closed by a pipe, all with as many cells.
func parseSourceTable(lines []string) (t sourceTable, ok bool) {
	for _, line := range lines {
		start := strings.IndexByte(line, '|')
		body := strings.TrimRight(line[start+1:], " \t")
		var cells []string
		last := 0
		for i := 0; i < len(body); i++ {
			switch body[i] {
			case '\\':
				i++
			case '|':
				cells = append(cells, body[last:i])
				last = i + 1
			}
		}
		if len(cells) == 0 || last != len(body) || len(t.cells) > 0 && len(cells) != len(t.cells[0]) {
			return t, false
		}
		t.prefix = append(t.prefix, line[:start])
		t.cells = append(t.cells, cells)
	}
	for _, cell := range t.cells[1] {
		if c := strings.TrimSpace(cell); strings.Trim(c, ":-") != "" || !strings.Contains(c, "-") {
			return t, false
		}
	}
	return t, true
}

// sameCell reports whether a cell is as it was, however padded.
func sameCell(was, now string) bool {
	return strings.TrimSpace(was) == strings.TrimSpace(now)
}

// columnKeys names each column by its cells' text, the delimiter's apart: a
// column keeps its name when its alignment changes.
func (t sourceTable) columnKeys() []string {
	keys := make([]string, len(t.cells[0]))
	for r, row := range t.cells {
		if r == 1 {
			continue
		}
		for k, cell := range row {
			keys[k] += strings.TrimSpace(cell) + "\n"
		}
	}
	return keys
}

func (t sourceTable) rowKeys() []string {
	keys := make([]string, len(t.cells))
	for r, row := range t.cells {
		for _, cell := range row {
			keys[r] += strings.TrimSpace(cell) + "\n"
		}
	}
	return keys
}

// movedKeys gives, for each of now, where it was, when now has the keys of was
// in another order, those of the same key in turn. It returns nil otherwise.
func movedKeys(was, now []string) []int {
	at := map[string][]int{}
	for i, key := range was {
		at[key] = append(at[key], i)
	}
	of := make([]int, len(now))
	for i, key := range now {
		if len(at[key]) == 0 {
			return nil
		}
		of[i], at[key] = at[key][0], at[key][1:]
	}
	return of
}

// matchKeys pairs the items of now with those of was along their longest common
// subsequence: for each of now, the index in was, or -1.
func matchKeys(was, now []string) []int {
	length := make([][]int, len(was)+1)
	for i := range length {
		length[i] = make([]int, len(now)+1)
	}
	for i := len(was) - 1; i >= 0; i-- {
		for j := len(now) - 1; j >= 0; j-- {
			if was[i] == now[j] {
				length[i][j] = length[i+1][j+1] + 1
			} else {
				length[i][j] = max(length[i+1][j], length[i][j+1])
			}
		}
	}
	of := make([]int, len(now))
	for j := range of {
		of[j] = -1
	}
	for i, j := 0, 0; i < len(was) && j < len(now); {
		switch {
		case was[i] == now[j]:
			of[j] = i
			i, j = i+1, j+1
		case length[i+1][j] >= length[i][j+1]:
			i++
		default:
			j++
		}
	}
	return of
}

func counting(n int) []int {
	of := make([]int, n)
	for i := range of {
		of[i] = i
	}
	return of
}
