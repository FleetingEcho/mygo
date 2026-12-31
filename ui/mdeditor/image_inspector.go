package mdeditor

import (
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

type imageSelection struct {
	start int
	at    *richtext.Attachment
	rect  ui.Rect
}

type imageResizeState struct {
	start, side, paragraph, offset int
	attachment                     *richtext.Attachment
	base, size                     ui.Point
}

// currentImage is the image the selection is on: one selected, or, while the
// editor has the keyboard, one the caret is next to. A caret nobody put there,
// as at the start of a document just opened, selects nothing.
func currentImage(doc *Document, focused bool) (imageSelection, bool) {
	anchor, caret := doc.Selection()
	if anchor > caret {
		anchor, caret = caret, anchor
	}
	at := -1
	if caret == anchor+1 {
		if doc.Text().AttributesAt(anchor).Attachment != nil {
			at = anchor
		}
	} else if anchor == caret && focused {
		// A caret next to an image selects it as a node without rewriting the
		// user's selection. Prefer the object to its right, then its left.
		if doc.Text().AttributesAt(caret).Attachment != nil {
			at = caret
		} else if caret > 0 && doc.Text().AttributesAt(caret-1).Attachment != nil {
			at = caret - 1
		}
	}
	if at < 0 || doc.Text().AttributesAt(at).Attachment.Kind != richtext.ImageObject {
		return imageSelection{}, false
	}
	rect, ok := doc.AttachmentRect(at)
	return imageSelection{start: at, at: doc.Text().AttributesAt(at).Attachment, rect: rect}, ok
}

// The frame, the handles and the toolbar end where the text does, above and
// below, as the picture; beside it they may stand out of the column.
const inspectorBeside = 600

func buildImageInspector(doc *Document, state *editorState) {
	g := &state.geometry
	text := state.text
	state.imageResize = nil
	current := ui.NewMemo(func() imageSelection {
		g.follow()
		state.follow()
		image, ok := currentImage(doc, text.FocusWithin())
		if state.readOnly || !ok || state.showsPlayer(image.start) || state.dialogOpen() {
			return imageSelection{}
		}
		if h := g.view.Get().Height; state.imageResize == nil && h > 0 &&
			(image.rect.Y+image.rect.H <= 0 || image.rect.Y >= h) {
			return imageSelection{} // scrolled out of sight
		}
		image.rect.X += inspectorBeside
		return image
	})
	ui.Watch(func() *richtext.Attachment { return current.Get().at }, func(at, _ *richtext.Attachment) {
		if state.imageResize != nil && state.imageResize.attachment != at {
			state.finishImagePreview()
		}
	})
	ui.Show(func() bool { return current.Get().at != nil }, func() {
		ui.Box().PassThrough(true).Style(style.Position(style.Absolute), style.Left(-inspectorBeside), style.Right(-inspectorBeside),
			style.Top(0), style.Bottom(0), style.Overflow(style.Clip)).Children(func() {
			rect := func() ui.Rect { return current.Get().rect }
			ui.Box().PassThrough(true).Style(style.Position(style.Absolute),
				style.Left(func() float32 { return rect().X - 2 }), style.Top(func() float32 { return rect().Y - 2 }),
				style.Width(func() float32 { return rect().W + 4 }), style.Height(func() float32 { return rect().H + 4 }),
				style.BorderWidth(2), style.BorderColor(style.Palette.Accent))
			buildImageToolbar(doc, state, current)
			for _, side := range []int{-1, 1} {
				buildImageResizeHandle(doc, state, current, side)
			}
		})
	})
}

func (state *editorState) previewImageSpans(paragraph int, spans []ui.Span) {
	resize := state.imageResize
	if resize == nil || resize.paragraph != paragraph {
		return
	}
	offset := 0
	for i := range spans {
		span := &spans[i]
		if offset == resize.offset && span.Text == string(richtext.ObjectReplacement) {
			span.ObjectWidth, span.ObjectHeight = resize.size.X, resize.size.Y
			return
		}
		offset += utf8.RuneCountInString(span.Text)
	}
}

func (state *editorState) finishImagePreview() {
	state.imageResize = nil
	state.respan()
}

// buildImageToolbar floats the image's buttons above it, no further left than
// the text.
func buildImageToolbar(doc *Document, state *editorState, current *ui.Memo[imageSelection]) {
	m := state.m()
	ui.Row().KeepFocus().Style(style.Position(style.Absolute),
		style.Left(func() float32 { return max(inspectorBeside, current.Get().rect.X) }),
		style.Top(func() float32 { return max(0, current.Get().rect.Y-36) }),
		style.Gap(2), popupLook, style.Padding(3)).Children(func() {
		for _, action := range []struct {
			text, label string
			align       richtext.Alignment
		}{{"⇤", m.AlignImageLeft, richtext.AlignStart}, {"↔", m.AlignImageCenter, richtext.AlignCenter}, {"⇥", m.AlignImageRight, richtext.AlignEnd}} {
			toolButton(action.text, action.label, "").OnClick(func() {
				start := current.Peek().start
				doc.SetSelection(start, start)
				doc.FormatParagraphs(func(p *richtext.ParagraphStyle) { p.Align = action.align })
			})
		}
		toolButton("⤢", m.PreviewImage, m.PreviewImage).Disabled(func() bool { state.loader.version.Get(); return !state.previewable(current.Get().at) }).OnClick(func() { state.openPreview(current.Peek().start) })
		toolButton(m.OriginalSize, m.OriginalSize, "").
			Disabled(func() bool { at := current.Get().at; return at == nil || at.Image == nil && !state.loads(at) }).
			OnClick(func() { resizeImage(doc, current.Peek().start, ui.Point{}) })
		icons := toolbarIcons()
		iconButton(icons.replace, m.ReplaceImage).
			Disabled(func() bool { state.follow(); return state.imagePicker == nil || state.imageLoading }).
			OnClick(func() {
				image := current.Peek()
				if startImageReplacement(state, image.start) {
					state.imageReplaceOriginal = image.at
				}
			})
		iconButton(icons.download, m.DownloadImage).Disabled(state.downloadImage == nil).OnClick(func() {
			if at := current.Peek().at; at != nil {
				at = state.withPicture(at)
				state.downloadImage(Image{Name: at.Name, URL: at.URL, Source: at.Image, Width: at.Width, Height: at.Height, Draw: at.Draw})
			}
		})
		iconButton(icons.trash, m.DeleteImage).OnClick(func() { deleteImage(doc, current.Peek().start) })
	})
}

func buildImageResizeHandle(doc *Document, state *editorState, current *ui.Memo[imageSelection], side int) {
	label := state.m().ResizeImageLeft
	if side > 0 {
		label = state.m().ResizeImageRight
	}
	var from float32
	var pressed bool
	ui.ButtonBase().KeepFocus().Label(label).Style(style.Position(style.Absolute),
		style.Left(func() float32 {
			r := current.Get().rect
			if side > 0 {
				return r.X + r.W - 3
			}
			return r.X - 5
		}),
		style.Top(func() float32 { r := current.Get().rect; return r.Y + r.H/2 - 20 }),
		style.Width(4), style.Height(40), style.Background(style.Palette.Accent), style.Radius(2), style.Cursor(style.CursorResizeEW)).
		OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				from, pressed = ev.Window.X, ev.Button == 0
			case ui.PointerMove:
				if pressed && ev.Window.X != from {
					dragImage(doc, state, current.Peek(), side, (ev.Window.X-from)*float32(side))
				}
			case ui.PointerRelease:
				pressed = false
				if resize := state.imageResize; resize != nil && resize.side == side {
					if resize.size != resize.base {
						resizeImage(doc, resize.start, resize.size)
					}
					state.finishImagePreview()
				}
			case ui.PointerCancel:
				pressed = false
				if state.imageResize != nil {
					state.finishImagePreview()
				}
			}
		})
}

