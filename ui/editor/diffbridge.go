package editor

import (
	"github.com/egoist/mygo/ui"
)

// diffBridgeWidth is the width in DIPs of the column a split view leaves
// between its sides when Connectors is set: the bands joining each change
// of the old side to its place on the new one are drawn in it.
const diffBridgeWidth = 36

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
	return h.geometry(a0).rows, h.geometry(a1 - 1).below, true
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
			// A side with no lines of the change is a point, at the top
			// of the lines the other has: the rows are aligned there.
			switch {
			case !okO:
				ot, ob = nt, nt
			case !okN:
				nt, nb = ot, ot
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
			var fill, top, bot ui.Path
			fill.MoveTo(xl, yl0).CubeTo(mid, yl0, mid, yr0, xr, yr0).
				LineTo(xr, yr1).CubeTo(mid, yr1, mid, yl1, xl, yl1).Close()
			top.MoveTo(xl, yl0).CubeTo(mid, yl0, mid, yr0, xr, yr0)
			bot.MoveTo(xl, yl1).CubeTo(mid, yl1, mid, yr1, xr, yr1)
			line, _ := bridgeTints(ed0.theme, col)
			p.FillPath(&fill, line)
			p.StrokePath(&top, 1, col.Alpha(0.85))
			p.StrokePath(&bot, 1, col.Alpha(0.85))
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
