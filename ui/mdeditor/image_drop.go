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
	"github.com/egoist/mygo/ui/richtext"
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

// imageDropDialog asks where pasted pictures, and dropped files, go.
type imageDropDialog struct {
	open   *ui.Signal[bool]
	files  []ImageFile
	folder *ui.Signal[string]
	// link is 1 to leave dropped files where they are, 0 to copy them.
	link *ui.Signal[int]
	// byContent and remember are the dialog's switches.
	byContent, remember *ui.Signal[bool]
	// over says files are dragged over the editor, and dragY where they are
	// in the text, less than zero while they are not over it.
	over  *ui.Signal[bool]
	dragY *ui.Signal[float32]
	// dropped is where files dragged were last, and known that they were.
	dropped ui.Point
	known   bool
	// host is the element of the text, which dropped files go between blocks
	// of.
	host ui.Element
	// waiting are the files brought in that are still to be asked about or
	// added, in turn; asking are those the dialog is about and adding those
	// being added.
	waiting        []*broughtFiles
	asking, adding *broughtFiles
	// held is what came of files added while the source was shown.
	held *imageResult
	// slow says that adding takes a while.
	slow       *ui.Signal[bool]
	cancelSlow func()
}

// broughtFiles are the files of one drop or paste, and where they go in the
// document.
type broughtFiles struct {
	files []ImageFile
	at    placement
	// note says what of the drop is not among files, once these are added.
	note error
}

func (d *imageDropDialog) init() {
	d.open = ui.NewSignal(false).OwnedWrite()
	d.folder = ui.NewSignal("").OwnedWrite()
	d.link = ui.NewSignal(0).OwnedWrite()
	d.byContent = ui.NewSignal(false).OwnedWrite()
	d.remember = ui.NewSignal(false).OwnedWrite()
	d.over = ui.NewSignal(false).OwnedWrite()
	d.dragY = ui.NewSignal(float32(-1)).OwnedWrite()
	d.slow = ui.NewSignal(false).OwnedWrite()
}

// follow has the places of what is brought in follow an edit.
func (d *imageDropDialog) follow(text richtext.Text) {
	for _, b := range d.waiting {
		b.at.follow(text)
	}
	for _, b := range []*broughtFiles{d.asking, d.adding} {
		if b != nil {
			b.at.follow(text)
		}
	}
}

