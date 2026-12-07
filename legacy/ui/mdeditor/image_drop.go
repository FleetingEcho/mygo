package mdeditor

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/legacy/ui"
	"github.com/egoist/mygo/transfer"
)

// imageExtensions are the files a drop adds as images. Whether one decodes is
// the ImageStore's to say.
var imageExtensions = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true,
	".bmp": true, ".tif": true, ".tiff": true, ".svg": true, ".heic": true, ".avif": true,
}

// markdownExtensions are the files a drop opens, with Options.OpenMarkdown.
var markdownExtensions = map[string]bool{".md": true, ".markdown": true, ".mdown": true, ".mkd": true, ".mdx": true}

func isMarkdownFile(path string) bool {
	return markdownExtensions[strings.ToLower(filepath.Ext(path))]
}

// imageDropDialog asks where pasted pictures, and dropped files that are
// copied, go.
type imageDropDialog struct {
	open   bool
	files  []ImageFile
	folder string
	placed bool // the caret has been put after the path
	// byContent and remember are the dialog's switches.
	byContent, remember bool
}

// imageChoice is what the user answered in the dialog.
type imageChoice struct {
	answered            bool
	cleared             bool // the folder's field was emptied in the settings
	folder              string
	byContent, remember bool
	// copy is the setting that has dropped files copied, which the dialog
	// leaves as it is.
	copy bool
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

// isImage reports whether a file is added as an image rather than as a link: a
// pasted picture, or a file of an image's extension.
func isImage(f ImageFile) bool {
	return f.Data != nil || imageExtensions[strings.ToLower(filepath.Ext(f.Name))]
}

// takenFiles returns those of the dropped files at paths that the editor has a
// store for.
func takenFiles(state *editorState, paths []string) (files []ImageFile) {
	for _, path := range paths {
		f := ImageFile{Name: filepath.Base(path), Path: path}
		if isImage(f) && state.imageStore != nil || state.fileStore != nil {
			files = append(files, f)
		}
	}
	return files
}

// takesFiles reports whether files can be brought into the editor now: the
// source is text alone.
func (state *editorState) takesFiles(readOnly bool) bool {
	return (state.imageStore != nil || state.fileStore != nil) && !readOnly && state.source == nil && !state.sourceLoading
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
	if !state.takesFiles(readOnly) || state.services == (ui.Services{}) {
		return false
	}
	data := state.services.ReadClipboardData(transfer.FileList, transfer.URIList, transfer.Text, transfer.PNG)
	// Files copied in the file manager come as if dropped, though the
	// clipboard also has their names as text.
	if paths, err := data.Files(); err == nil && len(takenFiles(state, paths)) > 0 {
		state.filesPasted = paths
		state.services.Invalidate()
		return true
	}
	if state.imageStore == nil {
		return false
	}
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

// buildImageDrop takes the files dropped on the editor: a Markdown file is
// the app's to open; for images it shows the dialog that asks where they go,
// and starts storing them when it is confirmed.
func buildImageDrop(c *ui.Context, doc *Document, state *editorState, root, editor ui.Element, opts Options) {
	dialog := &state.imageDrop
	takes := state.takesFiles(opts.ReadOnly)
	pastedFiles := state.filesPasted
	state.filesPasted = nil
	if !takes && opts.OpenMarkdown == nil {
		*dialog = imageDropDialog{}
		return
	}
	files := root.DroppedFiles()
	if opts.OpenMarkdown != nil {
		if i := slices.IndexFunc(files, isMarkdownFile); i >= 0 {
			opts.OpenMarkdown(files[i])
			files = nil
		}
	}
	if !takes {
		*dialog = imageDropDialog{}
		if len(files) > 0 {
			state.report(fmt.Errorf(state.m().NotMarkdown, filepath.Base(files[0])))
		}
		dropHighlight(c, root)
		return
	}
	files = append(files, pastedFiles...)
	added := takenFiles(state, files)
	if pasted := state.imagePasted; pasted != nil {
		state.imagePasted = nil
		for range pasted {
			files = append(files, "pasted")
		}
		added = append(added, pasted...)
	}
	if len(files) > 0 {
		switch {
		case len(added) == 0:
			state.report(fmt.Errorf(state.m().NotAnImage, filepath.Base(files[0])))
		case state.imageLoading || dialog.open:
			state.report(errors.New(state.m().ImagesBusy))
		default:
			if skipped := len(files) - len(added); skipped > 0 {
				state.report(fmt.Errorf(state.m().FilesSkipped, skipped))
			}
			// Files on disk stay there unless the user has them copied; a
			// pasted picture has to be put somewhere.
			if !doc.images.copy && !slices.ContainsFunc(added, func(f ImageFile) bool { return f.Data != nil }) {
				storeDropped(doc, state, added, imageChoice{})
				break
			}
			if last := doc.images; last.remember {
				if last.folder == "" {
					last.folder = defaultImageFolder(opts)
				}
				storeDropped(doc, state, added, last)
				break
			}
			dialog.open, dialog.files = true, added
			dialog.byContent, dialog.remember = true, true
			if last := doc.images; last.answered {
				dialog.folder, dialog.byContent = last.folder, last.byContent
			}
			if dialog.folder == "" {
				dialog.folder = defaultImageFolder(opts)
			}
			dialog.placed = false
		}
	}
	dropHighlight(c, root)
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
		if slices.ContainsFunc(dialog.files, func(f ImageFile) bool { return !isImage(f) }) {
			title = fmt.Sprintf(msg.AddFilesDialog, count)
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
				confirmImageDrop(doc, state, dialog)
			}
		})
		option := func(label string, on *bool) {
			ui.Row(c).Width(360).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).Grow(1)
				ui.Switch(c, on).Label(label)
			})
		}
		// A dropped file has a name of its own; a pasted picture only the
		// time it was pasted, which makes a new file of every paste.
		if slices.ContainsFunc(dialog.files, func(f ImageFile) bool { return f.Data != nil }) {
			option(msg.NameByContent, &dialog.byContent)
		}
		option(msg.DontAskAgain, &dialog.remember)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, msg.Cancel).Clicked() {
				dialog.open = false
			}
			if ui.PrimaryButton(c, msg.Add).Clicked() {
				confirmImageDrop(doc, state, dialog)
			}
		})
	})
	if !dialog.open {
		dialog.files = nil
		editor.Focus(ui.FocusOptions{PreventScroll: true})
	}
}

