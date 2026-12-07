package ui

// TextScrollAnchor is where the top of a text area's view is in its text:
// the rune the first line in view (between newlines) starts at, and how
// far into that line the view starts, as a fraction of its height. It
// stays with its text as the lines above wrap differently, and carries
// over to another view of the same text. AtEnd is the end of a text
// scrolled all the way down.
type TextScrollAnchor struct {
	Start    int
	Fraction float64
	AtEnd    bool
}

// TextScrollViewport is what a text area showed in its last frame
// (TrackScrollViewport).
type TextScrollViewport struct {
	// Ready is false until the area has shown.
	Ready  bool
	Anchor TextScrollAnchor
	// ScrollVersion counts the times the user scrolled the area, or an
	// edit or a move of the caret scrolled it into view (CaretReveal says
	// the last was the latter, in an area with the focus). SetTextScrollAnchor
	// does not count, so that two views following each other can tell who
	// leads.
	ScrollVersion uint64
	CaretReveal   bool
	// TextVersion is the version of the TextBuffer the area shows, 0 for
	// an area editing a string.
	TextVersion uint64
	// CaretFraction is where the caret's line is in the view, 0 at its top
	// and 1 at its bottom, with CaretVisible while the area has the focus
	// and the line shows.
	CaretFraction float64
	CaretVisible  bool
}

// textViewport is what a text area tracking its scroll keeps, linked only
// into apps that do.
type textViewport struct {
	sig     *Signal[TextScrollViewport]
	version uint64
	reveal  bool
	// target is where SetTextScrollAnchor wants the view, while set.
	target TextScrollAnchor
	set    bool
	// apply scrolls to target, in a view h high.
	apply func(ed *textEdit, h float32)
}

// TrackScrollViewport returns what the text area shows, as it was in the
// window's last frame: it changes after a frame that scrolled it, or
// moved its caret. Two views of a document scroll together by following
// one's viewport with the other's SetTextScrollAnchor:
//
//	left := source.TrackScrollViewport()
//	ui.Watch(left.Get, func(v, _ ui.TextScrollViewport) {
//		preview.SetTextScrollAnchor(v.Anchor)
//	})
func (t *TextAreaElement) TrackScrollViewport() Reader[TextScrollViewport] {
	ed := t.ed
	v := ed.viewport()
	if v.sig != nil {
		return v.sig
	}
	e := ed.e
	v.sig = NewSignal(TextScrollViewport{})
	all, _ := e.viewportTracks.(*viewportTracks)
	if all == nil {
		all = &viewportTracks{}
		e.viewportTracks = all
		e.afterFrame(func() { e.checkScrolls(all) })
	}
	all.list = append(all.list, ed)
	return v.sig
}

// viewportTracks are the window's text areas telling what they scrolled to
// (TrackScrollViewport).
type viewportTracks struct {
	list []*textEdit
}

// checkScrolls tells the text areas tracking their scroll what they show,
// after a frame that changed it.
func (e *engine) checkScrolls(all *viewportTracks) {
	n, live := len(all.list), 0
	for i := range n {
		ed := all.list[i]
		if e.n(ed.id).flags&flagRemoved != 0 || e.x(ed.id).widget != ed {
			continue
		}
		all.list[live] = ed
		live++
		if now := ed.scrollViewport(); now != ed.view.sig.Peek() {
			e.handle(func() { ed.view.sig.Set(now) })
		}
	}
	all.list = compact(all.list, n, live)
}

// SetTextScrollAnchor scrolls the area to anchor as it paints next,
// leaving the selection and the focus where they are. The user scrolling
// the area first, or an edit bringing the caret into view, wins.
func (t *TextAreaElement) SetTextScrollAnchor(anchor TextScrollAnchor) *TextAreaElement {
	ed := t.ed
	v := ed.viewport()
	v.target, v.set = anchor, true
	ed.e.mark(ed.id, dirtyPaint)
	return t
}

func (ed *textEdit) viewport() *textViewport {
	if ed.view == nil {
		ed.view = &textViewport{apply: scrollToAnchor}
	}
	return ed.view
}

// scrollToAnchor scrolls a text area to the anchor asked for, in a view h
// high.
func scrollToAnchor(ed *textEdit, h float32) {
	v := ed.view
	v.set = false
	k := ed.paraOf(max(0, min(v.target.Start, ed.n())))
	ed.layoutOf(k)
	y := ed.paraTop(k) + ed.paras[k].h*float32(min(max(v.target.Fraction, 0), 1))
	if v.target.AtEnd {
		y = ed.height()
	}
	// The heights of what comes into view are measured, which may move
	// the end.
	for range 3 {
		ed.setScroll(max(0, min(y, ed.height()-h)))
		ed.layVisible(h)
		if v.target.AtEnd {
			y = ed.height()
		}
		if ed.scrollY <= max(0, ed.height()-h) && (!v.target.AtEnd || ed.scrollY == max(0, ed.height()-h)) {
			break
		}
	}
}

// userScrolled notes a scroll that was not asked by SetTextScrollAnchor,
// by the caret's reveal for caret.
func (ed *textEdit) userScrolled(caret bool) {
	if v := ed.view; v != nil {
		v.version++
		v.reveal, v.set = caret, false
	}
}

// scrollViewport returns what the area shows now.
func (ed *textEdit) scrollViewport() TextScrollViewport {
	v := ed.view
	if ed.viewH <= 0 || len(ed.paras) == 0 {
		return TextScrollViewport{}
	}
	k := max(0, min(ed.top, len(ed.paras)-1))
	top, height := ed.paraTop(k), ed.paraTop(k+1)-ed.paraTop(k)
	out := TextScrollViewport{
		Ready: true,
		Anchor: TextScrollAnchor{
			Start:    ed.start(k),
			Fraction: float64((ed.scrollY - top) / max(height, 1)),
			AtEnd:    ed.scrollY > 0 && ed.height()-ed.viewH-ed.scrollY < 0.5,
		},
		ScrollVersion: v.version,
		CaretReveal:   v.reveal,
		TextVersion:   ed.bver,
	}
	// A caret far from the view is not looked for: that would lay out its
	// paragraph.
	if p := ed.paraOf(ed.caret); ed.e.focused == ed.id && ed.paras[p].l != nil {
		_, y, h := ed.caretXY(ed.caret)
		if at := y - ed.scrollY; at+h > 0 && at < ed.viewH {
			out.CaretVisible = true
			out.CaretFraction = float64(min(max(at/max(ed.viewH-h, 1), 0), 1))
		}
	}
	return out
}
