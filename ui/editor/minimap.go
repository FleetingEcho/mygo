package editor

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/ui"
)

const (
	// minimapRowStep is the height of a line, and minimapContentRows how
	// many lines tall a minimap sized by its content is at most.
	minimapRowStep     = 3
	minimapContentRows = 150
	minimapPadX        = 5
	minimapPadY        = 4
	minimapWidth       = 86
)

// minimap is a mounted Minimap.
type minimap struct {
	c    *ui.Context
	st   *State
	el   ui.Element
	rows []*minimapRow
	// first is the line of the top row: a text of more lines than the
	// minimap has rows scrolls in it as the editor scrolls.
	first int
	// seen is where the editor was as the minimap placed last.
	seen minimapSeen
}

// minimapRow is a row of a minimap: its line, past the last for the blank
// the view scrolls into below the text, and what it paints.
type minimapRow struct {
	el    ui.Element
	line  int
	runs  []minimapRun
	theme *Theme
	lit   bool
}

// minimapSeen is what of the editor's scrolling a minimap lights.
type minimapSeen struct {
	scroll, total float64
	viewH         float32
	version       uint64
	theme         *Theme
}

// Minimap shows st's buffer small beside its editor, a syntax-colored row
// for each line, with the lines in view lit. A text taller than it
// scrolls in it in step with the editor. Clicking a row reveals its line
// and dragging scrolls the editor of st. Give it a width and a height; its
// content follows the editor's theme.
func Minimap(st *State) ui.Element {
	if st == nil {
		return ui.Column()
	}
	c := ui.Current()
	if st.Buffer == nil {
		st.Buffer = NewBuffer("")
	}
	ed := &st.ed
	if ed.c == nil {
		// No editor is mounted yet: the minimap measures as one would.
		ed.view.sys = c.TextSystem()
		ed.uiTheme = ui.Untrack(c.Theme)
		ed.texts = l10n.In(c.Locale())
	}
	st.ensure()
	m := &minimap{c: c, st: st}
	m.el = ui.Box()
	// A press leaves the keyboard where it is, as in the editor.
	m.el.KeepFocus().OnScroll(m.wheel).OnPointer(func(ev ui.PointerEvent) { m.pointer(ev, 0) }).
		OnClick(m.clickBetween)
	m.el.Placer(m)
	ed.minimaps = append(ed.minimaps, m)
	ui.OnCleanup(func() {
		ed.minimaps = slices.DeleteFunc(ed.minimaps, func(o *minimap) bool { return o == m })
		m.rows, m.el = nil, ui.Element{}
	})
	return m.el
}

func (m *minimap) lineCount() int {
	if m.st.Buffer == nil {
		return 0
	}
	return m.st.Buffer.LineCount()
}

// ContentSize is the minimap's own size: a row for each line, up to
// minimapContentRows of them.
func (m *minimap) ContentSize() (float32, float32) {
	return minimapWidth, float32(min(minimapContentRows, m.lineCount())*minimapRowStep + 2*minimapPadY)
}

// Place gives the lines that fit their rows, and has those whose look
// changed paint again.
func (m *minimap) Place(w, h float32) {
	st, ed := m.st, &m.st.ed
	if ed.view.buf != st.Buffer {
		return
	}
	ed.sync()
	ed.view.semantic = st.SemanticTokens
	buffer := st.Buffer
	lineCount := buffer.LineCount()
	fit := max(0, int((h-2*minimapPadY)/minimapRowStep))
	all := minimapLines(ed, lineCount)
	rows := min(fit, all)
	for len(m.rows) > rows {
		m.rows[len(m.rows)-1].el.Remove()
		m.rows = m.rows[:len(m.rows)-1]
	}
	for len(m.rows) < rows {
		m.addRow()
	}
	if rows == 0 {
		return
	}
	m.first = minimapFirst(ed, rows, all)
	if !ed.view.advanceSyntax(min(m.first+rows, lineCount), 250*time.Microsecond) {
		el := m.el
		m.c.Post(func() { el.Relayout() })
	}
	highlighter := ed.view.followHighlighter()
	litFirst, litLast := minimapBand(ed, m.first, rows)
	inner := max(0, w-2*minimapPadX)
	end := buffer.Len()
	if m.first+rows < lineCount {
		end = buffer.Offset(Pos{Line: m.first + rows})
	}
	semantic := tokensBetween(ed.view.semantic, buffer.Offset(Pos{Line: min(m.first, lineCount-1)}), end)
	var scratch []Token
	for i, r := range m.rows {
		line := m.first + i
		var runs []minimapRun
		if line < lineCount {
			s := minimapShown(buffer.Line(line))
			var tokens []Token
			if highlighter != nil {
				tokens, _ = highlighter.Tokens(line, s, scratch[:0])
				scratch = tokens
			}
			runs = minimapRuns(s, tokens, semantic, buffer.Offset(Pos{Line: line}))
		}
		lit := i >= litFirst && i <= litLast
		if r.line != line {
			r.line = line
			r.el.Label(ed.texts.GoToLine() + " " + strconv.Itoa(line+1))
		}
		if r.lit != lit || r.theme != ed.theme || !slices.Equal(r.runs, runs) {
			r.lit, r.theme, r.runs = lit, ed.theme, runs
			r.el.Repaint()
		}
		r.el.Place(minimapPadX, float32(minimapPadY+i*minimapRowStep), inner, minimapRowStep)
	}
	m.seen = m.sees()
}