// imageChoice is what the user answered in the dialog.
type imageChoice struct {
	answered            bool
	cleared             bool // the usual folder, whatever folder says
	folder              string
	byContent, remember bool
	// copy has dropped files copied into the folder.
	copy bool
	// pasteAtOnce adds pasted pictures without asking, though dropped files
	// are asked about.
	pasteAtOnce bool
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

// folderOf returns the folder of a choice, which the usual one is of the
// document as it is now.
func (choice imageChoice) folderOf(opts Options) string {
	if choice.cleared || choice.folder == "" {
		return defaultImageFolder(opts)
	}
	return choice.folder
}

// inFolder makes folder, as the user typed it, the choice's: the usual one
// stays the usual one, and one within the document's folder is relative to it,
// so that the choice does for other documents too.
func (choice *imageChoice) inFolder(folder string, opts Options) {
	folder = strings.TrimSpace(folder)
	choice.folder = folder
	choice.cleared = folder == "" || filepath.Clean(folder) == filepath.Clean(defaultImageFolder(opts))
	if choice.cleared {
		choice.folder = defaultImageFolder(opts)
	} else if rel, ok := inFolder(opts.ImageBase, folder); ok {
		choice.folder = filepath.ToSlash(rel)
	}
}

// inFolder returns the path of file relative to the folder base, and whether it
// is in it.
func inFolder(base, file string) (string, bool) {
	if base == "" || !filepath.IsAbs(file) {
		return "", false
	}
	rel, err := filepath.Rel(base, file)
	return rel, err == nil && filepath.IsLocal(rel)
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

// FileError is what an ImageStore or a FileStore returns when it is a file it
// cannot take, as one that is gone, and not the folder: the user is told, and
// is not asked for another folder.
type FileError struct{ Err error }

func (e *FileError) Error() string { return e.Err.Error() }
func (e *FileError) Unwrap() error { return e.Err }

// pasteImage takes a paste of files copied in the file manager, or of a
// picture: the clipboard holds one and no text, as after a screenshot or "Copy
// Image" in a browser. A paste with text in it, as a range of a spreadsheet
// that also has its picture, is left to the text. It reports whether the paste
// was taken; the dialog opens after it.
func pasteImage(state *editorState, readOnly bool) bool {
	if !state.takesFiles(readOnly) || state.c == nil {
		return false
	}
	data := state.c.Clipboard().Data(transfer.FileList, transfer.URIList, transfer.Text, transfer.PNG)
	// Files copied in the file manager come as if dropped, though the
	// clipboard also has their names as text.
	if paths, err := data.Files(); err == nil && len(takenFiles(state, paths)) > 0 {
		at := state.caretPlace()
		state.post(func() { bringFiles(state, paths, nil, at) })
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
	if len(picture) > maxPastedImage {
		state.report(errors.New(state.m().ImageTooLarge))
		return true
	}
	pasted := []ImageFile{{Name: "image-" + time.Now().Format("20060102-150405") + ".png", Data: picture}}
	at := state.caretPlace()
	state.post(func() { bringFiles(state, nil, pasted, at) })
	return true
}

// bringFiles takes files brought into the editor: paths, dropped or copied in
// the file manager, and pasted pictures. They are added after those brought in
// before them.
func bringFiles(state *editorState, paths []string, pasted []ImageFile, at placement) {
	added := append(takenFiles(state, paths), pasted...)
	var note error
	switch total := len(paths) + len(pasted); {
	case total == 0:
		return
	case len(added) == 0:
		state.report(fmt.Errorf(state.m().NotAnImage, filepath.Base(paths[0])))
		return
	case total > len(added):
		note = fmt.Errorf(state.m().FilesSkipped, total-len(added))
	}
	d := &state.imageDrop
	d.waiting = append(d.waiting, &broughtFiles{files: added, at: at, note: note})
	state.nextFiles()
}

// nextFiles goes on with the files that wait, once those before them were
// added or left.
func (state *editorState) nextFiles() {
	d := &state.imageDrop
	if state.imageLoading || d.asking != nil || d.held != nil || len(d.waiting) == 0 {
		return
	}
	next := d.waiting[0]
	d.waiting = d.waiting[1:]
	last := folderChoice(state.doc, state.opts)
	asks := func(f ImageFile) bool {
		return !last.remember && (f.Data != nil && !last.pasteAtOnce || f.Data == nil && !state.inPlace(f))
	}
	if !slices.ContainsFunc(next.files, asks) {
		storeBrought(state, next, last)
		return
	}
	d.asking, d.files = next, next.files
	d.folder.Set(last.folderOf(state.opts))
	d.link.Set(1)
	if last.copy {
		d.link.Set(0)
	}
	d.byContent.Set(last.byContent)
	d.remember.Set(true)
	d.open.Set(true)
}

// inPlace reports whether f is in the document's folder already: it is named
// where it is, never copied.
func (state *editorState) inPlace(f ImageFile) bool {
	_, ok := inFolder(state.opts.ImageBase, f.Path)
	return ok
}

// dropFiles takes the files dropped on the editor: Markdown files are the
// app's to open, and the others go where the pointer let go of them.
func dropFiles(state *editorState, files []string, opts Options) {
	if opts.OpenMarkdown != nil {
		var others []string
		for _, file := range files {
			if isMarkdownFile(file) {
				opts.OpenMarkdown(file)
			} else {
				others = append(others, file)
			}
		}
		if len(others) < len(files) && (len(others) == 0 || !state.takesFiles(opts.ReadOnly)) {
			return
		}
		files = others
	}
	if len(files) == 0 {
		return
	}
	stores := state.imageStore != nil || state.fileStore != nil
	switch {
	case state.takesFiles(opts.ReadOnly):
		bringFiles(state, files, nil, state.dropPlace())
		state.focusText()
	case stores && opts.ReadOnly:
		state.report(errors.New(state.m().ReadOnlyFiles))
	case stores:
		state.report(errors.New(state.m().FilesInSource))
	default:
		state.report(fmt.Errorf(state.m().NotMarkdown, filepath.Base(files[0])))
	}
}

// dropPlace is the gap between blocks nearest to where files were let go, or
// the caret where the system did not say.
func (state *editorState) dropPlace() placement {
	d := &state.imageDrop
	at := state.caretPlace()
	if !d.known || !d.host.Valid() {
		at.from = at.to
		return at
	}
	d.known = false
	shown := state.shownBlocks(state.doc.VisibleParagraphs())
	if len(shown) == 0 {
		return at
	}
	at.before(blockGap(shown, d.dropped.Y-d.host.Bounds().Y))
	return at
}

// buildFileDropLine shows, over the text, where files dragged over it would
// go, as for a block dragged.
func buildFileDropLine(state *editorState, host ui.Element) {
	d, g := &state.imageDrop, &state.geometry
	d.host = host
	line := ui.NewMemo(func() float32 {
		y := d.dragY.Get()
		boxes, view := g.boxes.Get(), g.view.Get()
		if y < 0 {
			return -1
		}
		return dropLine(boxes, blockGap(state.shownBlocks(boxes), y), view.Height)
	})
	ui.Show(func() bool { return line.Get() >= 0 }, func() {
		ui.Box().PassThrough(true).Style(style.Position(style.Absolute), style.Left(0), style.Right(0),
			style.Top(line.Get), style.Height(2), style.Background(style.Palette.Accent))
	})
}

// buildImageDrop has the editor take files dropped on it, and builds the
// dialog that asks where they go.
func buildImageDrop(doc *Document, state *editorState, root ui.Element, opts Options) {
	d := &state.imageDrop
	takes := !opts.ReadOnly && (state.imageStore != nil || state.fileStore != nil)
	if takes || opts.OpenMarkdown != nil {
		// Whatever the editor shows, the source included, files drop on it.
		root.OnFileDrop(func(files []string) { dropFiles(state, files, opts) }).
			OnFileDragMove(func(at ui.Point) {
				d.dropped, d.known = at, true
				if takes && state.mode() == modeText && d.host.Valid() {
					d.dragY.Set(max(0, at.Y-d.host.Bounds().Y))
				}
			}).
			OnFileDragOver(func(over bool) {
				d.over.Set(over)
				if !over {
					d.dragY.Set(-1)
					// A drop comes right after, and takes the place first.
					state.post(func() { d.known = d.known && d.over.Peek() })
				}
			})
		dropHighlight(state)
	}
	if !takes {
		return
	}
	buildAddingFiles(state)
	ui.Dialog(d.open, func(panel ui.Element) { buildDropDialog(doc, state) })
	ui.Watch(d.open.Get, func(open, was bool) {
		if was && !open {
			d.files, d.asking = nil, nil
			state.focusText()
			state.nextFiles()
		}
	})
}

func buildDropDialog(doc *Document, state *editorState) {
	d, msg, opts := &state.imageDrop, state.m(), state.opts
	count := len(d.files)
	title := msg.AddImageDialog
	if count > 1 {
		title = fmt.Sprintf(msg.AddImagesDialog, count)
	}
	if slices.ContainsFunc(d.files, func(f ImageFile) bool { return !isImage(f) }) {
		title = msg.AddFileDialog
		if count > 1 {
			title = fmt.Sprintf(msg.AddFilesDialog, count)
		}
	}
	muted := style.TextColor(style.Palette.TextMuted)
	ui.Text(title).Style(style.FontSize(18), style.FontWeight(style.Bold))
	ui.Column().Style(style.Gap(2)).Children(func() {
		for i, f := range d.files {
			if i == 4 && count > 5 {
				ui.Text(fmt.Sprintf(msg.AndMore, count-4)).Style(muted)
				break
			}
			ui.Text(f.Name).Style(style.SingleLine(true), style.MaxWidth(360), muted)
		}
	})
	confirm := func() { confirmImageDrop(doc, state) }
	pasted := func(f ImageFile) bool { return f.Data != nil }
	// Only files from elsewhere can stay where they are.
	if slices.ContainsFunc(d.files, func(f ImageFile) bool { return !pasted(f) && !state.inPlace(f) }) {
		ui.Column().Style(style.Gap(4), style.Width(360), style.Align(style.Stretch)).Children(func() {
			ui.Segmented(d.link, msg.CopyFiles, msg.LinkFiles).FillEqually().Label(title)
			ui.Text(func() string {
				if d.link.Get() == 1 {
					return msg.LinkFilesHint
				}
				return msg.CopyFilesHint
			}).Style(style.FontSize(12), muted)
		})
	} else {
		d.link.Set(0)
	}
	ui.Show(func() bool { return d.link.Get() == 0 || slices.ContainsFunc(d.files, pasted) }, func() {
		ui.Column().Style(style.Gap(4)).Children(func() {
			ui.Text(msg.CopyIntoFolder)
			input := ui.TextInput(d.folder).Placeholder("assets").OnSubmit(confirm)
			// The caret waits after the path, to add to it or take from it.
			end := len([]rune(d.folder.Peek()))
			input.SetTextSelection(end, end)
			input.Style(style.Width(360)).Label(msg.ImageFolder).AutoFocus()
			where := msg.FolderHint
			if opts.ImageBase != "" {
				where = msg.FolderCreated
			}
			ui.Text(where).Style(style.FontSize(12), muted)
		})
	})
	option := func(label string, on *ui.Signal[bool]) {
		ui.Row().Style(style.Width(360), style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text(label).Style(style.Grow(1))
			ui.Switch(on, "").Label(label)
		})
	}
	// A dropped file has a name of its own; a pasted picture only the
	// time it was pasted, which makes a new file of every paste.
	if slices.ContainsFunc(d.files, pasted) {
		option(msg.NameByContent, d.byContent)
	}
	option(msg.DontAskAgain, d.remember)
	ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
		ui.Button(msg.Cancel).OnClick(func() { d.open.Set(false) })
		ui.PrimaryButton(msg.Add).OnClick(confirm)
	})
}

