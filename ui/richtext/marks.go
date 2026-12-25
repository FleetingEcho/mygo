package richtext

import (
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Mark underlines runes of a paragraph with a wave, as spell checkers do
// (EditorOptions.Marks). Start and End count from the paragraph's start.
type Mark struct {
	Start, End int
	// Color is the wave's, the theme's Danger when unset.
	Color style.Color
}

// RuneAt returns the rune drawn at p, in DIPs from the top left of the
// editor's element, scrolled, as RangeRects has it: a link or an attachment
// under the pointer is its attributes'. ok is false beside the text, on what
// stands for a paragraph, and before an editor showed the document.
func (d *Document) RuneAt(p ui.Point) (at int, ok bool) {
	ed := d.shown
	if ed == nil {
		return 0, false
	}
	ed.sync()
	eb := ed.el.LayoutBounds()
	p = ui.Point{X: p.X + eb.X, Y: p.Y + eb.Y}
	if !eb.Contains(p) {
		return 0, false
	}
	pv, i, b, ok := ed.rowAt(p)
	if !ok || pv.solid() {
		return 0, false
	}
	x, y := p.X-b.X-pv.left, p.Y-b.Y-pv.above
	near := pv.t.positionAt(x, y).Index
	// The place nearest the pointer is an edge of the rune under it. With
	// ligatures and combining marks it can be a few runes from it.
	cl, cn := ed.composing(i)
	for _, r := range []int{near, near - 1, near - 2, near + 1} {
		if r < 0 || r >= ed.displayLen(i, pv) || cl >= 0 && r >= cl && r < cl+cn {
			continue
		}
		for _, s := range pv.t.selection(r, r+1) {
			if x >= s.X && x < s.X+s.W && y >= s.Y && y < s.Y+s.H {
				return ed.text.paraStart(i) + ed.undisplay(i, r), true
			}
		}
	}
	return 0, false
}

// LinkRange returns the runes around rune i, within its paragraph, that link
// to the same URL as it does, or i, i when it links nowhere.
func (t Text) LinkRange(i int) (start, end int) { return t.linkRange(i) }

// marksOf returns the marks of paragraph i, in the runes it shows.
func (ed *editor) marksOf(i int) []Mark {
	if ed.opts.Marks == nil {
		return nil
	}
	start := ed.text.paraStart(i)
	n := seqAt(ed.text.seq(), i).n
	var marks []Mark
	for _, m := range ui.Untrack(func() []Mark { return ed.opts.Marks(start, start+n) }) {
		m.Start, m.End = max(m.Start, 0), min(m.End, n)
		if m.Start >= m.End {
			continue
		}
		m.Start, m.End = ed.display(i, m.Start), ed.display(i, m.End)
		marks = append(marks, m)
	}
	return marks
}

// paintMarks draws the marks of the part of a paragraph that l shows, from
// the rune r0, at (x, y): a wave under each, below the baseline.
func paintMarks(p *ui.Painter, marks []Mark, l *text.Layout, x, y float32, r0 int) {
	const step, height = 2, 1 // a quarter of a wave is a step across
	size := l.Params.Style.FontSize()
	for _, m := range marks {
		a, b := max(m.Start-r0, 0), min(m.End-r0, len(l.Runes))
		if a >= b {
			continue
		}
		c := m.Color
		if !c.IsSet() {
			c = style.Palette.Danger
		}
		for li := range l.Lines {
			line := &l.Lines[li]
			from, to := max(a, line.Start), min(b, line.End)
			if from >= to {
				continue
			}
			middle := y + line.Baseline + max(2, size*0.16)
			for _, r := range l.Selection(from, to) {
				if r.Y+r.H <= line.Y || r.Y >= line.Y+line.Height || r.W <= 0 {
					continue
				}
				points := make([][2]float32, 0, int(r.W/step)+2)
				down := float32(height)
				for at := float32(0); at < r.W; at += step {
					points = append(points, [2]float32{x + r.X + at, middle + down})
					down = -down
				}
				points = append(points, [2]float32{x + r.X + r.W, middle})
				p.StrokePolyline(points, 1, c)
			}
		}
	}
}
