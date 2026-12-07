package mdeditor

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/legacy/ui"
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
func (s *editorState) fontSize(c *ui.Context, doc *Document) float32 {
	if s.onFontSize == nil && doc.fontSize > 0 {
		return doc.fontSize
	}
	return clampFontSize(c, s.optionFontSize)
}

// setFontSize chooses size, zero for the default.
func (s *editorState) setFontSize(c *ui.Context, doc *Document, size float32) {
	chosen := clampFontSize(c, size)
	if chosen == s.fontSize(c, doc) {
		return
	}
	switch {
	case s.onFontSize != nil:
		s.onFontSize(chosen)
	case size <= 0:
		doc.fontSize = 0 // follow the theme again
	default:
		doc.fontSize = chosen
	}
	c.Invalidate()
}

// fontSizeControl is the toolbar's size of text. The number itself returns to
// the default.
func fontSizeControl(c *ui.Context, doc *Document, state *editorState) {
	m := state.m()
	size := state.fontSize(c, doc)
	stepper(c, stepperControl{
		text: fmt.Sprintf("Aa %.0f", size), label: m.FontSize, less: m.DecreaseFontSize, more: m.IncreaseFontSize,
		atLeast: size <= minFontSize, atMost: size >= maxFontSize,
		step:  func(by int) { state.setFontSize(c, doc, size+float32(by)) },
		reset: func() { state.setFontSize(c, doc, 0) },
	})
}
