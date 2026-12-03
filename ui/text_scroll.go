package ui

// TextScrollAnchor locates the top of an editor by the rune offset of its
// first visible paragraph and the fraction scrolled through that paragraph.
// AtEnd indicates that the viewport has reached the bottom of a scrollable
// document.
type TextScrollAnchor struct {
	Start    int
	Fraction float64
	AtEnd    bool
}

// TextScrollViewport is the latest layout's scroll anchor. ScrollVersion
// advances on scrolling and caret reveals, independent of linked movements.
type TextScrollViewport struct {
	Anchor        TextScrollAnchor
	ScrollVersion uint64
	TextVersion   uint64
	CaretReveal   bool
	// CaretFraction is the caret line's relative vertical position within
	// the viewport, if the editor has focus and the line is visible.
	CaretFraction float64
	CaretVisible  bool
}

type textAreaScroll struct {
	viewport TextScrollViewport
	ready    bool
	target   TextScrollAnchor
	follow   bool
	apply    func(*area, *editor, float32, float32, float32, bool)
	publish  func(*area, *node, *editor, float32, bool, bool)
}

// TextScrollViewport reads the text area's most recent viewport and asks for
// an updated build when the viewport changes.
func (e *node) TextScrollViewport() (TextScrollViewport, bool) {
	ed := e.st.editor
	if ed == nil || ed.area == nil {
		return TextScrollViewport{}, false
	}
	if ed.area.scrollSync == nil {
		state := &textAreaScroll{}
		state.apply, state.publish = state.applyAnchor, state.publishViewport
		ed.area.scrollSync = state
	}
	state := ed.area.scrollSync
	viewport := state.viewport
	if state.ready && viewport.TextVersion != ed.published.Version() {
		// An edit can move the paragraph holding the viewport before the
		// next layout measures it. Use its rebased start for followers.
		p := min(ed.area.anchor, len(ed.buf.paras)-1)
		viewport.Anchor.Start = ed.buf.start(p)
		viewport.TextVersion = ed.published.Version()
	}
	return viewport, state.ready
}

// SetTextScrollAnchor positions a text area at the next layout, leaving the
// selection and keyboard focus in place.
func (e *node) SetTextScrollAnchor(anchor TextScrollAnchor) *node {
	e.TextScrollViewport()
	if ed := e.st.editor; ed != nil && ed.area != nil {
		state := ed.area.scrollSync
		state.target, state.follow = anchor, true
	}
	return e
}

// applyAnchor and publishViewport are registered when a caller reads a text
// viewport, keeping the linked scrolling code out of ordinary text controls.
func (s *textAreaScroll) applyAnchor(a *area, ed *editor, height, above, below float32, moved bool) {
	if !s.follow {
		return
	}
	s.follow = false
	if moved {
		return
	}
	p := ed.buf.para(s.target.Start)
	a.paraLayout(ed, p)
	y := a.hs.top(p) + (a.hs.top(p+1)-a.hs.top(p))*min(max(s.target.Fraction, 0), 1)
	total := a.hs.top(len(ed.buf.paras))
	if s.target.AtEnd {
		y = total
	}
	a.setScroll(max(0, min(y, total-float64(height))))
	a.place(ed, height, above, below)
}

func (s *textAreaScroll) publishViewport(a *area, e *node, ed *editor, height float32, moved, caretMoved bool) {
	top, bottom := a.hs.top(a.anchor), a.hs.top(a.anchor+1)
	total := a.hs.top(len(ed.buf.paras))
	viewport := TextScrollViewport{
		Anchor: TextScrollAnchor{
			Start:    ed.buf.start(a.anchor),
			Fraction: (a.scroll - top) / max(bottom-top, 1),
			AtEnd:    a.scroll > 0 && total-float64(height)-a.scroll < 0.5,
		},
		ScrollVersion: s.viewport.ScrollVersion,
		TextVersion:   ed.published.Version(),
		CaretReveal:   s.viewport.CaretReveal,
	}
	if moved {
		viewport.ScrollVersion++
		viewport.CaretReveal = caretMoved
	}
	if p := ed.buf.para(ed.caret); e.c.rt.focused == e.id && p >= a.first && p <= a.last {
		_, y, lineHeight := a.caretAt(ed, ed.caret, ed.composeCaret)
		relative := y - a.scroll
		if relative+float64(lineHeight) > 0 && relative < float64(height) {
			viewport.CaretVisible = true
			viewport.CaretFraction = min(max(relative/float64(max(height-lineHeight, 1)), 0), 1)
		}
	}
	if !s.ready || viewport.Anchor != s.viewport.Anchor || viewport.ScrollVersion != s.viewport.ScrollVersion ||
		viewport.TextVersion != s.viewport.TextVersion {
		e.c.rt.askBuild()
	}
	s.viewport, s.ready = viewport, true
}
