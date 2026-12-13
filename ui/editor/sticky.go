package editor

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
)

// The headers of the scopes the view is inside pin to the top of the
// text, over the lines scrolled under them, as VS Code's sticky scroll.

// stickyRows is how many scope headers pin to the top of the view at
// once.
const stickyRows = 5

// scopeHeaders returns the lines heading the scopes around line,
// innermost first: those whose brackets enclose its start, or, in a
// language of IndentScopes, the less indented lines above it.
func (ed *editor) scopeHeaders(line int) []int {
	if l := ed.language(); l != nil && l.IndentScopes {
		return ed.indentHeaders(l, line)
	}
	v := &ed.view
	opens, closes := ed.bracketPairs()
	if opens == "" {
		return nil
	}
	need, ok := v.depths.of(v, line, opens, closes)
	if !ok {
		return nil
	}
	var headers []int
	// A line opens a scope around those after it when its brackets come
	// down to less than the depth looked for and go on deeper.
	for i := line - 1; i >= 0 && need > 0; i-- {
		if low := v.depths.lows[i]; low < need {
			headers = append(headers, i)
			need = low
		}
	}
	return headers
}

// indentHeaderLines bounds how far up the headers of an indented line are
// looked for.
const indentHeaderLines = 10_000

// indentHeaders are the scopeHeaders of indentation: going up from line,
// each line indented less than the last one found. A blank or comment
// line is where the code after it is.
func (ed *editor) indentHeaders(l *Language, line int) []int {
	r := &ed.view.text
	tab := ed.tabSize()
	code := func(s string) (string, bool) {
		t := strings.TrimLeft(s, " \t")
		return t, t != "" && (l.LineComment == "" || !strings.HasPrefix(t, l.LineComment))
	}
	need := 0
	for i := line; i < min(r.LineCount(), line+indentHeaderLines); i++ {
		s := r.Line(i)
		if _, ok := code(s); ok {
			need = indentWidth(s, tab)
			break
		}
	}
	var headers []int
	for i := line - 1; i >= max(0, line-indentHeaderLines) && need > 0; i-- {
		s := r.Line(i)
		t, ok := code(s)
		if !ok {
			continue
		}
		in := indentWidth(s, tab)
		switch {
		case in >= need:
		case t[0] == ')' || t[0] == ']' || t[0] == '}':
			// The end of what a line above opened at this indentation,
			// as a signature over several lines: that line is the header.
			need = in + 1
		default:
			headers = append(headers, i)
			need = in
		}
	}
	return headers
}

// stickyLines returns the lines pinned to the top of the view, the
// outermost first: the header of each scope around the line under the
// band whose own line has scrolled above its place in it.
func (ed *editor) stickyLines() []int {
	if !ed.o.stickyScroll || ed.o.decor != nil || ed.o.fitContent || ed.scrollY <= 0 {
		// A diff's blocks and separators stand on the rows themselves.
		return nil
	}
	v := &ed.view
	lh := float64(v.lineHeight)
	var pinned []int
	for k := 0; k < stickyRows && float64(k+1)*lh < float64(ed.viewH); k++ {
		at := ed.scrollY + float64(k)*lh
		headers := ed.scopeHeaders(v.heights.lineAt(at))
		if len(headers) <= k {
			break
		}
		line := headers[len(headers)-1-k]
		if ed.rowTop(line) >= at || v.heights.isHidden(line) {
			break
		}
		pinned = append(pinned, line)
	}
	return pinned
}

// stickyHeight is how much of the top of the view the pinned headers
// cover.
func (ed *editor) stickyHeight() float32 {
	return float32(len(ed.sticky)) * ed.view.lineHeight
}

// stickyHeaderAt returns the line of the header pinned at y, and its
// place in the band.
func (ed *editor) stickyHeaderAt(y float32) (line, slot int, ok bool) {
	if y < 0 || y >= ed.stickyHeight() {
		return 0, 0, false
	}
	slot = int(y / ed.view.lineHeight)
	return ed.sticky[slot], slot, true
}

// pressSticky scrolls a header pressed to where it is in the band, now
// in the text.
func (ed *editor) pressSticky(y float32) bool {
	line, slot, ok := ed.stickyHeaderAt(y)
	if !ok {
		return false
	}
	ed.setScroll(ed.rowTop(line) - float64(slot)*float64(ed.view.lineHeight))
	ed.sticky = ed.stickyLines()
	return true
}

// followSticky works out the headers pinned as the editor is placed.
func (ed *editor) followSticky() {
	if lines := ed.stickyLines(); !slices.Equal(lines, ed.sticky) {
		ed.sticky = lines
	}
}

// hashSticky adds what the band shows to h.
func (ed *editor) hashSticky(h *hasher) {
	if len(ed.sticky) == 0 {
		return
	}
	v := &ed.view
	cur := v.text.LineOf(ed.primary().head)
	for _, line := range ed.sticky {
		l := v.line(line)
		h.int(line)
		h.str(l.disp)
		for _, t := range l.toks {
			h.int(t.End)
			h.int(int(t.Kind))
		}
		depth, _ := ed.bracketDepth(line)
		h.int(depth)
		h.bool(line == cur)
		ed.hashLineAnnotation(h, line)
	}
}

// paintSticky draws the pinned headers over the top of the view, r the
// editor's box.
func (ed *editor) paintSticky(p *ui.Painter, r ui.Rect) {
	height := ed.stickyHeight()
	if height <= 0 {
		return
	}
	v := &ed.view
	ct := ed.theme
	band := ui.Rect{X: r.X, Y: r.Y, W: r.W, H: height}
	// The headers are a surface over the text: the rows scrolled under
	// them must not show through anywhere, gutter included.
	p.Fill(band, ct.Background, 0)
	p.Clip(band, 0, func() {
		cur := v.text.LineOf(ed.primary().head)
		for i, line := range ed.sticky {
			l := v.line(line)
			if len(l.rows) == 0 {
				continue
			}
			y := r.Y + float32(i)*v.lineHeight
			var cc runColors
			v.colorsOf(l, &cc)
			text := ui.Rect{X: r.X + ed.gutterW, Y: y, W: r.W - ed.gutterW, H: v.lineHeight}
			p.Clip(text, 0, func() {
				v.paintRow(p, l, &l.rows[0], r.X+ed.textX-ed.scrollX, y, text.X, text.X+text.W, &cc, nil)
			})
			// The gutter as the line's, its first row at y.
			g := v.heights.geometry(line)
			g.below = g.rows + float64(v.lineHeight)
			at := r
			at.Y = y - float32(g.rows-ed.scrollY)
			f := frame{activeLines: map[int]bool{line: line == cur}}
			ed.paintGutterLine(p, at, &f, line, g)
		}
	})
	// The lower edge separates the headers from the text, with a short
	// shadow below it.
	p.Fill(ui.Rect{X: r.X, Y: r.Y + height - 1, W: r.W, H: 1}, ct.StickyBorder, 0)
	for i, alpha := range []float32{0.08, 0.04, 0.02} {
		p.Fill(ui.Rect{X: r.X, Y: r.Y + height + float32(i), W: r.W, H: 1}, ct.Text.Alpha(alpha), 0)
	}
}
