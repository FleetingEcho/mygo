package mdeditor

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/legacy/ui"
)

// The heights of lines the toolbar offers, in ems, a step apart.
const (
	defaultLineHeight = 1.5
	minLineHeight     = 1
	maxLineHeight     = 3
	lineHeightStep    = 0.1
)

// clampLineHeight gives h as the editor draws it: the default for zero,
// within what the toolbar offers, and to its step.
func clampLineHeight(h float32) float32 {
	if h <= 0 {
		return defaultLineHeight
	}
	h = float32(math.Round(float64(h)*10) / 10)
	return min(max(h, minLineHeight), maxLineHeight)
}

// lineHeight is the height of the document's lines: Options.LineHeight, or,
// when no OnLineHeight keeps it, what the user chose in the toolbar.
func (s *editorState) lineHeight(doc *Document) float32 {
	if s.onLineHeight == nil && doc.lineHeight > 0 {
		return doc.lineHeight
	}
	return clampLineHeight(s.optionLineHeight)
}

func (s *editorState) setLineHeight(c *ui.Context, doc *Document, h float32) {
	h = clampLineHeight(h)
	if h == s.lineHeight(doc) {
		return
	}
	if s.onLineHeight != nil {
		s.onLineHeight(h)
	} else {
		doc.lineHeight = h
	}
	c.Invalidate()
}

// lineHeightControl is the toolbar's height of lines. The number itself
// returns to the default.
func lineHeightControl(c *ui.Context, doc *Document, state *editorState) {
	m := state.m()
	h := state.lineHeight(doc)
	stepper(c, stepperControl{
		text: fmt.Sprintf("↕ %.1f", h), label: m.LineHeight, less: m.DecreaseLineHeight, more: m.IncreaseLineHeight,
		atLeast: h <= minLineHeight, atMost: h >= maxLineHeight,
		step:  func(by int) { state.setLineHeight(c, doc, h+float32(by)*lineHeightStep) },
		reset: func() { state.setLineHeight(c, doc, defaultLineHeight) },
	})
}

// stepperControl is a number of the toolbar between the buttons that step it,
// itself a button that returns it to its default.
type stepperControl struct {
	text, label, less, more string
	atLeast, atMost         bool
	step                    func(by int)
	reset                   func()
}

func stepper(c *ui.Context, s stepperControl) {
	button := func(text, label string, disabled bool) bool {
		return ui.Button(c, text).KeepFocus().Label(label).Tooltip(label).Padding(3, 7).MinWidth(28).Disabled(disabled).Clicked()
	}
	ui.Box(c).Width(1).Height(20).Background(c.Theme().Border)
	if button("−", s.less, s.atLeast) {
		s.step(-1)
	}
	if button(s.text, s.label, false) {
		s.reset()
	}
	if button("+", s.more, s.atMost) {
		s.step(1)
	}
}
