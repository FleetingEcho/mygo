package mdeditor

import (
	"fmt"
	"math"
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

func (s *editorState) setLineHeight(doc *Document, h float32) {
	h = clampLineHeight(h)
	if h == s.lineHeight(doc) {
		return
	}
	s.relayoutText(func() {
		if s.onLineHeight != nil {
			s.optionLineHeight = h
		} else {
			doc.lineHeight = h
		}
	})
	if s.onLineHeight != nil {
		s.onLineHeight(h)
	}
}

// lineHeightControl is the toolbar's height of lines. The number itself
// returns to the default.
func lineHeightControl(doc *Document, state *editorState) {
	m := state.m()
	h := func() float32 { state.follow(); return state.lineHeight(doc) }
	stepper(stepperControl{
		text: func() string { return fmt.Sprintf("↕ %.1f", h()) }, label: m.LineHeight, less: m.DecreaseLineHeight, more: m.IncreaseLineHeight,
		atLeast: func() bool { return h() <= minLineHeight }, atMost: func() bool { return h() >= maxLineHeight },
		step:  func(by int) { state.setLineHeight(doc, state.lineHeight(doc)+float32(by)*lineHeightStep) },
		reset: func() { state.setLineHeight(doc, defaultLineHeight) },
	})
}

// stepperControl is a number of the toolbar between the buttons that step it,
// itself a button that returns it to its default.
type stepperControl struct {
	text              func() string
	label, less, more string
	atLeast, atMost   func() bool
	step              func(by int)
	reset             func()
}

func stepper(s stepperControl) {
	toolbarDivider()
	toolButton("−", s.less, s.less).Disabled(s.atLeast).OnClick(func() { s.step(-1) })
	toolButton(s.text, s.label, s.label).OnClick(s.reset)
	toolButton("+", s.more, s.more).Disabled(s.atMost).OnClick(func() { s.step(1) })
}
