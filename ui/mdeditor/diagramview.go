package mdeditor

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mermaid"
	"github.com/egoist/mygo/ui/richtext"
)

// A diagram zooms about the pointer, by a pinch or the wheel with ⌘ or Ctrl,
// and pans as it is dragged once zoomed. A click goes to its source.

const (
	maxDiagramZoom = 8
	// dragSlop is how far a press moves before it drags rather than clicks.
	dragSlop = 4
	// minDiagramHeight leaves a flat diagram room to zoom in.
	minDiagramHeight = 160
)

// diagramView is how a diagram is looked at: how much larger than it fits,
// and how far its middle is from the middle of its box.
type diagramView struct{ zoom, x, y float32 }

func (state *editorState) diagramStand(source string, first int) richtext.Stand {
	return richtext.Stand{Key: source, Element: func(float32) ui.Element {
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
	zoom := ui.NewSignal(view.zoom)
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
	// clamp keeps the diagram's edges from leaving room in the box.
	clamp := func() {
		d := shown(boxW)
		if d == nil || view.zoom <= 1 {
			view.x, view.y = 0, 0
			return
		}
		w, h := d.Size()
		mx, my := max((w-boxW)/2+diagramPad, 0), max((h-boxH)/2+diagramPad, 0)
		view.x, view.y = min(mx, max(-mx, view.x)), min(my, max(-my, view.y))
	}
	changed := func() {
		zoom.Set(view.zoom)
		canvas.Repaint()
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
		changed()
	}
	reset := func() {
		*view = diagramView{zoom: 1}
		changed()
	}

	box := ui.Box().Style(style.Width(style.Fill))
	box.Children(func() {
		canvas = ui.Box().Style(style.Width(style.Fill), style.Overflow(style.Clip)).Label("Mermaid")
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
				d.Draw(p, r.X+(r.W-w)/2+view.x, r.Y+(r.H-h)/2+view.y, mermaid.ThemeOf(t))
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
				if dragged && view.zoom > 1 {
					view.x += ev.Window.X - last.X
					view.y += ev.Window.Y - last.Y
					clamp()
					canvas.Repaint()
				}
				last = ev.Window
			case ui.PointerRelease:
				if pressed && !dragged && first < len(s.starts) {
					state.doc.SetSelection(s.starts[first], s.starts[first])
					state.text.Focus()
				}
				pressed = false
			case ui.PointerCancel:
				pressed = false
			}
		})
		canvas.OnPinch(func(ev ui.Pinch) { zoomAt(ev.X, ev.Y, ev.Scale) })
		// The wheel alone scrolls the document past the diagram.
		canvas.OnScroll(func(ev ui.ScrollEvent) bool {
			if ev.Mods&(ui.Cmd|ui.Ctrl) == 0 {
				return false
			}
			zoomAt(ev.X, ev.Y, 1-min(float32(.25), max(float32(-.25), ev.DY/200)))
			return true
		})
		ui.Show(func() bool { return zoom.Get() > 1 }, func() {
			m := state.m()
			ui.ButtonBase().KeepFocus().Label(m.ResetZoom).Tooltip(m.ResetZoom).OnClick(reset).
				Style(style.Position(style.Absolute), style.Right(8), style.Bottom(8), style.Padding(2, 8), style.Radius(6),
					style.FontSize(12), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Background(style.Palette.Surface),
					style.Hover(style.Background(style.Palette.SurfaceHover))).
				Children(func() {
					ui.Text(func() string { return fmt.Sprintf("%.0f%%", zoom.Get()*100) })
				})
		})
	})
	return box
}