// slowFiles is how long adding files takes before the editor says so.
const slowFiles = 400 * time.Millisecond

// buildAddingFiles shows that files are being added, once that takes a while,
// with a button that stops it.
func buildAddingFiles(state *editorState) {
	d, msg := &state.imageDrop, state.m()
	ui.OnCleanup(func() {
		if d.cancelSlow != nil {
			d.cancelSlow()
		}
	})
	ui.Show(d.slow, func() {
		ui.Row().Style(style.Position(style.Absolute), style.Bottom(40), style.Right(24), style.ZIndex(9), popupLook,
			style.Padding(6, 6, 6, 12), style.Gap(10), style.Align(style.Center)).Children(func() {
			ui.Text(msg.AddingFiles)
			ui.Button(msg.Cancel).KeepFocus().OnClick(func() {
				if state.imageCancel != nil {
					state.imageCancel()
				}
			})
		})
	})
}

// dropHighlight marks the editor while files are dragged over it.
func dropHighlight(state *editorState) {
	ui.Show(state.imageDrop.over, func() {
		ui.Box().PassThrough(true).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.ZIndex(9),
			style.Background(style.Palette.Accent.Alpha(0.04)), style.BorderWidth(2), style.BorderColor(style.Palette.Accent), style.Radius(8))
	})
}

