package mdeditor

import (
	"unicode/utf8"

	"github.com/egoist/mygo/legacy/ui"
	"github.com/egoist/mygo/legacy/ui/richtext"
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
	delta                          float32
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

func buildImageInspector(c *ui.Context, doc *Document, state *editorState, text ui.Element) {
	image, ok := currentImage(doc, text.FocusWithin())
	if state.readOnly || !ok || state.imageResize != nil && state.imageResize.attachment != image.at {
		if state.imageResize != nil {
			state.finishImagePreview()
			state.services.Invalidate()
		}
		return
	}
	if bounds := text.Bounds(); state.imageResize == nil && bounds.H > 0 &&
		(image.rect.Y+image.rect.H <= 0 || image.rect.Y >= bounds.H) {
		return // scrolled out of sight
	}
	// The frame, the handles and the toolbar end where the text does, above
	// and below, as the picture; beside it they may stand out of the column.
	const beside = 600
	image.rect.X += beside
	ui.Box(c).Absolute().Left(-beside).Right(-beside).Top(0).Bottom(0).Clip().PassThrough().Children(func() {
		rect := image.rect
		ui.Box(c).Absolute().Left(rect.X-2).Top(rect.Y-2).Width(rect.W+4).Height(rect.H+4).
			Border(2, c.Theme().Accent).PassThrough()
		buildImageToolbar(c, doc, state, image, beside)
		for _, side := range []int{-1, 1} {
			buildImageResizeHandle(c, doc, state, text, image, side)
		}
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
	state.imageLayoutVersion++
}

// buildImageToolbar floats the image's buttons above it, no further left than
// edge, the text's.
func buildImageToolbar(c *ui.Context, doc *Document, state *editorState, image imageSelection, edge float32) {
	top := max(0, image.rect.Y-36)
	left := max(edge, image.rect.X)
	ui.Row(c).Absolute().Left(left).Top(top).Gap(2).Padding(3).Background(c.Theme().Surface).
		Border(1, c.Theme().Border).Radius(c.Theme().Radius).Children(func() {
		for _, action := range []struct {
			text, label string
			align       ui.Align
		}{{"⇤", state.m().AlignImageLeft, ui.Start}, {"↔", state.m().AlignImageCenter, ui.Center}, {"⇥", state.m().AlignImageRight, ui.End}} {
			action := action
			if ui.Button(c, action.text).KeepFocus().Label(action.label).Clicked() {
				doc.SetSelection(image.start, image.start)
				doc.FormatParagraphs(func(p *richtext.ParagraphStyle) { p.Align = action.align })
			}
		}
		if ui.Button(c, state.m().OriginalSize).KeepFocus().Disabled(image.at.Image == nil).Clicked() {
			resizeImage(doc, image.start, ui.Point{})
		}
		icons := toolbarIcons()
		if iconButton(c, icons.replace, state.m().ReplaceImage, state.imagePicker == nil || state.imageLoading).Clicked() {
			if startImageReplacement(state, image.start) {
				state.imageReplaceOriginal = image.at
			}
		}
		if iconButton(c, icons.download, state.m().DownloadImage, state.downloadImage == nil).Clicked() {
			state.downloadImage(Image{Name: image.at.Name, URL: image.at.URL, Source: image.at.Image,
				Width: image.at.Width, Height: image.at.Height, Draw: image.at.Draw})
		}
		if iconButton(c, icons.trash, state.m().DeleteImage, false).Clicked() {
			deleteImage(doc, image.start)
		}
	})
}

func buildImageResizeHandle(c *ui.Context, doc *Document, state *editorState, text ui.Element, image imageSelection, side int) {
	rect := image.rect
	x := rect.X - 5
	if side > 0 {
		x = rect.X + rect.W - 3
	}
	label := state.m().ResizeImageLeft
	if side > 0 {
		label = state.m().ResizeImageRight
	}
	handle := ui.ButtonBase(c).Absolute().Left(x).Top(rect.Y+rect.H/2-20).Size(4, 40).
		KeepFocus().Background(c.Theme().Accent).Radius(2).Cursor(ui.CursorResizeEW).Label(label)
	dx, _, held := handle.Dragged()
	if held && dx != 0 && state.imageResize == nil {
		start, _ := doc.Text().ParagraphRange(image.start)
		for _, box := range doc.VisibleParagraphs() {
			if box.Start == start {
				base := ui.Point{X: rect.W, Y: rect.H}
				state.imageResize = &imageResizeState{start: image.start, side: side, paragraph: box.Index,
					offset: image.start - start, attachment: image.at, base: base, size: base}
				break
			}
		}
	}
	resize := state.imageResize
	if resize == nil || resize.start != image.start || resize.side != side {
		return
	}
	if handle.PressCanceled() {
		state.finishImagePreview()
		return
	}
	if held && dx != 0 {
		resize.delta += dx * float32(side)
		maximum := max(1, text.Bounds().W-1)
		width := max(min(40, maximum), min(resize.base.X+resize.delta, maximum))
		resize.size = ui.Point{X: width, Y: resize.base.Y * width / resize.base.X}
		state.imageLayoutVersion++
	}
	if _, _, ended := handle.DragEnded(); ended {
		if resize.size != resize.base {
			resizeImage(doc, image.start, resize.size)
		}
		state.finishImagePreview()
	}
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
	cloned.Sized, cloned.Zoom = size != (ui.Point{}), 0
	if cloned.Width == attachment.Width && cloned.Height == attachment.Height && cloned.Zoom == attachment.Zoom {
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