func (m *minimap) sees() minimapSeen {
	ed := &m.st.ed
	return minimapSeen{ed.scrollY, ed.view.heights.total(), ed.viewH, ed.view.version, ed.theme}
}

// followMinimaps places the minimaps again when what they light moved as
// the editor placed itself.
func (ed *editor) followMinimaps() {
	for _, m := range ed.minimaps {
		if m.seen != m.sees() {
			m.el.Relayout()
		}
	}
}

func (m *minimap) addRow() {
	r := &minimapRow{line: -1}
	m.el.Children(func() {
		r.el = ui.Box().Role(ui.RoleButton)
	})
	r.el.KeepFocus().
		OnPointer(func(ev ui.PointerEvent) { m.pointer(ev, r.line) }).
		OnClick(func() {
			if !m.st.minimapDrag.moved {
				m.goTo(r.line)
			}
		}).
		Draw(func(p *ui.Painter, rect ui.Rect) { m.paintRow(p, rect, r) })
	m.rows = append(m.rows, r)
}

func (m *minimap) paintRow(p *ui.Painter, rect ui.Rect, r *minimapRow) {
	if r.theme == nil {
		return
	}
	if r.lit {
		p.Fill(rect, r.theme.Selection.Alpha(0.35), 0)
	}
	sys := orShared(m.st.ed.view.sys)
	face := text.Style{Family: "monospace", Size: 2}
	x := rect.X
	// A tab is its columns of spaces, not the text system's tab stop.
	tab := strings.Repeat(" ", m.st.ed.tabSize())
	p.Clip(rect, 0, func() {
		for _, run := range r.runs {
			if x >= rect.X+rect.W {
				break
			}
			// What is past the minimap's width is not worth shaping.
			s := strings.ReplaceAll(run.text[:min(len(run.text), 200)], "\t", tab)
			l := sys.Layout(text.Params{Text: s, Style: face, NoWrap: true, KeepSpaces: true})
			p.Text(l, x, rect.Y, r.theme.TokenColor(run.kind))
			x += l.Width
		}
	})
}

// clickBetween takes a click the rows do not, to the line its place
// stands for: those below the last row take the view to the end of the
// text, as VS Code's minimap.
func (m *minimap) clickBetween() {
	st := m.st
	rows := len(m.rows)
	if st.minimapDrag.moved || rows == 0 {
		return
	}
	row := int((st.minimapDrag.downY - m.el.Bounds().Y - minimapPadY) / minimapRowStep)
	if row >= 0 {
		m.goTo(m.first + row)
	}
}

// goTo reveals line, or for a place past the text's end takes the view
// there.
func (m *minimap) goTo(line int) {
	if line >= m.lineCount() {
		m.goToEnd()
		return
	}
	m.st.ScrollTo(line)
	m.el.Relayout()
}

// goToEnd takes the view to the end of the text, its last line at the
// bottom of what it shows.
func (m *minimap) goToEnd() {
	ed := &m.st.ed
	m.st.SetScrollY(max(0, ed.view.heights.total()-float64(ed.viewH)))
	m.el.Relayout()
}

func (m *minimap) pointer(ev ui.PointerEvent, line int) {
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button == 0 {
			m.st.minimapPress(ev.Window.Y, line)
		}
	case ui.PointerMove:
		if m.st.minimapMove(ev.Window.Y, len(m.rows)) {
			m.el.Relayout()
		}
	case ui.PointerRelease, ui.PointerCancel:
		if m.st.minimapRelease() {
			m.el.Relayout()
		}
	}
}

func (m *minimap) wheel(ev ui.ScrollEvent) bool {
	_, dy := ev.Distance()
	m.st.SetScrollY(m.st.ScrollY() + float64(dy))
	m.el.Relayout()
	return true
}

// minimapDragState is a press held on a minimap.
type minimapDragState struct {
	active, moved bool
	downY         float32
	downLine      int
	downScroll    float64
}

func (st *State) minimapPress(y float32, line int) {
	st.minimapDrag = minimapDragState{active: true, downY: y, downLine: line, downScroll: st.ed.scrollY}
}