func confirmImageDrop(doc *Document, state *editorState) {
	d := &state.imageDrop
	if d.asking == nil {
		return
	}
	choice := folderChoice(doc, state.opts)
	choice.answered = true
	choice.byContent, choice.remember = d.byContent.Peek(), d.remember.Peek()
	choice.inFolder(d.folder.Peek(), state.opts)
	if slices.ContainsFunc(d.files, func(f ImageFile) bool { return f.Data == nil && !state.inPlace(f) }) {
		choice.copy = d.link.Peek() == 0
	}
	if storeBrought(state, d.asking, choice) {
		before := doc.images
		doc.images = choice
		state.imageSettingsChanged(doc, before)
		d.open.Set(false)
	}
}

// storeBrought has the app take files as choice says, off the main thread:
// false while other files are still being added.
func storeBrought(state *editorState, b *broughtFiles, choice imageChoice) bool {
	images, links := state.imageStore, state.fileStore
	files := slices.Clone(b.files)
	folder := choice.folderOf(state.opts)
	folders := make([]string, len(files))
	for i, f := range files {
		// A pasted picture has to be put somewhere; a file is named where it
		// is, in the document's folder or when the user has it linked.
		if f.Data != nil || choice.copy && !state.inPlace(f) {
			folders[i] = folder
		}
	}
	started := beginImageLoad(state, -1, func(ctx context.Context) ([]Image, error) {
		if choice.byContent {
			for i, f := range files {
				if f.Data != nil {
					files[i].Name = contentName(f.Data)
				}
			}
		}
		return storeFiles(ctx, images, links, files, folders)
	})
	if !started {
		return false
	}
	d := &state.imageDrop
	d.adding = b
	if state.c != nil {
		d.cancelSlow = state.c.After(slowFiles, func() { d.slow.Set(true) })
	}
	if slices.ContainsFunc(folders, func(f string) bool { return f != "" }) {
		// A folder the files cannot go in is asked about again.
		state.imageFailed = func() {
			doc, before := state.doc, state.doc.images
			doc.images.remember, doc.images.pasteAtOnce = false, false
			state.imageSettingsChanged(doc, before)
		}
	}
	return true
}

