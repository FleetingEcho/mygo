package richtext

import (
	"slices"
	"time"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Where the editor showing a document has its text, for an app that places
// something of its own by it: a menu over the selection, an inspector around
// a picture, a view scrolled along with the editor. All are as the last
// frame laid the text out, and of use on the main thread alone.

// glideTime is how long GlideToParagraph takes.
const glideTime = 360 * time.Millisecond

// GlideToParagraph scrolls the editor showing the document to paragraph i as
// ScrollToParagraph does, moving there over a moment. The wheel or a finger
// takes over, and while the system asks for less motion it goes there at
// once. Before an editor showed the document it does nothing.
func (d *Document) GlideToParagraph(i int, align style.Alignment) {
	ed := d.shown
	if ed == nil {
		return
	}
	// A caret the app has just moved is not jumped to on the way there.
	ed.sync()
	ed.reveal = false
	i = max(0, min(i, ed.text.ParagraphCount()-1))
	ed.list.ScrollTo(i, align, ui.Animation{Duration: glideTime, Ease: ui.EaseInOut})
}

// SelectionRects returns the visible rectangles of the selection in the
// editor showing the document, in DIPs from the top left of its element,
// scrolled. They are the rectangles painting uses, including wrapped lines,
// gaps in bidirectional text, table cells and selected newlines. ok is false
// for a caret, before an editor showed the document, or while no part of the
// selection is in view. Place a bubble menu above their topmost rectangle.
func (d *Document) SelectionRects() (rects []ui.Rect, ok bool) {
	anchor, caret := d.Selection()
	return d.RangeRects(anchor, caret)
}

// RangeRects returns the visible rectangles of the runes from start to end,
// as SelectionRects does, without changing the document's selection.
func (d *Document) RangeRects(start, end int) (rects []ui.Rect, ok bool) {
	ed := d.shown
	if ed == nil {
		return nil, false
	}
	ed.sync()
	start, end = max(0, min(start, ed.text.Len())), max(0, min(end, ed.text.Len()))
	if start > end {
		start, end = end, start
	}
	if start == end {
		return nil, false
	}
	eb := ed.el.Bounds()
	for _, pv := range ed.rows {
		i, found := ed.index(pv.id)
		if !found || !pv.el.Valid() || pv.t == nil && !pv.block {
			continue
		}
		ps := ed.text.paraStart(i)
		pe := ps + seqAt(ed.text.seq(), i).n
		if start > pe || end < ps {
			continue
		}
		b := pv.el.Bounds()
		x, y := b.X-eb.X+pv.left, b.Y-eb.Y+pv.above
		if pv.solid() {
			rects = append(rects, ui.Rect{X: b.X - eb.X, Y: b.Y - eb.Y, W: b.W, H: b.H})
			continue
		}
		for _, r := range pv.t.selection(ed.display(i, max(start, ps)-ps), ed.display(i, min(end, pe)-ps)) {
			rects = append(rects, ui.Rect{X: x + r.X, Y: y + r.Y, W: r.W, H: r.H})
		}
		if end > pe && i < ed.text.ParagraphCount()-1 {
			cx, cy, ch := pv.t.caretAt(text.CaretPosition{Index: ed.displayLen(i, pv), Affinity: text.Upstream})
			rects = append(rects, ui.Rect{X: x + cx, Y: y + cy, W: ed.look.size * 0.35, H: ch})
		}
	}
	rects = slices.DeleteFunc(rects, func(r ui.Rect) bool { return r.Y+r.H <= 0 || r.Y >= eb.H })
	slices.SortFunc(rects, func(a, b ui.Rect) int {
		if a.Y != b.Y {
			return int(a.Y - b.Y)
		}
		return int(a.X - b.X)
	})
	return rects, len(rects) > 0
}

// AttachmentRect returns the box of the attachment at rune at, in DIPs from
// the top left of the editor's element, while it is in view.
func (d *Document) AttachmentRect(at int) (ui.Rect, bool) {
	ed := d.shown
	if ed == nil {
		return ui.Rect{}, false
	}
	ed.sync()
	r := ed.attachmentRect(at)
	return r, r.W > 0 && r.H > 0
}

func (ed *editor) attachmentRect(at int) ui.Rect {
	if at < 0 || at >= ed.text.Len() {
		return ui.Rect{}
	}
	i := ed.text.paraAt(at)
	pv := ed.rows[seqAt(ed.text.seq(), i).id]
	if pv == nil || !pv.el.Valid() || pv.t == nil && !pv.block {
		return ui.Rect{}
	}
	eb, b := ed.el.Bounds(), pv.el.Bounds()
	var out ui.Rect
	local := ed.display(i, at-ed.text.paraStart(i))
	if pv.solid() {
		if ed.text.AttributesAt(at).Attachment != nil {
			out = ui.Rect{X: b.X - eb.X, Y: b.Y - eb.Y, W: b.W, H: b.H}
		}
	} else {
		pv.t.each(func(l *text.Layout, lx, ly float32, r0 int) {
			for li := range l.Lines {
				line := &l.Lines[li]
				for _, g := range line.Glyphs {
					if !g.Object || r0+g.Cluster != local {
						continue
					}
					if rl := pv.runAt(local); rl != nil && rl.attachment != nil {
						out = ui.Rect{X: b.X - eb.X + pv.left + lx + g.X, Y: b.Y - eb.Y + pv.above + ly + line.Baseline - rl.oh, W: rl.ow, H: rl.oh + rl.od}
					}
				}
			}
		})
	}
	if out.Y+out.H <= 0 || out.Y >= eb.H {
		return ui.Rect{}
	}
	return out
}

// ScrollViewport returns the editor's scroll anchor: the paragraph at the top
// of the view and how far through it the view starts. Its ScrollVersion
// advances when a call finds the view moved with the text as it was, other
// than by SetScrollAnchor and RevealTextPosition.
func (d *Document) ScrollViewport() (ui.TextScrollViewport, bool) {
	ed := d.shown
	if ed == nil || ed.width <= 0 {
		return ui.TextScrollViewport{}, false
	}
	ed.sync()
	eb := ed.el.Bounds()
	top := eb.Y + ed.padY/2
	var first *paraView
	var fb ui.Rect
	at := -1
	last := ui.Rect{}
	lastAt := -1
	for _, pv := range ed.rows {
		i, ok := ed.index(pv.id)
		if !ok || !pv.el.Valid() {
			continue
		}
		b := pv.el.Bounds()
		if b.Y+b.H > top+0.5 && (at < 0 || i < at) {
			first, fb, at = pv, b, i
		}
		if i > lastAt {
			last, lastAt = b, i
		}
	}
	if first == nil {
		return ui.TextScrollViewport{}, false
	}
	anchor := ui.TextScrollAnchor{Start: ed.text.paraStart(at), Fraction: float64(max(top-fb.Y, 0) / max(fb.H, 1))}
	anchor.AtEnd = (at > 0 || anchor.Fraction > 0) && lastAt == ed.text.ParagraphCount()-1 && last.Y+last.H <= eb.Y+eb.H-ed.padY/2+0.5
	if v := &ed.viewport; v.seen && v.version == ed.version && v.anchor != anchor {
		v.scrolls++
	}
	ed.viewport.anchor, ed.viewport.version, ed.viewport.seen = anchor, ed.version, true
	return ui.TextScrollViewport{Ready: true, Anchor: anchor, ScrollVersion: ed.viewport.scrolls, TextVersion: ed.version}, true
}

// SetScrollAnchor scrolls the editor to a paragraph and an offset within it
// without changing the selection.
func (d *Document) SetScrollAnchor(anchor ui.TextScrollAnchor) {
	ed := d.shown
	if ed == nil || ed.width <= 0 {
		return
	}
	ed.sync()
	ed.reveal = false
	ed.viewport.seen = false // not a scroll of the user's
	if anchor.AtEnd {
		ed.list.ScrollToEnd()
		return
	}
	i := ed.text.paraAt(max(0, min(anchor.Start, ed.text.Len())))
	pv := ed.view(i, ed.width)
	h := max(ed.el.Bounds().H-ed.padY, 1)
	ed.list.Reveal(i, pv.h*float32(min(max(anchor.Fraction, 0), 1)), h)
}

// RevealTextPosition scrolls the line holding rune at into view without
// moving the selection. When alignment is given and answers true, the line
// goes that far down the view, 0 at its top and 1 at its bottom.
func (d *Document) RevealTextPosition(at int, alignment func() (float64, bool)) {
	ed := d.shown
	if ed == nil || ed.width <= 0 {
		return
	}
	ed.sync()
	ed.reveal = false
	ed.viewport.seen = false // not a scroll of the user's
	at = max(0, min(at, ed.text.Len()))
	i := ed.text.paraAt(at)
	pv := ed.view(i, ed.width)
	y, lh := float32(0), max(pv.h, 1)
	if !pv.solid() {
		_, cy, ch := pv.t.caretAt(text.CaretPosition{Index: ed.display(i, at-ed.text.paraStart(i))})
		y, lh = pv.above+cy, max(ch, 1)
	}
	if alignment != nil {
		if fraction, ok := alignment(); ok {
			h := max(ed.el.Bounds().H-ed.padY, lh)
			ed.list.Reveal(i, y-float32(min(max(fraction, 0), 1))*(h-lh), h)
			return
		}
	}
	ed.list.Reveal(i, y, lh)
}
