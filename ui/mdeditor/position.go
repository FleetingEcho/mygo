package mdeditor

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// Position is where a reader is in a document: the paragraph at the top of
// the view, and the selection. An app keeps it, as JSON, to open the document
// there again (View.SetPosition). It holds in a window of another size, and in
// a document edited meanwhile: each place is found by the start of its
// paragraph's text, and else by its number.
type Position struct {
	Top TextPlace `json:"top"`
	// Fraction is how far through its first paragraph the view starts.
	Fraction float64   `json:"fraction,omitempty"`
	Anchor   TextPlace `json:"anchor"`
	Caret    TextPlace `json:"caret"`
}

// TextPlace is a place in a document: Offset runes into a paragraph, by its
// number from 0 and the start of its text.
type TextPlace struct {
	Paragraph int    `json:"paragraph"`
	Offset    int    `json:"offset,omitempty"`
	Text      string `json:"text,omitempty"`
}

// placeText is how much of a paragraph tells it from others, in runes.
const placeText = 60

func paragraphHead(text richtext.Text, start, end int) string {
	return text.Slice(start, min(end, start+placeText)).String()
}

func placeAt(text richtext.Text, at int) TextPlace {
	start, end := text.ParagraphRange(at)
	index := 0
	for s := range text.Paragraphs() {
		if s >= start {
			break
		}
		index++
	}
	return TextPlace{Paragraph: index, Offset: at - start, Text: paragraphHead(text, start, end)}
}

// find returns where the place is in text, and whether its paragraph still
// starts as it did.
func (p TextPlace) find(text richtext.Text) (at int, same bool) {
	near, distance := -1, 0
	index, clamped := 0, 0
	for start := range text.Paragraphs() {
		if index <= p.Paragraph {
			clamped = start
		}
		_, end := text.ParagraphRange(start)
		if d := max(index-p.Paragraph, p.Paragraph-index); p.Text != "" && (near < 0 || d < distance) && paragraphHead(text, start, end) == p.Text {
			near, distance = start, d
		}
		index++
	}
	start := clamped
	if near >= 0 {
		start = near
	}
	_, end := text.ParagraphRange(start)
	return max(start, min(start+p.Offset, end)), near >= 0 || p.Text == "" && start == end
}

// Position returns where the reader is: false before the editor showed the
// document, and while it shows the source.
func (v View) Position() (Position, bool) {
	s := v.state
	if s == nil {
		return Position{}, false
	}
	if s.goTo != nil {
		return *s.goTo, true // not gone to yet
	}
	if s.mode() != modeText {
		return Position{}, false
	}
	viewport, ok := v.doc.ScrollViewport()
	if !ok {
		return Position{}, false
	}
	text := ui.Untrack(v.doc.Text)
	anchor, caret := v.doc.Selection()
	return Position{Top: placeAt(text, viewport.Anchor.Start), Fraction: viewport.Anchor.Fraction, Anchor: placeAt(text, anchor), Caret: placeAt(text, caret)}, true
}

// SetPosition goes to where a reader was, once the editor was laid out. It
// edits nothing, and leaves the keyboard where it is.
func (v View) SetPosition(p Position) {
	s := v.state
	if s == nil {
		return
	}
	text := ui.Untrack(v.doc.Text)
	anchor, _ := p.Anchor.find(text)
	caret, _ := p.Caret.find(text)
	v.doc.SetSelection(anchor, caret)
	s.goTo = &p
	s.invalidate()
}

// goToPosition scrolls to the position asked for, after a frame that laid the
// text out.
func (state *editorState) goToPosition() {
	p := state.goTo
	if p == nil || state.mode() != modeText {
		return
	}
	if _, ok := state.doc.ScrollViewport(); !ok {
		return
	}
	state.goTo = nil
	at, same := p.Top.find(ui.Untrack(state.doc.Text))
	fraction := p.Fraction
	if !same {
		fraction = 0
	}
	state.doc.SetScrollAnchor(ui.TextScrollAnchor{Start: at, Fraction: fraction})
}