// storeFiles gives the images among files to images, the others to links, each
// for its folder of folders, and returns what to insert for each, in the order
// of files. With an error it returns what was stored nonetheless.
func storeFiles(ctx context.Context, images ImageStore, links FileStore, files []ImageFile, folders []string) ([]Image, error) {
	all := make([]Image, len(files))
	var extra []Image
	var failed error
	done := make([]bool, len(files))
	for i, first := range files {
		if done[i] {
			continue
		}
		// Those of one kind and folder go together.
		picture := images != nil && isImage(first)
		var at []int
		for j := i; j < len(files); j++ {
			if !done[j] && folders[j] == folders[i] && (images != nil && isImage(files[j])) == picture {
				at, done[j] = append(at, j), true
			}
		}
		var stored []Image
		var err error
		if picture {
			group := make([]ImageFile, len(at))
			for k, j := range at {
				group[k] = files[j]
			}
			stored, err = images(ctx, group, folders[i])
		} else {
			paths := make([]string, len(at))
			for k, j := range at {
				paths[k] = files[j].Path
			}
			var linked []File
			linked, err = links(ctx, paths, folders[i])
			for _, l := range linked {
				stored = append(stored, Image{Name: l.Name, URL: l.URL, link: l != File{}})
			}
		}
		if failed == nil {
			failed = err
		}
		for k, s := range stored {
			if k < len(at) {
				all[at[k]] = s
			} else {
				extra = append(extra, s) // more than it was given
			}
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return append(all, extra...), failed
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
