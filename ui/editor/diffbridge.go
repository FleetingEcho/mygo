package editor

import (
	"github.com/egoist/mygo/ui"
)

// diffBridgeWidth is the width in DIPs of the column a split view leaves
// between its sides when Connectors is set: the bands joining each change
// of the old side to its place on the new one are drawn in it.
const diffBridgeWidth = 56

// gapW is the width of what lies between the sides: 1 DIP for the line,
// or the bridge.
func (s *diffSplit) gapW() float32 {
	if s.gap < 1 {
		return 1
	}
	return s.gap
}

// bridgeSpan returns the top and the bottom, in the content, of the lines
// a0 up to a1 of a side, and whether it has any.
func bridgeSpan(h *heights, a0, a1 int) (top, bot float64, ok bool) {
	if a1 <= a0 || a0 < 0 || a0 >= h.n {
		return 0, 0, false
	}
	a1 = min(a1, h.n)
	return h.geometry(a0).rows, h.geometry(a1 - 1).bottom, true
}

// paintBridge paints in r, the column between the sides, a band for each
// change in view from the lines it spans on the old side to those it
// spans on the new: a wedge for lines added or deleted, whose other end
// is a point, blue for lines modified.
func (d *DiffState) paintBridge(p *ui.Painter, r ui.Rect) {
	ed0 := &d.eds[0]
	dc := ed0.theme.diff(isDark(ed0.theme.Background))
	hOld, hNew := &d.eds[0].view.heights, &d.eds[1].view.heights
	origin := float64(r.Y) - ed0.scrollY
	xl, xr := r.X, r.X+r.W
	mid := (xl + xr) / 2
	p.Clip(r, 0, func() {
		for _, h := range d.model.hunks {
			ot, ob, okO := bridgeSpan(hOld, h.A0, h.A1)
			nt, nb, okN := bridgeSpan(hNew, h.B0, h.B1)
			if !okO && !okN {
				continue
			}
			// A side with no lines of the change is a point, at the top of
			// the filler laid out for it: above the line the change is
			// before, or below the last line, as for an empty text.
			switch {
			case !okO:
				ot = fillerTop(hOld, h.A0, spanHeight(hNew, h.B0, h.B1), d.eds[0].view.text.Len() == 0)
				ob = ot
			case !okN:
				nt = fillerTop(hNew, h.B0, spanHeight(hOld, h.A0, h.A1), false)
				nb = nt
			}
			yl0, yl1 := float32(origin+ot), float32(origin+ob)
			yr0, yr1 := float32(origin+nt), float32(origin+nb)
			if max(yl1, yr1) < r.Y || min(yl0, yr0) > r.Y+r.H {
				continue
			}
			// One color for the change, that the lines on both sides are
			// tinted with, so the band reads as one with them.
			col := dc.modified
			switch {
			case !okO:
				col = dc.added
			case !okN:
				col = dc.deleted
			}
			var fill ui.Path
			fill.MoveTo(xl, yl0).CubeTo(mid, yl0, mid, yr0, xr, yr0).
				LineTo(xr, yr1).CubeTo(mid, yr1, mid, yl1, xl, yl1).Close()
			line, _ := bridgeTints(ed0.theme, col)
			p.FillPath(&fill, line)
		}
	})
}

// bridgeTints returns the tints of a changed line's background and gutter
// in color, as the diff's added and deleted lines have theirs.
func bridgeTints(ct *Theme, color ui.Color) (line, gutter ui.Color) {
	l, g := float32(0.12), float32(0.09)
	if isDark(ct.Background) {
		l, g = 0.2, 0.15
	}
	bg := ct.Background
	if bg.A == 0 {
		bg = ui.RGB(255, 255, 255)
	}
	return mixLab(bg, color, l), mixLab(bg, color, g)
}

// fillerTop returns the top of the filler, height high, laid out before
// line of h, or below its last line when there is none or the text is
// empty, whose one line is not a line of it.
func fillerTop(h *heights, line int, height float64, emptyText bool) float64 {
	if h.n == 0 {
		return 0
	}
	if line >= h.n || emptyText {
		return h.geometry(h.n - 1).below
	}
	return h.geometry(line).rows - height
}

// spanHeight returns the height of the lines a0 up to a1 of h with the
// blocks under the last, as annotations: what the other side's filler
// takes to keep the rows aligned.
func spanHeight(h *heights, a0, a1 int) float64 {
	a1 = min(a1, h.n)
	if a0 < 0 || a1 <= a0 {
		return 0
	}
	return h.geometry(a1-1).bottom - h.geometry(a0).rows
}
