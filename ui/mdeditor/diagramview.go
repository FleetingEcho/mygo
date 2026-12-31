package mdeditor

import (
	"math"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mermaid"
	"github.com/egoist/mygo/ui/richtext"
)

// A diagram zooms about the pointer, by a pinch or the wheel with ⌘ or Ctrl,
// and moves as it is dragged or scrolled sideways. Its buttons, shown
// while the pointer is on it, put it back in the middle and show the source.

const (
	maxDiagramZoom = 8
	// dragSlop is how far a press moves before it drags rather than clicks.
	dragSlop = 4
	// minDiagramHeight leaves a flat diagram room to zoom in.
	minDiagramHeight = 160
	// diagramHeld is how much of a diagram moved away stays in its box.
	diagramHeld = 48
)

// diagramView is how a diagram is looked at: how much larger than it fits,
// and how far its middle is from the middle of its box.
type diagramView struct{ zoom, x, y float32 }

func (state *editorState) diagramStand(source string, first int) richtext.Stand {
	return richtext.Stand{Key: source, Atomic: true, Element: func(float32) ui.Element {
		if _, err := mermaid.Compile(source, state.fontSize(state.doc)); err != nil {
			return state.diagramError(err, first)
		}
		return state.diagramElement(source, first)
	}}
}

func (state *editorState) diagramElement(source string, first int) ui.Element {
	s := &state.stands
	if s.views == nil {
		s.views = map[string]*diagramView{}
	}
	view := s.views[source]
	if view == nil {
		view = &diagramView{zoom: 1}
		s.views[source] = view
	}
	var canvas ui.Element
	// boxW and boxH are the canvas's size, as last drawn.
	var boxW, boxH float32

	// drawn returns the diagram shown at zoom z.
	drawn := func(width, z float32) *mermaid.Diagram {
		fit, size := state.diagram(source, width)
		if fit == nil || z == 1 {
			return fit
		}
		// A step of half a DIP keeps the cache small as the fingers move.
		d, err := mermaid.Compile(source, float32(math.Round(float64(size*z)*2))/2)
		if err != nil {
			return fit
		}
		return d
	}
	var cached struct {
		d            *mermaid.Diagram
		width, scale float32
		size         float32
	}
	shown := func(width float32) *mermaid.Diagram {
		size := state.fontSize(state.doc)
		if cached.d == nil || cached.width != width || cached.scale != view.zoom || cached.size != size {
			cached.d, cached.width, cached.scale, cached.size = drawn(width, view.zoom), width, view.zoom, size
		}
		return cached.d
	}
	// clamp keeps a part of the diagram in the box, however it moves.
	clamp := func() {
		d := shown(boxW)
		if d == nil {
			view.x, view.y = 0, 0
			return
		}
		w, h := d.Size()
		mx, my := max((w+boxW)/2-diagramHeld, 0), max((h+boxH)/2-diagramHeld, 0)
		view.x, view.y = min(mx, max(-mx, view.x)), min(my, max(-my, view.y))
	}
	// zoomAt scales by f, keeping what is at (x, y) there.
	zoomAt := func(x, y, f float32) {
		d := shown(boxW)
		if d == nil {
			return
		}
		w, h := d.Size()
		// Where the pointer is in the diagram, of its size.
		u := (x - boxW/2 - view.x + w/2) / w
		v := (y - boxH/2 - view.y + h/2) / h
		view.zoom = min(maxDiagramZoom, max(1, view.zoom*f))
		w, h = shown(boxW).Size()
		view.x, view.y = x-boxW/2+w/2-u*w, y-boxH/2+h/2-v*h
		clamp()
		canvas.Repaint()
	}
	reset := func() {
		*view = diagramView{zoom: 1}
		canvas.Repaint()
	}

	box := ui.Box().Style(style.Width(style.Fill))
	box.Children(func() {
		canvas = ui.Box().Style(style.Width(style.Fill), style.Overflow(style.Clip), style.Cursor(style.CursorGrab)).Label("Mermaid")
		// The buttons show while the pointer is on the diagram.
		over := ui.NewSignal(false)
		box.OnHover(over.Set)
		canvas.Measure(func(maxW, maxH float32) (float32, float32) {
			// The box keeps the height the diagram fits in, zoomed or not.
			d, _ := state.diagram(source, maxW)
			if d == nil {
				return maxW, 0
			}
			_, h := d.Size()
			return maxW, max(h+2*diagramPad, minDiagramHeight)
		})
		canvas.Draw(func(p *ui.Painter, r ui.Rect) {
			boxW, boxH = r.W, r.H
			d := shown(r.W)
			if d == nil {
				return
			}
			clamp()
			t := p.Theme()
			w, h := d.Size()
			p.Clip(r, 8, func() {
				// Its color is the document's, not a control's: it does not
				// dim in a window in the background, as the accent does.
				colors := mermaid.ThemeOf(t)
				colors.Border = state.c.Theme().Accent
				// On whole pixels, a drag moves the lines and texts drawn
				// before: between them, each step would draw them anew.
				px := func(v float32) float32 { return float32(math.Round(float64(v*p.Scale()))) / p.Scale() }
				d.Draw(p, px(r.X+(r.W-w)/2+view.x), px(r.Y+(r.H-h)/2+view.y), colors)
			})
			p.Border(r, t.Border, 1, 8)
		})
		var press, last ui.Point
		var pressed, dragged bool
		canvas.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button == 0 {
					pressed, dragged, press, last = true, false, ev.Window, ev.Window
				}
			case ui.PointerMove:
				if !pressed {
					return
				}
				dx, dy := ev.Window.X-press.X, ev.Window.Y-press.Y
				dragged = dragged || dx*dx+dy*dy > dragSlop*dragSlop
				if dragged {
					view.x += ev.Window.X - last.X
					view.y += ev.Window.Y - last.Y
					clamp()
					canvas.Repaint()
				}
				last = ev.Window
			case ui.PointerRelease, ui.PointerCancel:
				pressed = false
			}
		})
		canvas.OnPinch(func(ev ui.Pinch) { zoomAt(ev.X, ev.Y, ev.Scale) })
		// The wheel alone scrolls the document past the diagram, unless it
		// goes sideways.
		canvas.OnScroll(func(ev ui.ScrollEvent) bool {
			if ev.Mods&(ui.Cmd|ui.Ctrl) == 0 {
				if max(ev.DX, -ev.DX) <= max(ev.DY, -ev.DY) {
					return false
				}
				view.x -= ev.DX
				clamp()
				canvas.Repaint()
				return true
			}
			zoomAt(ev.X, ev.Y, 1-min(float32(.25), max(float32(-.25), ev.DY/200)))
			return true
		})
		ui.Row().Style(style.Position(style.Absolute), style.Right(8), style.Top(8), style.Gap(6), style.Align(style.Stretch),
			style.Opacity(func() float32 {
				if over.Get() {
					return 1
				}
				return 0
			})).Children(func() {
			label := state.m().ResetZoom
			iconButton(toolbarIcons().locate, label).OnClick(reset).
				Style(style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Background(style.Palette.Surface), style.Cursor(style.CursorPointer))
			if !state.readOnly {
				diagramButton(state.m().EditDiagram, func() { state.editDiagram(first) })
			}
		})
	})
	return box
}

