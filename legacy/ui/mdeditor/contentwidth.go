package mdeditor

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/legacy/ui"
)

// The widths of the text the status bar's slider offers, in percent of the
// room the editor has, and the width the text keeps however narrow a percent
// would make it, in DIPs.
const (
	minContentWidthPercent = 40
	maxContentWidthPercent = 100
	minContentWidth        = 480
)

// clampContentWidth gives p as the editor uses it: zero for the default
// width (Options.Width), else whole and within what the slider offers.
func clampContentWidth(p float32) float32 {
	if p <= 0 {
		return 0
	}
	p = float32(math.Round(float64(p)))
	return min(max(p, minContentWidthPercent), maxContentWidthPercent)
}

// contentWidth is the width of the text in percent of the editor's room, zero
// for the default: Options.ContentWidth, or, when no OnContentWidth keeps it,
// what the user chose with the slider.
func (s *editorState) contentWidth(doc *Document) float32 {
	if s.onContentWidth == nil && doc.contentWidth > 0 {
		return doc.contentWidth
	}
	return clampContentWidth(s.optionContentWidth)
}

func (s *editorState) setContentWidth(c *ui.Context, doc *Document, p float32) {
	p = clampContentWidth(p)
	if p == s.contentWidth(doc) {
		return
	}
	if s.onContentWidth != nil {
		s.onContentWidth(p)
	} else {
		doc.contentWidth = p
	}
	c.Invalidate()
}

// columnWidth is the width of the text's column, padding included, in room
// DIPs: the default width, or the percent chosen of the room, at least
// minContentWidth. The column shrinks to a narrower room still.
func (s *editorState) columnWidth(doc *Document, opts Options, room float32) float32 {
	p := s.contentWidth(doc)
	if p <= 0 || room <= 0 {
		return opts.width()
	}
	return max(room*p/100, minContentWidth)
}

// shownContentWidth is the percent of the room the column takes, as the slider
// shows it: for the default width too, so that a drag starts from it.
func (s *editorState) shownContentWidth(doc *Document, opts Options, room float32) float32 {
	if p := s.contentWidth(doc); p > 0 || room <= 0 {
		if p <= 0 {
			return maxContentWidthPercent
		}
		return p
	}
	return clampContentWidth(min(opts.width(), room) / room * 100)
}

// contentWidthControl is the status bar's width of the text: a slider in
// percent of the editor's room, and the percent itself, which returns the
// text to its default width.
func contentWidthControl(c *ui.Context, doc *Document, state *editorState, opts Options) {
	m := state.m()
	t := c.Theme()
	shown := state.shownContentWidth(doc, opts, state.room)
	value := float64(shown)
	ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Text(c, "↔").FontSize(12).TextColor(t.TextMuted)
		slider := ui.Slider(c, &value, minContentWidthPercent, maxContentWidthPercent).Step(5).Width(120).
			Label(m.ContentWidth).Tooltip(m.ContentWidth).KeepFocus()
		if slider.Changed() {
			state.setContentWidth(c, doc, float32(value))
		}
		text := fmt.Sprintf("%.0f%%", shown)
		if state.contentWidth(doc) <= 0 {
			text = m.ContentWidthDefault
		}
		if ui.Button(c, text).KeepFocus().Label(m.ResetContentWidth).Tooltip(m.ResetContentWidth).
			Padding(1, 6).FontSize(12).MinWidth(44).Disabled(state.contentWidth(doc) <= 0).Clicked() {
			state.setContentWidth(c, doc, 0)
		}
	})
}
