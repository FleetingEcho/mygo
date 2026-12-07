package mdeditor

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
)

// The sizes of text the toolbar offers, in DIPs.
const (
	minFontSize = 10
	maxFontSize = 32
)

// defaultFontSize is the size of the document's text when none is chosen.
func defaultFontSize(c *ui.Context) float32 { return c.Theme().FontSize + 1 }

// clampFontSize gives size as the editor draws it: the default for zero,
// within what the toolbar offers, and whole.
func clampFontSize(c *ui.Context, size float32) float32 {
	if size <= 0 {
		return defaultFontSize(c)
	}
	return min(max(float32(math.Round(float64(size))), minFontSize), maxFontSize)
}

// fontSize is the size of the document's text: Options.FontSize, or, when no
// OnFontSize keeps it, what the user chose in the toolbar.
func (s *editorState) fontSize(doc *Document) float32 {
	if s.onFontSize == nil && doc.fontSize > 0 {
		return doc.fontSize
	}
	return clampFontSize(s.c, s.optionFontSize)
}

// setFontSize chooses size, zero for the default.
func (s *editorState) setFontSize(doc *Document, size float32) {
	chosen := clampFontSize(s.c, size)
	if chosen == s.fontSize(doc) {
		return
	}
	s.relayoutText(func() {
		switch {
		case s.onFontSize != nil:
			s.optionFontSize = chosen
		case size <= 0:
			doc.fontSize = 0 // follow the theme again
		default:
			doc.fontSize = chosen
		}
	})
	if s.onFontSize != nil {
		s.onFontSize(chosen)
	}
}

// fontSizeControl is the toolbar's size of text. The number itself returns to
// the default.
func fontSizeControl(doc *Document, state *editorState) {
	m := state.m()
	size := func() float32 { state.follow(); return state.fontSize(doc) }
	stepper(stepperControl{
		text: func() string { return fmt.Sprintf("Aa %.0f", size()) }, label: m.FontSize, less: m.DecreaseFontSize, more: m.IncreaseFontSize,
		atLeast: func() bool { return size() <= minFontSize }, atMost: func() bool { return size() >= maxFontSize },
		step:  func(by int) { state.setFontSize(doc, state.fontSize(doc)+float32(by)) },
		reset: func() { state.setFontSize(doc, 0) },
	})
}