// dropHighlight marks the editor while files are dragged over it.
func dropHighlight(c *ui.Context, root ui.Element) {
	if !root.FileDragOver() {
		return
	}
	accent := c.Theme().Accent
	ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).ZIndex(9).
		Background(accent.Alpha(0.08)).Border(2, accent).Radius(c.Theme().Radius)
}

func confirmImageDrop(doc *Document, state *editorState, dialog *imageDropDialog) {
	choice := imageChoice{answered: true, copy: doc.images.copy, folder: strings.TrimSpace(dialog.folder), byContent: dialog.byContent, remember: dialog.remember}
	if storeDropped(doc, state, dialog.files, choice) {
		before := doc.images
		doc.images = choice
		state.imageSettingsChanged(doc, before)
		dialog.open = false
	}
}

// storeDropped has the app take files as choice says, off the main thread:
// false while other files are still being added. An empty folder leaves them
// where they are.
func storeDropped(doc *Document, state *editorState, files []ImageFile, choice imageChoice) bool {
	images, links := state.imageStore, state.fileStore
	files = slices.Clone(files)
	started := beginImageLoad(state, -1, func(ctx context.Context) ([]Image, error) {
		if choice.byContent {
			for i, f := range files {
				if f.Data != nil {
					files[i].Name = contentName(f.Data)
				}
			}
		}
		return storeFiles(ctx, images, links, files, choice.folder)
	})
	if started && choice.folder != "" {
		// A folder the files cannot go in is asked about again.
		state.imageFailed = func() {
			before := doc.images
			doc.images.remember = false
			state.imageSettingsChanged(doc, before)
		}
	}
	return started
}

// storeFiles gives the images among files to images, the others to links, and
// returns what to insert for each, in the order of files.
func storeFiles(ctx context.Context, images ImageStore, links FileStore, files []ImageFile, folder string) ([]Image, error) {
	var pictures []ImageFile
	var others []string
	picture := make([]bool, len(files))
	for i, f := range files {
		if picture[i] = images != nil && isImage(f); picture[i] {
			pictures = append(pictures, f)
		} else {
			others = append(others, f.Path)
		}
	}
	var stored []Image
	var linked []File
	var err error
	if len(pictures) > 0 {
		if stored, err = images(ctx, pictures, folder); err != nil {
			return nil, err
		}
	}
	if len(others) > 0 {
		if linked, err = links(ctx, others, folder); err != nil {
			return nil, err
		}
	}
	var all []Image
	for _, isPicture := range picture {
		switch {
		case isPicture && len(stored) > 0:
			all, stored = append(all, stored[0]), stored[1:]
		case !isPicture && len(linked) > 0:
			all, linked = append(all, Image{Name: linked[0].Name, URL: linked[0].URL, link: true}), linked[1:]
		}
	}
	// A store that returned more than it was given keeps the rest.
	return append(all, stored...), nil
}

// contentName names a pasted picture by what it shows, so that a store gives
// the same picture the same file however often it is pasted.
func contentName(png []byte) string {
	sum := sha256.Sum256(png)
	return "image-" + hex.EncodeToString(sum[:8]) + ".png"
}

func (state *editorState) report(err error) {
	if state.onError != nil {
		state.onError(err)
	}
}
