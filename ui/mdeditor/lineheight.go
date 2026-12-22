package mdeditor

import (
	"fmt"
	"math"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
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

// lineHeights are the heights of lines the toolbar's drop-down offers.
var lineHeights = []float32{1, 1.2, 1.4, defaultLineHeight, 1.6, 1.8, 2, 2.2, 2.5, 3}

// lineHeightControl is the toolbar's height of lines.
func lineHeightControl(doc *Document, state *editorState) {
	numberSelect(numberChoice{
		label:   state.m().LineHeight,
		value:   func() float32 { state.follow(); return state.lineHeight(doc) },
		choices: lineHeights,
		name:    func(h float32) string { return fmt.Sprintf("↕ %.1f", h) },
		choose: func(h float32) {
			state.setLineHeight(doc, h)
			state.focusText()
		},
	})
}

// numberChoice is a number of the toolbar chosen from a drop-down.
type numberChoice struct {
	label string
	value func() float32
	// choices are what the drop-down offers, ascending. A value of the
	// app's own that is not one of them is offered beside them.
	choices []float32
	name    func(float32) string
	choose  func(float32)
}

func numberSelect(n numberChoice) {
	toolbarDivider()
	selected := ui.NewSignal(ui.Untrack(func() string { return n.name(n.value()) })).OwnedWrite()
	ui.Watch(func() string { return n.name(n.value()) }, func(now, _ string) { selected.Set(now) })
	offered := func() []float32 {
		values := n.choices
		if v := ui.Untrack(n.value); !slices.Contains(values, v) {
			values = append(slices.Clone(values), v)
			slices.Sort(values)
		}
		return values
	}
	names := func() []string {
		var names []string
		for _, v := range offered() {
			names = append(names, n.name(v))
		}
		return names
	}
	ui.Select(selected, names).Label(n.label).Tooltip(n.label).
		Style(style.MinWidth(0), style.Gap(4), style.Padding(3, 7), style.NoShrink(true)).
		OnChange(func() {
			for _, v := range offered() {
				if n.name(v) == selected.Peek() {
					n.choose(v)
					return
				}
			}
		})
}
