package richtext

import (
	"math"
	"time"

	"github.com/egoist/mygo/legacy/ui"
)

const (
	glideTime = 360 * time.Millisecond
	// glidePages is the most view heights a glide travels: it starts a longer
	// way that close to its end, rather than lay out and flash past all the
	// text between.
	glidePages = 2
	glideKey   = "richtext.glide"
)

// gliding is a scroll on its way to a paragraph.
type gliding struct {
	paragraph int
	align     ui.ScrollAlign
	// version and scrollVersion are the text's and the view's as the glide
	// left them: an edit, or a scroll of anyone else's, ends it.
	version, scrollVersion uint64
	// left is how far there is to go as it starts.
	left    float32
	started bool
}

// GlideToParagraph scrolls the editor showing the document to paragraph i as
// ScrollToParagraph does, moving there over a moment. A way longer than two
// of the view's heights starts that close to the paragraph. Scrolling the
// editor, moving its caret into view or editing the text ends the movement
// where it is. When the system asks for less motion, it goes there at once.
//
// Call it on the main thread, as the view builds or in an event's handler.
// Before an editor showed the document, as in the first frame, it does
// nothing.
func (d *Document) GlideToParagraph(i int, align ui.ScrollAlign) {
	if align > ui.ScrollEnd {
		panic("richtext: GlideToParagraph alignments are ui.ScrollNearest, ui.ScrollStart, ui.ScrollCenter or ui.ScrollEnd")
	}
	// A caret the app has just moved is not jumped to on the way there.
	d.lock()
	v := d.shownIn.Value()
	d.mu.Unlock()
	if v != nil && v.doc == d {
		v.sync()
		v.reveal = false
	}
	v = d.laidOut()
	if v == nil || len(v.paras) == 0 {
		return
	}
	i = max(0, min(i, len(v.paras)-1))
	if align == ui.ScrollNearest {
		// Settled now: nearer, the same rule would stop short.
		to := v.paragraphTarget(i, align)
		if to == v.scroll {
			v.gliding = nil
			return
		}
		align = ui.ScrollEnd
		if math.Abs(to-v.paragraphTarget(i, ui.ScrollStart)) < 0.5 {
			align = ui.ScrollStart
		}
	}
	way := v.wayTo(i, align)
	if most := float64(glidePages * v.viewH); math.Abs(way) > most {
		v.scrollTo(v.glideTarget(i, align) - math.Copysign(most, way))
		way = v.wayTo(i, align)
	}
	v.gliding = nil
	if math.Abs(way) >= 0.5 {
		v.gliding = &gliding{paragraph: i, align: align, version: v.version, scrollVersion: v.scrollVersion, left: float32(way)}
	}
	v.services.Invalidate()
}

// glideTarget is where a glide to paragraph i ends, within the text.
func (v *view) glideTarget(i int, align ui.ScrollAlign) float64 {
	to := v.paragraphTarget(i, align)
	return max(0, min(to, v.hs.top(len(v.paras))-float64(v.viewH)))
}

// wayTo is how far a glide to paragraph i has to go. The paragraphs around its
// end are measured first, which moves the offsets of all below them: the view
// is placed again before the two are compared.
func (v *view) wayTo(i int, align ui.ScrollAlign) float64 {
	v.glideTarget(i, align)
	v.layout(v.width, v.viewH)
	return v.glideTarget(i, align) - v.scroll
}

// glide moves a view on its way to a paragraph to where it is at the frame's
// time. The end is found anew each frame, as the paragraphs coming into view
// are measured.
func (v *view) glide(e ui.Element) {
	g := v.gliding
	if g == nil {
		return
	}
	if v.version != g.version || v.scrollVersion != g.scrollVersion || v.width <= 0 || g.paragraph >= len(v.paras) {
		v.gliding = nil
		return
	}
	if !g.started {
		g.started = true
		e.Jump(glideKey, g.left)
	}
	left := e.AnimateTo(glideKey, 0, ui.Animation{Duration: glideTime, Ease: ui.EaseInOut})
	v.layout(v.width, v.viewH)
	if v.gliding != g { // the caret came into view
		return
	}
	if v.scrollTo(v.glideTarget(g.paragraph, g.align) - float64(left)) {
		g.scrollVersion = v.scrollVersion
		v.services.Invalidate()
	}
	if left == 0 && e.Settled(glideKey) {
		v.gliding = nil
	}
}
