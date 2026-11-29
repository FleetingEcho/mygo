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

// unaligned reports whether the sides of the split view are laid out as an
// IDE's diff does, each as high as its own lines, with the bands between
// them: Connectors in a split layout. Its scroll is shared by what the
// sides have in common (syncAnchors), not by the rows, which then are not
// the same height.
func (d *DiffState) unaligned() bool { return d.Connectors && d.Layout == DiffSplit }

// sideSpan returns the top and the bottom, in the content of h, of the
// lines a0 up to a1 of a side with the blocks under the last, as
// annotations, and whether it has any. A side with none has a point, where
// the lines would go: the top of the line after, or the bottom of the last.
func sideSpan(h *heights, a0, a1 int) (top, bot float64, ok bool) {
	if a1 > a0 && a0 >= 0 && a0 < h.n {
		a1 = min(a1, h.n)
		return h.geometry(a0).rows, h.geometry(a1 - 1).bottom, true
	}
	var y float64
	switch {
	case h.n == 0:
	case a0 >= h.n:
		y = h.geometry(h.n - 1).below
	default:
		y = h.geometry(a0).rows
	}
	return y, y, false
}

// syncAnchors returns the places the sides have in common, as pairs of a
// height in the new side's content and the old side's: the start, the top
// and the bottom of each change, and the end. Between them the sides
// scroll together in proportion.
func (d *DiffState) syncAnchors() [][2]float64 {
	hOld, hNew := &d.eds[0].view.heights, &d.eds[1].view.heights
	out := [][2]float64{{0, 0}}
	add := func(n, o float64) {
		if last := out[len(out)-1]; n >= last[0] && o >= last[1] {
			out = append(out, [2]float64{n, o})
		}
	}
	for _, h := range d.model.hunks {
		ot, ob, _ := sideSpan(hOld, h.A0, h.A1)
		nt, nb, _ := sideSpan(hNew, h.B0, h.B1)
		add(nt, ot)
		add(nb, ob)
	}
	add(hNew.total(), hOld.total())
	return out
}

// interpolate maps y, a height of column from of the anchors, to the other
// column to, linearly between the anchors and one to one past the ends.
func interpolate(anch [][2]float64, y float64, from, to int) float64 {
	i := 0
	for i < len(anch) && anch[i][from] < y {
		i++
	}
	switch {
	case i == 0:
		return anch[0][to] + (y - anch[0][from])
	case i == len(anch):
		last := anch[len(anch)-1]
		return last[to] + (y - last[from])
	}
	a, b := anch[i-1], anch[i]
	if b[from] == a[from] {
		return b[to]
	}
	return a[to] + (y-a[from])/(b[from]-a[from])*(b[to]-a[to])
}

// scrollAt returns the scroll of a side (0 old, 1 new) that has the place n
// of the new side's content as its view's reference point, which moves from
// the view's top to its bottom as n goes from the start to the end: the two
// sides start at the top and end at the bottom together, and the place of
// the view that is the same on both is, between, where n is in the sides'
// anchors.
func (d *DiffState) scrollAt(side int, n float64, anch [][2]float64) float64 {
	total := d.eds[1].view.heights.total()
	w := 0.0
	if total > 0 {
		w = max(0, min(n/total, 1))
	}
	if side == 1 {
		return n - float64(d.eds[1].viewH)*w
	}
	return interpolate(anch, n, 0, 1) - float64(d.eds[0].viewH)*w
}

// placeOf is scrollAt's inverse for a side: the place for its scroll y, by
// bisection, as scrollAt does not decrease.
func (d *DiffState) placeOf(side int, y float64, anch [][2]float64) float64 {
	hi := d.eds[1].view.heights.total()
	if d.scrollAt(side, hi, anch) <= y {
		return hi
	}
	lo := 0.0
	for range 40 {
		mid := (lo + hi) / 2
		if d.scrollAt(side, mid, anch) < y {
			lo = mid
		} else {
			hi = mid
		}
	}
	return hi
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
			ot, ob, okO := sideSpan(hOld, h.A0, h.A1)
			nt, nb, okN := sideSpan(hNew, h.B0, h.B1)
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
