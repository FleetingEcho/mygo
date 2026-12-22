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

// fontSizes are the sizes of text the toolbar's drop-down offers.
var fontSizes = []float32{minFontSize, 11, 12, 13, 14, 15, 16, 18, 20, 22, 24, 28, maxFontSize}

// fontSizeControl is the toolbar's size of text.
func fontSizeControl(doc *Document, state *editorState) {
	numberSelect(numberChoice{
		label:   state.m().FontSize,
		value:   func() float32 { state.follow(); return state.fontSize(doc) },
		choices: fontSizes,
		name:    func(size float32) string { return fmt.Sprintf("Aa %.0f", size) },
		choose: func(size float32) {
			// The theme's size is followed rather than kept.
			if size == defaultFontSize(state.c) {
				size = 0
			}
			state.setFontSize(doc, size)
			state.focusText()
		},
	})
}
