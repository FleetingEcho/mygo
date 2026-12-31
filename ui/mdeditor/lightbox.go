package mdeditor

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func (state *editorState) previewable(a *richtext.Attachment) bool {
	if state.loads(a) {
		url, _ := state.schemePicture(a)
		img := state.loader.images[url]
		return img == nil || img.status != imageUnreadable
	}
	return a != nil && a.Kind == richtext.ImageObject && (a.Image != nil || a.Draw != nil)
}

func (state *editorState) openPreview(at int) bool {
	if !state.previewable(state.doc.Text().AttributesAt(at).Attachment) {
		return false
	}
	state.previewAt = at
	state.previewOpen.Set(true)
	return true
}

// Preview uses the host's decoded attachments. No URLs are fetched and
// neither pan nor zoom alters the image size stored in the document.
func buildLightbox(state *editorState) {
	ui.DialogBase(state.previewOpen, func(back, panel ui.Element) {
		m := state.m()
		var images []documentImage
		index := 0
		for _, img := range documentImages(ui.Untrack(state.doc.Text)) {
			if state.previewable(img.attachment) {
				if img.at == state.previewAt {
					index = len(images)
				}
				images = append(images, img)
			}
		}
		if len(images) == 0 {
			state.previewOpen.Set(false)
			return
		}
		active := ui.NewSignal(index)
		scale := ui.NewSignal(float32(1))
		pan := ui.Point{}
		back.Style(style.Background(style.RGB(0, 0, 0).Alpha(0.85)))
		panel.Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(14), style.Gap(8), style.Align(style.Stretch)).Label(m.PreviewImage)
		canvas := ui.Box().Style(style.Grow(1), style.MinHeight(0), style.Overflow(style.Clip), style.Cursor(style.CursorGrab))
		reset := func() { pan = ui.Point{}; scale.Set(1); canvas.Repaint() }
		step := func(delta int) { active.Set((active.Peek() + delta + len(images)) % len(images)); reset() }
		zoom := func(f float32) { scale.Set(min(8, max(1, scale.Peek()*f))); canvas.Repaint() }
		canvas.Draw(func(p *ui.Painter, r ui.Rect) {
			a := state.withPicture(images[active.Peek()].attachment)
			w, h := a.Width, a.Height
			if a.Image != nil {
				w, h = ui.ImageSize(a.Image)
			}
			if w <= 0 || h <= 0 {
				w, h = r.W, r.H
			}
			if r.W <= 0 || r.H <= 0 {
				return
			}
			fit := min(r.W/w, r.H/h) * scale.Peek()
			w, h = w*fit, h*fit
			dx, dy := max(0, (w-r.W)/2), max(0, (h-r.H)/2)
			pan.X, pan.Y = min(dx, max(-dx, pan.X)), min(dy, max(-dy, pan.Y))
			box := ui.Rect{X: r.X + (r.W-w)/2 + pan.X, Y: r.Y + (r.H-h)/2 + pan.Y, W: w, H: h}
			p.Clip(r, 0, func() {
				if a.Draw != nil {
					a.Draw(p, box)
				} else if a.Image != nil {
					p.Image(a.Image, box, ui.Contain)
				}
			})
		})
		ui.Watch(state.loader.version.Get, func(int, int) { canvas.Repaint() })
		var last ui.Point
		dragging := false
		canvas.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Clicks == 2 {
					if scale.Peek() > 1 {
						reset()
					} else {
						zoom(2)
					}
					return
				}
				dragging, last = ev.Button == 0, ev.Window
			case ui.PointerMove:
				if dragging {
					pan.X += ev.Window.X - last.X
					pan.Y += ev.Window.Y - last.Y
					last = ev.Window
					canvas.Repaint()
				}
			case ui.PointerCancel, ui.PointerRelease:
				dragging = false
			}
		}).OnScroll(func(ev ui.ScrollEvent) bool {
			if ev.DY != 0 {
				zoom(1 - min(float32(.25), max(float32(-.25), ev.DY/200)))
			}
			return true
		})
		panel.OnShortcut(0, ui.KeyLeft, func() { step(-1) })
		panel.OnShortcut(0, ui.KeyRight, func() { step(1) })
		ui.Row().Style(style.Align(style.Center), style.Gap(5), style.Padding(6), style.Background(style.Palette.Surface), style.Radius(8)).Children(func() {
			ui.Text(func() string {
				return fmt.Sprintf("%d / %d   %s", active.Get()+1, len(images), images[active.Get()].title(m))
			}).Style(style.Grow(1), style.MinWidth(0), style.SingleLine(true))
			if len(images) > 1 {
				toolButton("‹", m.PreviousImage, m.PreviousImage).OnClick(func() { step(-1) })
				toolButton("›", m.NextImage, m.NextImage).OnClick(func() { step(1) })
			}
			toolButton("−", m.ZoomOut, m.ZoomOut).OnClick(func() { zoom(0.8) })
			toolButton(func() string { return fmt.Sprintf("%.0f%%", scale.Get()*100) }, m.ResetZoom, m.ResetZoom).OnClick(reset)
			toolButton("+", m.ZoomIn, m.ZoomIn).OnClick(func() { zoom(1.25) })
			ui.Button("×").Label(m.ClosePreview).Tooltip(m.ClosePreview).OnClick(func() { state.previewOpen.Set(false) }).AutoFocus()
		})
	})
}
