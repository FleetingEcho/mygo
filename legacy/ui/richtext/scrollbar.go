package richtext

import "github.com/egoist/mygo/legacy/ui"

// Scrollbar builds a vertical scrollbar for the last editor built for doc.
// Give it a height and position it around the editor. Set NoScrollbar on
// that editor to show only this bar. Show controls whether the bar is
// visible when it is idle and the pointer is outside its track.
func Scrollbar(c *ui.Context, doc *Document, show bool) ui.Element {
	if doc == nil {
		panic("richtext: Scrollbar requires a non-nil Document")
	}
	doc.lock()
	v := doc.shownIn.Value()
	doc.mu.Unlock()
	style := (ui.ScrollbarStyle{}).Resolve(c.Theme())
	e := ui.Box(c).Width(style.TrackWidth).KeepFocus().Role(ui.RoleScroll).Label("Document scrollbar")
	state := ui.Local(e, "scrollbar", func() scrollbarDrag { return scrollbarDrag{} })
	return e.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputScroll:
		case ui.InputPointerDown:
			if ev.Button != 0 {
				return false
			}
		case ui.InputPointerMove:
			if !state.held {
				return false
			}
		case ui.InputPointerUp:
			if ev.Button != 0 || !state.held {
				return false
			}
			state.held = false
			return true
		default:
			return false
		}
		if v == nil || v.doc != doc || v.width <= 0 {
			return false
		}
		v.sync()
		v.layout(v.width, v.viewH)
		if ev.Kind == ui.InputScroll {
			return v.scrollTo(v.scroll + float64(ev.DY))
		}
		bar := v.bar()
		bar.Box = ui.Rect{H: state.height}
		bar.Style = style
		if !bar.Scrolls() {
			return false
		}
		if ev.Kind == ui.InputPointerDown {
			top, size := bar.Thumb()
			state.held = true
			if ev.Y >= top && ev.Y < top+size {
				state.grab = ev.Y - top
				return true
			}
			state.grab = size / 2
		}
		v.scrollTo(float64(bar.OffsetAt(ev.Y - state.grab)))
		return true
	}).Draw(func(p *ui.Painter, r ui.Rect) {
		state.height = r.H
		hover := e.Hovered()
		if !show && !hover && !state.held {
			return
		}
		if v != nil && v.doc == doc {
			bar := v.bar()
			bar.Box, bar.Style = r, style
			p.Scrollbar(bar, ui.ScrollbarState{Hovered: hover, Dragging: state.held})
		}
	})
}

type scrollbarDrag struct {
	height, grab float32
	held         bool
}
