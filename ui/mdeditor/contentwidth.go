package mdeditor

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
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

func (s *editorState) setContentWidth(doc *Document, p float32) {
	p = clampContentWidth(p)
	if p == s.contentWidth(doc) {
		return
	}
	if s.onContentWidth != nil {
		s.optionContentWidth = p
		s.onContentWidth(p)
	} else {
		doc.contentWidth = p
	}
	s.invalidate()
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

// columnStyle sizes the text's column. Until the room is measured, which is
// after the first frame of an editor, a chosen percent is left to the layout:
// the default width would show for that frame, then jump to the percent.
func (s *editorState) columnStyle(doc *Document, opts Options, room float32) style.Attr {
	if p := s.contentWidth(doc); p > 0 && room <= 0 {
		return style.Of(style.Width(style.Percent(p)), style.MaxWidth(style.Percent(p)))
	}
	width := s.columnWidth(doc, opts, room)
	return style.Of(style.Width(width), style.MaxWidth(width))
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
func contentWidthControl(doc *Document, state *editorState, opts Options) {
	m := state.m()
	shown := func() float32 {
		state.follow()
		state.geometry.roomWidth.Get()
		return state.shownContentWidth(doc, opts, state.room)
	}
	chosen := func() float32 { state.follow(); return state.contentWidth(doc) }
	value := ui.NewSignal(float64(ui.Untrack(shown))).OwnedWrite()
	ui.Watch(shown, func(p, _ float32) { value.Set(float64(p)) })
	ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
		ui.Text("↔").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		ui.StepSlider(value, minContentWidthPercent, maxContentWidthPercent, 5).
			Style(style.Width(120)).Label(m.ContentWidth).Tooltip(m.ContentWidth).KeepFocus().
			OnChange(func() { state.setContentWidth(doc, float32(value.Peek())) })
		text := func() string {
			if chosen() <= 0 {
				return m.ContentWidthDefault
			}
			return fmt.Sprintf("%.0f%%", shown())
		}
		toolButton(text, m.ResetContentWidth, m.ResetContentWidth).
			Style(style.Padding(1, 6), style.FontSize(12), style.MinWidth(44)).
			Disabled(func() bool { return chosen() <= 0 }).
			OnClick(func() { state.setContentWidth(doc, 0) })
	})
}
