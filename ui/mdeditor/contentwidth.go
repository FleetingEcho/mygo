package mdeditor

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The widths of the text a drag of its edge offers, in percent of the
// room the editor has, and the width the text keeps however narrow a percent
// would make it, in DIPs.
const (
	minContentWidthPercent = 40
	maxContentWidthPercent = 100
	minContentWidth        = 480
)

// clampContentWidth gives p as the editor uses it: zero for the default
// width (Options.Width), else whole and within what a drag offers.
func clampContentWidth(p float32) float32 {
	if p <= 0 {
		return 0
	}
	p = float32(math.Round(float64(p)))
	return min(max(p, minContentWidthPercent), maxContentWidthPercent)
}

// contentWidth is the width of the text in percent of the editor's room, zero
// for the default: Options.ContentWidth, or, when no OnContentWidth keeps it,
// what the user chose by dragging.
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
	if opts.Embedded {
		return style.Of(style.Width(style.Percent(100)), style.MaxWidth(style.Percent(100)))
	}
	if p := s.contentWidth(doc); p > 0 && room <= 0 {
		return style.Of(style.Width(style.Percent(p)), style.MaxWidth(style.Percent(p)))
	}
	width := s.columnWidth(doc, opts, room)
	return style.Of(style.Width(width), style.MaxWidth(width))
}

// contentWidthHandle is how wide the strip is that drags the width of the
// text, contentWidthGap how far from the text it ends, and contentWidthBar how
// tall the line it shows.
const (
	contentWidthHandle = 10
	contentWidthGap    = 12
	contentWidthBar    = 140
)

// textPadding is the padding of the text's column: the block handles are in
// Notion's left one.
func textPadding(opts Options) style.Edges {
	if opts.Embedded {
		return style.Edges{}
	}
	if opts.Preset == Notion {
		return style.Edges{Top: 32, Right: 56, Bottom: 24, Left: 72}
	}
	return style.Edges{Top: 32, Right: 28, Bottom: 32, Left: 28}
}

// buildContentWidthHandle lets the text's width be dragged just left of the
// text, where it is found, in the room that holds it: the column stays in the middle, so
// its width follows twice the pointer. A bar shows where the pointer is near
// that edge, and a double click returns the text to its default width.
func buildContentWidthHandle(doc *Document, state *editorState, opts Options) {
	m := state.m()
	column := func() float32 { return min(state.columnWidth(doc, opts, state.room), state.room) }
	over, dragging := false, false
	var at, from, width float32
	handle := ui.Box().Label(m.ContentWidth).Tooltip(m.ContentWidth)
	handle.Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Width(contentWidthHandle),
		style.Cursor(style.CursorResizeColumn), style.Left(func() float32 {
			state.follow()
			state.geometry.roomWidth.Get()
			text := max(0, (state.room-column())/2) + textPadding(opts).Left
			return max(0, text-contentWidthGap-contentWidthHandle)
		}))
	handle.OnPointerMove(func(_, y float32) {
		at = y
		handle.Repaint()
	})
	handle.OnHover(func(in bool) {
		over = in
		handle.Repaint()
	})
	handle.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			if ev.Clicks == 2 {
				state.setContentWidth(doc, 0)
				return
			}
			dragging, from, width = true, ev.Window.X, column()
		case ui.PointerMove:
			// A press that has not moved leaves the width as it is.
			if dragging && ev.Window.X != from && state.room > 0 {
				w := width + 2*(from-ev.Window.X)
				// The handle itself is in the way of the last of the room.
				if w > state.room-2*contentWidthHandle {
					w = state.room
				}
				state.setContentWidth(doc, max(1, w/state.room*100))
			}
			at = ev.Y
		case ui.PointerRelease, ui.PointerCancel:
			dragging = false
		}
		handle.Repaint()
	})
	handle.Draw(func(p *ui.Painter, r ui.Rect) {
		if !over && !dragging {
			return
		}
		color := p.Theme().TextMuted
		h := min(contentWidthBar, r.H)
		top := r.Y + min(max(at-h/2, 0), r.H-h)
		// A hairline that fades out at both ends.
		clear := color.Alpha(0)
		p.FillGradient(ui.Rect{X: r.X + r.W/2 - 1, Y: top, W: 2, H: h}, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: clear, At: 0}, {Color: color.Alpha(0.7), At: 0.3}, {Color: color.Alpha(0.7), At: 0.7}, {Color: clear, At: 1},
		}}, 1)
	})
}
