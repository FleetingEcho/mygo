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

// lineBottom returns the bottom, in the content of h, of line with the
// annotations under it, but not the filler below.
func lineBottom(h *heights, line int) float64 {
	y := h.geometry(line).below
	_, below := h.blocksOf(line)
	for i := range below {
		if below[i].kind == blockAnnotation {
			y += float64(below[i].height)
		}
	}
	return y
}

// sideSpan returns the top and the bottom, in the content of h, of the
// lines a0 up to a1 of a side with the annotations under the last, and
// whether it has any. A side with none gets the middle of the filler laid
// out for it, which is as high as the other side's lines (fill): a point.
func sideSpan(h *heights, a0, a1 int, fill float64, emptyText bool) (top, bot float64, ok bool) {
	if a1 > a0 && a0 >= 0 && a0 < h.n {
		a1 = min(a1, h.n)
		return h.geometry(a0).rows, lineBottom(h, a1-1), true
	}
	var y float64
	switch {
	case h.n == 0:
	case a0 >= h.n || emptyText:
		y = h.geometry(h.n - 1).below
	default:
		y = h.geometry(a0).rows - fill
	}
	y += fill / 2
	return y, y, false
}

// paintBridge paints in r, the column between the sides, a band for each
// change in view from the lines it spans on the old side to those it
// spans on the new, easing from one height to the other: a wedge for lines
// added or deleted, whose other end is a point, blue for lines modified.
func (d *DiffState) paintBridge(p *ui.Painter, r ui.Rect) {
	ed0, ed1 := &d.eds[0], &d.eds[1]
	dc := ed0.theme.diff(isDark(ed0.theme.Background))
	hOld, hNew := &ed0.view.heights, &ed1.view.heights
	originO, originN := float64(r.Y)-ed0.scrollY, float64(r.Y)-ed1.scrollY
	xl, xr := r.X, r.X+r.W
	p.Clip(r, 0, func() {
		for _, h := range d.model.hunks {
			fillO, fillN := spanOf(hNew, h.B0, h.B1), spanOf(hOld, h.A0, h.A1)
			ot, ob, okO := sideSpan(hOld, h.A0, h.A1, fillO, ed0.view.text.Len() == 0)
			nt, nb, okN := sideSpan(hNew, h.B0, h.B1, fillN, false)
			if !okO && !okN {
				continue
			}
			yl0, yl1 := float32(originO+ot), float32(originO+ob)
			yr0, yr1 := float32(originN+nt), float32(originN+nb)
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
			// The edges ease from one side's height to the other's: a
			// smoothstep, as points, which fill alike where they are flat.
			var fill ui.Path
			const steps = 24
			at := func(i int) float32 { return xl + (xr-xl)*float32(i)/steps }
			ease := func(i int, from, to float32) float32 {
				u := float32(i) / steps
				return from + (to-from)*u*u*(3-2*u)
			}
			fill.MoveTo(xl, yl0)
			for i := 1; i <= steps; i++ {
				fill.LineTo(at(i), ease(i, yl0, yr0))
			}
			for i := steps; i >= 0; i-- {
				fill.LineTo(at(i), ease(i, yl1, yr1))
			}
			fill.Close()
			line, _ := bridgeTints(ed0.theme, col)
			p.FillPath(&fill, line)
		}
	})
}

// spanOf returns the height of the lines a0 up to a1 of h with the
// annotations under the last: what the other side's filler takes to keep
// the rows aligned.
func spanOf(h *heights, a0, a1 int) float64 {
	a1 = min(a1, h.n)
	if a0 < 0 || a1 <= a0 {
		return 0
	}
	return lineBottom(h, a1-1) - h.geometry(a0).rows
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
