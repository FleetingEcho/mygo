package richtext

import (
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/ui"
)

// Stand is what shows in place of a paragraph's text (EditorOptions.Stand):
// the drawing of a diagram for the first paragraph of its source, a player
// for a paragraph that names a video, or nothing at all for the paragraphs
// of a folded section. The text is unchanged: it is copied, saved and undone
// as ever.
type Stand struct {
	// Element makes what shows, as Attachment.Element does: once, as the
	// paragraph comes into view, width the text's width then. The row is as
	// high as the element.
	Element func(width float32) ui.Element
	// Keep keeps the element while the paragraph is out of view, as a video
	// that plays (Attachment.KeepBuilt).
	Keep bool
	// Key is what the Element shows, as the source it is made of: the
	// element is made anew when it changes.
	Key string
	// Height is how tall the drawing is, when there is no Element, and Draw
	// draws it in r. With neither Element nor Height the paragraph is
	// hidden: it takes no room and the caret passes over it.
	Height float32
	Draw   func(p *ui.Painter, r ui.Rect)
	// Press is asked about a press on the drawing, at (x, y) from its top
	// left, before the editor puts the caret there: true takes it.
	Press func(x, y float32) bool
	// Atomic keeps the caret out of a paragraph that shows: it passes over
	// it as over a hidden one, typing does not reach its text, and Backspace
	// or Delete beside it do not join a paragraph to it. Selecting across it
	// still takes its text.
	Atomic bool
}

// hidden reports whether the stand takes no room.
func (s *Stand) hidden() bool { return s.Element == nil && s.Height <= 0 }

// standFor returns what shows in place of paragraph i's text at width, and
// whether anything does. A composition under way shows the text.
func (ed *editor) standFor(i int, width float32) (Stand, bool) {
	if ed.opts.Stand == nil || ed.compose != "" && ed.caretPara() == i {
		return Stand{}, false
	}
	return ed.opts.Stand(i, width)
}

// hidden reports whether the caret passes over paragraph i: a Stand hides it,
// or is Atomic.
func (ed *editor) hidden(i int) bool {
	s, ok := ed.standFor(i, ed.layWidth())
	return ok && (s.hidden() || s.Atomic)
}

// leaveAtomic takes a caret in an Atomic paragraph, as a program or a change
// of the Stand leaves one, out of it before the text takes a key or typing. It
// reports whether there is nowhere to take it.
func (ed *editor) leaveAtomic() (stuck bool) {
	atomic := func() bool {
		s, ok := ed.standFor(ed.caretPara(), ed.layWidth())
		return ok && s.Atomic
	}
	if ed.opts.Stand == nil || ed.anchor != ed.caret || !atomic() {
		return false
	}
	ed.moveTo(ed.caret, text.Downstream, false)
	return atomic()
}

// elementOf returns what makes the element paragraph i, para, shows in place
// of a line of text, and whether it is kept out of view: nil for none.
func (ed *editor) elementOf(i int, para *richPara) (func(float32) ui.Element, bool) {
	if s, ok := ed.standFor(i, ed.layWidth()); ok {
		return s.Element, s.Element != nil && s.Keep
	}
	if at := blockAttachment(para); at != nil {
		return at.Element, at.KeepBuilt
	}
	return nil, false
}

// rowKeyOf returns the row paragraph i, para, has.
func (ed *editor) rowKeyOf(i int, para *richPara) rowKey {
	element, _ := ed.elementOf(i, para)
	k := rowKey{id: para.id, block: element != nil}
	if s, ok := ed.standFor(i, ed.layWidth()); ok && k.block {
		k.stand = s.Key
	}
	return k
}

// visibleFrom returns offset to, or, when its paragraph is hidden, the
// nearest place the caret shows going from from toward it: the start of the
// next paragraph shown, or the end of the one before. When there is none
// that way it goes the other, and stays at to when all are hidden.
func (ed *editor) visibleFrom(from, to int) int {
	if ed.opts.Stand == nil {
		return to
	}
	i := ed.text.paraAt(to)
	if !ed.hidden(i) {
		return to
	}
	n := ed.text.ParagraphCount()
	next := func() (int, bool) {
		for j := i + 1; j < n; j++ {
			if !ed.hidden(j) {
				return ed.text.paraStart(j), true
			}
		}
		return 0, false
	}
	prev := func() (int, bool) {
		for j := i - 1; j >= 0; j-- {
			if !ed.hidden(j) {
				return ed.text.paraStart(j) + seqAt(ed.text.seq(), j).n, true
			}
		}
		return 0, false
	}
	first, second := next, prev
	if to < from {
		first, second = prev, next
	}
	if at, ok := first(); ok {
		return at
	}
	if at, ok := second(); ok {
		return at
	}
	return to
}
