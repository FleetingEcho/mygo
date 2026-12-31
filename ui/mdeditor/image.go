package mdeditor

import (
	"context"
	"errors"
	"slices"

	"github.com/egoist/mygo/ui/richtext"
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
	state.invalidate()
	c := state.c
	go func() {
		images, err := load(ctx)
		c.Post(func() { finishImageLoad(state, imageResult{generation: generation, images: images, err: err}) })
	}()
	return true
}

// imageResult is what a load off the UI thread brought.
type imageResult struct {
	generation int
	images     []Image
	err        error
}

// finishImageLoad takes what a load brought into the document. A store that
// failed for some of the files returned the others, which are added.
func finishImageLoad(state *editorState, result imageResult) {
	doc, drop := state.doc, &state.imageDrop
	if result.generation != state.imageGeneration {
		return
	}
	if drop.adding != nil && state.mode() != modeText {
		// The source is the document's until it is left.
		drop.held = &result
		drop.stopSlow()
		return
	}
	state.imageLoading = false
	state.imageCancel = nil
	brought := drop.adding
	drop.adding, drop.held = nil, nil
	drop.stopSlow()
	defer state.nextFiles()
	defer state.invalidate()
	added := slices.DeleteFunc(result.images, func(i Image) bool { return i.Source == nil && i.URL == "" && i.Name == "" })
	err := result.err
	if errors.Is(err, context.Canceled) {
		return
	}
	if err != nil {
		if _, ofFile := errors.AsType[*FileError](err); !ofFile && len(added) == 0 && state.imageFailed != nil {
			state.imageFailed()
		}
		if brought == nil {
			state.report(err)
			return
		}
	}
	if brought != nil {
		for i, f := range added {
			if media, _ := mediaKind(f.URL); media && state.opts.Media != nil {
				added[i].link = false
			}
		}
		insertFiles(doc, brought.at, added)
		// Said after the edit, at which an app takes an earlier message away.
		if err = errors.Join(brought.note, err); err != nil {
			state.report(err)
		}
		state.reloadImages(true)
		return
	}
	for _, image := range added {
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
}

// addHeld adds the files that came while the source was shown.
func (state *editorState) addHeld() {
	if held := state.imageDrop.held; held != nil && state.mode() == modeText {
		finishImageLoad(state, *held)
	}
}

func (d *imageDropDialog) stopSlow() {
	if d.cancelSlow != nil {
		d.cancelSlow()
		d.cancelSlow = nil
	}
	d.slow.Set(false)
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
	cloned.Title, cloned.Zoom, cloned.Percent, cloned.Sized = "", 0, 0, false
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
