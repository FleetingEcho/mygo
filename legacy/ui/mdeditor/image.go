package mdeditor

import (
	"context"
	"errors"

	"github.com/egoist/mygo/legacy/ui/richtext"
)

func startImagePicker(state *editorState) bool {
	return beginImagePicker(state, -1)
}

func startImageReplacement(state *editorState, at int) bool {
	return beginImagePicker(state, at)
}

func beginImagePicker(state *editorState, replaceAt int) bool {
	picker := state.imagePicker
	if picker == nil {
		return false
	}
	return beginImageLoad(state, replaceAt, func(ctx context.Context) ([]Image, error) {
		image, err := picker(ctx)
		return []Image{image}, err
	})
}

// beginImageLoad runs load off the main thread and inserts what it returns,
// in one place at a time: false while an earlier one is still loading.
func beginImageLoad(state *editorState, replaceAt int, load func(context.Context) ([]Image, error)) bool {
	if state.imageLoading {
		return false
	}
	state.imageFailed = nil
	state.imageReplaceAt = replaceAt
	state.imageReplaceOriginal = nil
	state.imageLoading = true
	state.imageGeneration++
	generation := state.imageGeneration
	ctx, cancel := context.WithCancel(context.Background())
	state.imageCancel = cancel
	if state.imageResults == nil {
		state.imageResults = make(chan imageResult, 1)
	}
	results, services := state.imageResults, state.services
	go func() {
		images, err := load(ctx)
		results <- imageResult{generation: generation, images: images, err: err}
		services.Invalidate()
	}()
	return true
}

func drainImageResults(doc *Document, state *editorState) {
	for {
		select {
		case result := <-state.imageResults:
			if result.generation != state.imageGeneration {
				continue
			}
			state.imageLoading = false
			state.imageCancel = nil
			if result.err != nil {
				if !errors.Is(result.err, context.Canceled) {
					if state.imageFailed != nil {
						state.imageFailed()
					}
					state.report(result.err)
				}
				continue
			}
			for _, image := range append(result.images, result.image) {
				if image.Source == nil && image.URL == "" && image.Name == "" {
					continue
				}
				if image.link {
					insertFileLink(doc, image.Name, image.URL)
					continue
				}
				attachment := &richtext.Attachment{
					Name: image.Name, URL: image.URL, Image: image.Source,
					Width: image.Width, Height: image.Height, Draw: image.Draw,
				}
				if state.imageReplaceAt >= 0 {
					replaceAttachment(doc, state.imageReplaceAt, attachment, state.imageReplaceOriginal)
					break
				}
				insertBlockImage(doc, attachment)
			}
		default:
			return
		}
	}
}

func replaceAttachment(doc *Document, at int, attachment, expected *richtext.Attachment) {
	old := doc.Text().AttributesAt(at).Attachment
	if old == nil || expected != nil && old != expected {
		return
	}
	cloned := *old
	cloned.Image = attachment.Image
	cloned.Name, cloned.URL = attachment.Name, attachment.URL
	// Another picture: not the title, the size or the zoom of the one before.
	cloned.Title, cloned.Zoom, cloned.Sized = "", 0, false
	if attachment.Width > 0 {
		cloned.Width = attachment.Width
	}
	if attachment.Height > 0 {
		cloned.Height = attachment.Height
	}
	if Draw := attachment.Draw; Draw != nil {
		cloned.Draw = Draw
	}
	attrs := doc.Text().AttributesAt(at)
	attrs.Attachment = &cloned
	doc.Edit(func(e *richtext.Edit) {
		e.ReplaceString(at, at+1, string(richtext.ObjectReplacement), attrs)
		e.Select(at, at)
	})
}

// insertBlockImage inserts an attachment in its own aligned paragraph and
// moves the caret to a following text paragraph, as a block image editor does.
func insertBlockImage(doc *Document, image *richtext.Attachment) {
	text := doc.Text()
	anchor, caret := doc.Selection()
	if anchor > caret {
		anchor, caret = caret, anchor
	}
	paragraphStart, _ := text.ParagraphRange(anchor)
	prefix := ""
	if anchor > paragraphStart {
		prefix = "\n"
	}
	attrs := richtext.Attributes{Attachment: image}
	replacement := prefix + string(richtext.ObjectReplacement) + "\n"
	imageAt := anchor + len([]rune(prefix))
	doc.Edit(func(e *richtext.Edit) {
		e.ReplaceString(anchor, caret, replacement, attrs)
		e.FormatParagraphs(imageAt, imageAt, func(style *richtext.ParagraphStyle) {
			*style = richtext.ParagraphStyle{}
		})
		e.Select(imageAt+2, imageAt+2)
	})
}

// insertFileLink inserts a link to a file in its own paragraph and moves the
// caret to a following one, as for an image.
func insertFileLink(doc *Document, name, url string) {
	if name == "" {
		name = url
	}
	if name == "" {
		return
	}
	text := doc.Text()
	anchor, caret := doc.Selection()
	if anchor > caret {
		anchor, caret = caret, anchor
	}
	start := anchor
	if paragraphStart, _ := text.ParagraphRange(anchor); anchor > paragraphStart {
		start++
	}
	doc.Edit(func(e *richtext.Edit) {
		prefix := ""
		if start > anchor {
			prefix = "\n"
		}
		e.ReplaceString(anchor, caret, prefix+"\n", richtext.Attributes{})
		e.FormatParagraphs(start, start, func(style *richtext.ParagraphStyle) {
			*style = richtext.ParagraphStyle{}
		})
		e.ReplaceString(start, start, name, richtext.Attributes{Link: url})
		after := start + len([]rune(name)) + 1
		e.Select(after, after)
	})
}
