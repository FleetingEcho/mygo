package mdeditor

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// imageExtensions are the files a drop adds as images. Whether one decodes is
// the ImageStore's to say.
var imageExtensions = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true,
	".bmp": true, ".tif": true, ".tiff": true, ".svg": true, ".heic": true, ".avif": true,
}

// imageDropDialog asks where dropped images go.
type imageDropDialog struct {
	open   bool
	files  []ImageFile
	folder string
	placed bool // the caret has been put after the path
}

// defaultImageFolder is the folder the dialog proposes: the full path when the
// document's folder is known, so that where the images go is in front of the
// user and can be edited, else the name alone, which the store resolves.
func defaultImageFolder(opts Options) string {
	folder := opts.ImageFolder
	if folder == "" {
		folder = "assets"
	}
	if opts.ImageBase == "" || filepath.IsAbs(folder) {
		return folder
	}
	return filepath.Join(opts.ImageBase, folder)
}

// imageFiles returns the files that are images, by extension.
func imageFiles(files []string) (images []ImageFile) {
	for _, f := range files {
		if imageExtensions[strings.ToLower(filepath.Ext(f))] {
			images = append(images, ImageFile{Name: filepath.Base(f), Path: f})
		}
	}
	return images
}

// maxPastedImage bounds a picture taken from the clipboard, which is held in
// memory until the app stores it.
const maxPastedImage = 64 << 20

// pasteImage takes a paste of a picture: the clipboard holds one and no text,
// as after a screenshot or "Copy Image" in a browser. A paste with text in it,
// as a range of a spreadsheet that also has its picture, is left to the text.
// It reports whether the paste was taken; the dialog opens as the view is built
// again.
func pasteImage(state *editorState, readOnly bool) bool {
	if state.imageStore == nil || readOnly || state.services == (ui.Services{}) {
		return false
	}
	data := state.services.ReadClipboardData(transfer.Text, transfer.PNG)
	if text, err := data.Read(transfer.Text); err == nil && len(strings.TrimSpace(string(text))) > 0 {
		return false
	}
	picture, err := data.Read(transfer.PNG)
	if err != nil || len(picture) == 0 {
		return false
	}
	if state.imageLoading || state.imageDrop.open {
		state.report(errors.New(state.m().ImagesBusy))
		return true
	}
	if len(picture) > maxPastedImage {
		state.report(errors.New(state.m().ImageTooLarge))
		return true
	}
	state.imagePasted = []ImageFile{{Name: "image-" + time.Now().Format("20060102-150405") + ".png", Data: picture}}
	state.services.Invalidate()
	return true
}

// buildImageDrop takes the image files dropped on the editor, shows the dialog
// that asks where they go, and starts storing them when it is confirmed.
func buildImageDrop(c *ui.Context, doc *Document, state *editorState, root, editor ui.Element, opts Options) {
	dialog := &state.imageDrop
	if state.imageStore == nil || opts.ReadOnly {
		*dialog = imageDropDialog{}
		return
	}
	var images []ImageFile
	files := root.DroppedFiles()
	if len(files) > 0 {
		images = imageFiles(files)
	}
	if pasted := state.imagePasted; pasted != nil {
		state.imagePasted = nil
		files, images = append(files, "pasted"), append(images, pasted...)
	}
	if len(files) > 0 {
		switch {
		case len(images) == 0:
			state.report(fmt.Errorf(state.m().NotAnImage, filepath.Base(files[0])))
		case state.imageLoading || dialog.open:
			state.report(errors.New(state.m().ImagesBusy))
		default:
			if skipped := len(files) - len(images); skipped > 0 {
				state.report(fmt.Errorf(state.m().FilesSkipped, skipped))
			}
			dialog.open, dialog.files = true, images
			if dialog.folder == "" {
				dialog.folder = defaultImageFolder(opts)
			}
			dialog.placed = false
		}
	}
	if root.FileDragOver() {
		accent := c.Theme().Accent
		ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).ZIndex(9).
			Background(accent.Alpha(0.08)).Border(2, accent).Radius(c.Theme().Radius)
	}
	if !dialog.open {
		return
	}
	ui.Modal(c, &dialog.open, func() {
		count := len(dialog.files)
		msg := state.m()
		title := msg.AddImageDialog
		if count > 1 {
			title = fmt.Sprintf(msg.AddImagesDialog, count)
		}
		ui.Text(c, title).FontSize(18).Bold()
		ui.Column(c).Gap(2).Children(func() {
			for i, f := range dialog.files {
				if i == 4 && count > 5 {
					ui.Text(c, fmt.Sprintf(msg.AndMore, count-4)).TextColor(c.Theme().TextMuted)
					break
				}
				ui.Text(c, f.Name).SingleLine().TextColor(c.Theme().TextMuted)
			}
		})
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, msg.CopyIntoFolder)
			input := ui.TextInput(c, &dialog.folder).Label(msg.ImageFolder).Width(360).AutoFocus().Placeholder("assets")
			if !dialog.placed {
				// The caret waits after the path, to add to it or take from it.
				end := len([]rune(dialog.folder))
				input.SetTextSelection(end, end)
				dialog.placed = true
			}
			where := msg.FolderHint
			if opts.ImageBase != "" {
				where = msg.FolderCreated
			}
			ui.Text(c, where).FontSize(12).TextColor(c.Theme().TextMuted)
			if input.Submitted() {
				confirmImageDrop(state, dialog)
			}
		})
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, msg.Cancel).Clicked() {
				dialog.open = false
			}
			if ui.PrimaryButton(c, msg.Add).Clicked() {
				confirmImageDrop(state, dialog)
			}
		})
	})
	if !dialog.open {
		dialog.files = nil
		editor.Focus(ui.FocusOptions{PreventScroll: true})
	}
}

func confirmImageDrop(state *editorState, dialog *imageDropDialog) {
	store, files, folder := state.imageStore, dialog.files, strings.TrimSpace(dialog.folder)
	if beginImageLoad(state, -1, func(ctx context.Context) ([]Image, error) { return store(ctx, files, folder) }) {
		dialog.open = false
	}
}

func (state *editorState) report(err error) {
	if state.onError != nil {
		state.onError(err)
	}
}