// diagramError stands where a diagram that cannot be drawn would, saying why,
// with the button back to its source.
func (state *editorState) diagramError(err error, first int) ui.Element {
	box := ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Padding(12), style.Radius(8), style.Align(style.Start),
		style.BorderWidth(1), style.BorderColor(style.Palette.Danger.Alpha(0.6)), style.Background(style.Palette.Danger.Alpha(0.08)),
		style.Cursor(style.CursorDefault))
	box.Children(func() {
		text := strings.TrimPrefix(err.Error(), "mermaid: ")
		ui.Text("⚠ "+text).Label(text).Style(style.Grow(1), style.MinWidth(0), style.FontSize(13), style.TextColor(style.Palette.Danger))
		if !state.readOnly {
			diagramButton(state.m().EditDiagram, func() { state.editDiagram(first) })
		}
	})
	return box
}

// diagramButton is a button labeled label on a diagram or on its source.
func diagramButton(label string, click func()) ui.Element {
	b := ui.ButtonBase().KeepFocus().Label(label).OnClick(click).
		Style(style.Padding(2, 10), style.Radius(6), style.FontSize(12), style.BorderWidth(1), style.Cursor(style.CursorPointer),
			style.BorderColor(style.Palette.Border), style.Background(style.Palette.Surface),
			style.Hover(style.Background(style.Palette.SurfaceHover)))
	b.Children(func() { ui.Text(label) })
	return b
}