// minimapMove scrolls as a press on a minimap of rows rows moves to y,
// and reports whether it did. The view follows the drag so that what the
// minimap lights goes where the finger goes, rather than a minimal reveal,
// which does not move for a line the view already shows.
func (st *State) minimapMove(y float32, rows int) bool {
	drag := &st.minimapDrag
	if !drag.active || rows <= 0 {
		return false
	}
	delta := y - drag.downY
	if !drag.moved && math.Abs(float64(delta)) < 2 {
		return false
	}
	drag.moved = true
	ed := &st.ed
	total := max(ed.view.heights.total(), 1)
	lines := ed.view.text.LineCount()
	// A text the minimap holds whole is at its scale. A longer one
	// scrolls under the lit block, which crosses what is left of the
	// rows as the editor goes from its top to its end.
	scale := total / float64(lines*minimapRowStep)
	if all := minimapLines(ed, lines); all > rows {
		end := ed.scrollMax()
		lit := float64(ed.viewH) / (end + float64(ed.viewH)) * float64(all*minimapRowStep)
		scale = end / max(float64(rows*minimapRowStep)-lit, minimapRowStep)
	}
	st.SetScrollY(drag.downScroll + float64(delta)*scale)
	return true
}

func (st *State) minimapRelease() bool {
	active := st.minimapDrag.active
	st.minimapDrag.active = false
	return active
}

// minimapLines is how many rows the whole of a minimap is: the lines of
// the text, and those of the blank the view can scroll to below them.
func minimapLines(ed *editor, lineCount int) int {
	blank := ed.scrollMax() + float64(ed.viewH) - ed.view.heights.total()
	if blank <= 0 || ed.scrollMax() <= 0 {
		return lineCount
	}
	return lineCount + int(math.Ceil(blank/float64(max(ed.view.lineHeight, 1))))
}

// minimapFirst returns the line of the top row of a minimap of rows rows
// out of all: as far down a text longer than it as the editor is scrolled.
func minimapFirst(ed *editor, rows, all int) int {
	end := ed.scrollMax()
	if all <= rows || end <= 0 {
		return 0
	}
	at := min(max(ed.scrollY/end, 0), 1)
	return int(math.Round(at * float64(all-rows)))
}

// minimapBand returns the rows of a minimap of rows rows from line first
// that the editor's view touches.
func minimapBand(ed *editor, first, rows int) (firstRow, lastRow int) {
	bottom := ed.scrollY + float64(ed.viewH)
	total := ed.view.heights.total()
	firstLine := ed.view.heights.lineAt(ed.scrollY)
	lastLine := ed.view.heights.lineAt(max(bottom-1, ed.scrollY))
	if bottom > total {
		lastLine += int(math.Ceil((bottom - total) / float64(max(ed.view.lineHeight, 1))))
	}
	firstRow = min(rows-1, max(0, firstLine-first))
	lastRow = min(rows-1, max(0, lastLine-first))
	return firstRow, lastRow
}

// minimapRun is one part of a Minimap line with the editor's token kind.
// Text keeps spaces and tabs so indentation and the separation between
// tokens remain.
type minimapRun struct {
	text string
	kind TokenKind
}

// minimapShown is the part of a line a minimap has room for. A row is a few
// dozen DIPs of tiny text, and going through all of a long line, as of
// minified JSON, every time would show none of it.
func minimapShown(line string) string {
	const limit = 240
	if len(line) <= limit {
		return line
	}
	end := limit
	for end > 0 && !utf8.RuneStart(line[end]) {
		end--
	}
	return line[:end]
}

// tokensBetween returns the tokens touching bytes from to to, so that each
// line of a minimap looks through those of its rows alone.
func tokensBetween(tokens []SemanticToken, from, to int) []SemanticToken {
	var in []SemanticToken
	for _, t := range tokens {
		if t.End > from && t.Start < to {
			in = append(in, t)
		}
	}
	return in
}

func minimapRuns(line string, tokens []Token, semantic []SemanticToken, lineStart int) []minimapRun {
	boundaries := []int{0, len(line)}
	for _, token := range tokens {
		if token.End > 0 && token.End < len(line) {
			boundaries = append(boundaries, token.End)
		}
	}
	var over []int
	for i, token := range semantic {
		start := max(0, token.Start-lineStart)
		end := min(len(line), token.End-lineStart)
		if start >= end {
			continue
		}
		boundaries = append(boundaries, start, end)
		over = append(over, i)
	}
	slices.Sort(boundaries)
	boundaries = slices.Compact(boundaries)
	runs := make([]minimapRun, 0, len(boundaries))
	for i := 0; i+1 < len(boundaries); i++ {
		start, end := boundaries[i], boundaries[i+1]
		kind := TokenText
		for _, token := range tokens {
			if start < token.End {
				kind = token.Kind
				break
			}
		}
		for _, j := range over {
			if t := semantic[j]; start >= t.Start-lineStart && end <= t.End-lineStart {
				kind = t.Kind
			}
		}
		if len(runs) > 0 && runs[len(runs)-1].kind == kind {
			runs[len(runs)-1].text += line[start:end]
			continue
		}
		runs = append(runs, minimapRun{text: line[start:end], kind: kind})
	}
	return runs
}