// dragImage previews the size of an image whose handle was dragged delta away
// from its middle since the press.
func dragImage(doc *Document, state *editorState, image imageSelection, side int, delta float32) {
	if state.imageResize == nil {
		start, _ := doc.Text().ParagraphRange(image.start)
		for _, box := range doc.VisibleParagraphs() {
			if box.Start == start {
				base := ui.Point{X: image.rect.W, Y: image.rect.H}
				state.imageResize = &imageResizeState{start: image.start, side: side, paragraph: box.Index,
					offset: image.start - start, attachment: image.at, base: base, size: base}
				break
			}
		}
	}
	resize := state.imageResize
	if resize == nil || resize.side != side {
		return
	}
	maximum := max(1, state.text.Bounds().W-1)
	width := max(min(40, maximum), min(resize.base.X+delta, maximum))
	resize.size = ui.Point{X: width, Y: resize.base.Y * width / resize.base.X}
	state.respan()
}

func resizeImage(doc *Document, at int, size ui.Point) {
	attachment := doc.Text().AttributesAt(at).Attachment
	if attachment == nil {
		return
	}
	cloned := *attachment
	cloned.Width, cloned.Height = size.X, size.Y
	// A size the user gave is the document's, which Markdown writes; the
	// original one is none.
	cloned.Sized, cloned.Zoom, cloned.Percent = size != (ui.Point{}), 0, 0
	if cloned.Width == attachment.Width && cloned.Height == attachment.Height && cloned.Zoom == attachment.Zoom && cloned.Percent == attachment.Percent {
		return
	}
	attrs := doc.Text().AttributesAt(at)
	attrs.Attachment = &cloned
	doc.Edit(func(e *richtext.Edit) {
		e.ReplaceString(at, at+1, string(richtext.ObjectReplacement), attrs)
		e.Select(at, at)
	})
}

func deleteImage(doc *Document, at int) {
	if doc.Text().AttributesAt(at).Attachment == nil {
		return
	}
	doc.Edit(func(e *richtext.Edit) {
		e.ReplaceString(at, at+1, "", richtext.Attributes{})
		e.Select(at, at)
	})
}
