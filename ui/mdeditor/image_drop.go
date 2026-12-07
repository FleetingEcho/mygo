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

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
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
	open   *ui.Signal[bool]
	files  []ImageFile
	folder *ui.Signal[string]
	// byContent and remember are the dialog's switches.
	byContent, remember *ui.Signal[bool]
	// over says files are dragged over the editor.
	over *ui.Signal[bool]
}

func (d *imageDropDialog) init() {
	d.open = ui.NewSignal(false).OwnedWrite()
	d.folder = ui.NewSignal("").OwnedWrite()
	d.byContent = ui.NewSignal(false).OwnedWrite()
	d.remember = ui.NewSignal(false).OwnedWrite()
	d.over = ui.NewSignal(false).OwnedWrite()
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
// It reports whether the paste was taken; the dialog opens after it.
func pasteImage(state *editorState, readOnly bool) bool {
	if !state.takesFiles(readOnly) || state.c == nil {
		return false
	}
	data := state.c.Clipboard().Data(transfer.FileList, transfer.URIList, transfer.Text, transfer.PNG)
	// Files copied in the file manager come as if dropped, though the
	// clipboard also has their names as text.
	if paths, err := data.Files(); err == nil && len(takenFiles(state, paths)) > 0 {
		state.post(func() { takeFiles(state.doc, state, paths, nil) })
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
	if state.imageLoading || ui.Untrack(state.imageDrop.open.Get) {
		state.report(errors.New(state.m().ImagesBusy))
		return true
	}
	if len(picture) > maxPastedImage {
		state.report(errors.New(state.m().ImageTooLarge))
		return true
	}
	pasted := []ImageFile{{Name: "image-" + time.Now().Format("20060102-150405") + ".png", Data: picture}}
	state.post(func() { takeFiles(state.doc, state, nil, pasted) })
	return true
}

// takeFiles takes files brought into the editor: paths, dropped or copied in
// the file manager, and pasted pictures. For those it copies, it shows the
// dialog that asks where they go.
func takeFiles(doc *Document, state *editorState, paths []string, pasted []ImageFile) {
	dialog := &state.imageDrop
	files := paths
	added := takenFiles(state, files)
	if pasted != nil {
		for range pasted {
			files = append(files, "pasted")
		}
		added = append(added, pasted...)
	}
	if len(files) == 0 {
		return
	}
	switch {
	case len(added) == 0:
		state.report(fmt.Errorf(state.m().NotAnImage, filepath.Base(files[0])))
	case state.imageLoading || dialog.open.Peek():
		state.report(errors.New(state.m().ImagesBusy))
	default:
		if skipped := len(files) - len(added); skipped > 0 {
			state.report(fmt.Errorf(state.m().FilesSkipped, skipped))
		}
		// Files on disk stay there unless the user has them copied; a
		// pasted picture has to be put somewhere.
		if !doc.images.copy && !slices.ContainsFunc(added, func(f ImageFile) bool { return f.Data != nil }) {
			storeDropped(doc, state, added, imageChoice{})
			return
		}
		if last := doc.images; last.remember {
			if last.folder == "" {
				last.folder = defaultImageFolder(state.opts)
			}
			storeDropped(doc, state, added, last)
			return
		}
		folder, byContent := "", true
		if last := doc.images; last.answered {
			folder, byContent = last.folder, last.byContent
		}
		if folder == "" {
			folder = defaultImageFolder(state.opts)
		}
		dialog.files = added
		dialog.folder.Set(folder)
		dialog.byContent.Set(byContent)
		dialog.remember.Set(true)
		dialog.open.Set(true)
	}
}

// dropFiles takes the files dropped on the editor: a Markdown file is the
// app's to open.
func dropFiles(doc *Document, state *editorState, files []string, opts Options) {
	if opts.OpenMarkdown != nil {
		if i := slices.IndexFunc(files, isMarkdownFile); i >= 0 {
			opts.OpenMarkdown(files[i])
			return
		}
	}
	if !state.takesFiles(opts.ReadOnly) {
		if len(files) > 0 {
			state.report(fmt.Errorf(state.m().NotMarkdown, filepath.Base(files[0])))
		}
		return
	}
	takeFiles(doc, state, files, nil)
}

// buildImageDrop has the editor take files dropped on it, and builds the
// dialog that asks where images go.
func buildImageDrop(doc *Document, state *editorState, root ui.Element, opts Options) {
	dialog := &state.imageDrop
	takes := !opts.ReadOnly && (state.imageStore != nil || state.fileStore != nil)
	if takes || opts.OpenMarkdown != nil {
		// Whatever the editor shows, the source included, files drop on it.
		root.OnFileDrop(func(files []string) { dropFiles(doc, state, files, opts) }).
			OnFileDragOver(dialog.over.Set)
		dropHighlight(state)
	}
	if !takes {
		return
	}
	ui.Dialog(dialog.open, func(panel ui.Element) {
		count := len(dialog.files)
		msg := state.m()
		title := msg.AddImageDialog
		if count > 1 {
			title = fmt.Sprintf(msg.AddImagesDialog, count)
		}
		if slices.ContainsFunc(dialog.files, func(f ImageFile) bool { return !isImage(f) }) {
			title = fmt.Sprintf(msg.AddFilesDialog, count)
		}
		muted := style.TextColor(style.Palette.TextMuted)
		ui.Text(title).Style(style.FontSize(18), style.FontWeight(style.Bold))
		ui.Column().Style(style.Gap(2)).Children(func() {
			for i, f := range dialog.files {
				if i == 4 && count > 5 {
					ui.Text(fmt.Sprintf(msg.AndMore, count-4)).Style(muted)
					break
				}
				ui.Text(f.Name).Style(style.SingleLine(true), muted)
			}
		})
		confirm := func() { confirmImageDrop(doc, state, dialog) }
		ui.Column().Style(style.Gap(4)).Children(func() {
			ui.Text(msg.CopyIntoFolder)
			input := ui.TextInput(dialog.folder).Placeholder("assets").OnSubmit(confirm)
			// The caret waits after the path, to add to it or take from it.
			end := len([]rune(dialog.folder.Peek()))
			input.SetTextSelection(end, end)
			input.Style(style.Width(360)).Label(msg.ImageFolder).AutoFocus()
			where := msg.FolderHint
			if opts.ImageBase != "" {
				where = msg.FolderCreated
			}
			ui.Text(where).Style(style.FontSize(12), muted)
		})
		option := func(label string, on *ui.Signal[bool]) {
			ui.Row().Style(style.Width(360), style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Text(label).Style(style.Grow(1))
				ui.Switch(on, "").Label(label)
			})
		}
		// A dropped file has a name of its own; a pasted picture only the
		// time it was pasted, which makes a new file of every paste.
		if slices.ContainsFunc(dialog.files, func(f ImageFile) bool { return f.Data != nil }) {
			option(msg.NameByContent, dialog.byContent)
		}
		option(msg.DontAskAgain, dialog.remember)
		ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
			ui.Button(msg.Cancel).OnClick(func() { dialog.open.Set(false) })
			ui.PrimaryButton(msg.Add).OnClick(confirm)
		})
	})
	ui.Watch(dialog.open.Get, func(open, was bool) {
		if was && !open {
			dialog.files = nil
			state.focusText()
		}
	})
}

// dropHighlight marks the editor while files are dragged over it.
func dropHighlight(state *editorState) {
	ui.Show(state.imageDrop.over, func() {
		ui.Box().PassThrough(true).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.ZIndex(9),
			style.Background(style.Palette.Accent.Alpha(0.08)), style.BorderWidth(2), style.BorderColor(style.Palette.Accent), style.Radius(8))
	})
}

func confirmImageDrop(doc *Document, state *editorState, dialog *imageDropDialog) {
	choice := imageChoice{answered: true, copy: doc.images.copy, folder: strings.TrimSpace(dialog.folder.Peek()), byContent: dialog.byContent.Peek(), remember: dialog.remember.Peek()}
	if storeDropped(doc, state, dialog.files, choice) {
		before := doc.images
		doc.images = choice
		state.imageSettingsChanged(doc, before)
		dialog.open.Set(false)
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
