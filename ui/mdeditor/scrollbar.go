package mdeditor

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// buildScrollbar puts the document's scroll bar down the right edge of room.
// The editor's own would run down the right of the text's column, which is
// narrower than the room and in its middle.
func buildScrollbar(doc *Document, state *editorState, room ui.Element) {
	over := ui.NewSignal(false)
	room.OnHover(over.Set)
	held := ui.NewSignal(false)
	// Where on the thumb the pointer holds it.
	var grab float32
	dragging := false
	look := func(t *ui.Theme) ui.ScrollbarStyle { return (ui.ScrollbarStyle{}).Resolve(t) }
	at := func(r ui.Rect, t *ui.Theme) ui.Scrollbar {
		offset, view, content := doc.Rich().ScrollExtent()
		return ui.Scrollbar{Box: r, Offset: offset, View: view, Content: content, Style: look(t)}
	}
	width := look(ui.Untrack(state.c.Theme)).TrackWidth
	bar := ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Right(0),
		style.Width(width), style.Cursor(style.CursorDefault))
	var high float32
	inside := ui.NewSignal(false)
	bar.OnHover(inside.Set)
	bar.OnPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 && ev.Kind == ui.PointerPress {
			return
		}
		sb := at(ui.Rect{W: width, H: high}, ui.Untrack(state.c.Theme))
		start, length := sb.Thumb()
		switch ev.Kind {
		case ui.PointerPress:
			if !sb.Scrolls() {
				return
			}
			switch {
			case ev.Y < start:
				doc.Rich().ScrollBy(-sb.View)
			case ev.Y > start+length:
				doc.Rich().ScrollBy(sb.View)
			default:
				grab, dragging = ev.Y-start, true
				held.Set(true)
			}
		case ui.PointerMove:
			if dragging {
				doc.Rich().ScrollBy(sb.OffsetAt(ev.Y-grab) - sb.Offset)
			}
		case ui.PointerRelease, ui.PointerCancel:
			dragging = false
			held.Set(false)
		}
		bar.Repaint()
	})
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		high = r.H
		if over.Peek() || inside.Peek() || held.Peek() {
			p.Scrollbar(at(r, p.Theme()), ui.ScrollbarState{Dragging: held.Peek(), Hovered: inside.Peek()})
		}
	})
	ui.Effect(func() {
		over.Get()
		inside.Get()
		held.Get()
		state.geometry.boxes.Get()
		bar.Repaint()
	})
}
