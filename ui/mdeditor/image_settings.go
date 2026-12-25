package mdeditor

import "github.com/egoist/mygo/ui"

// ImageSettings are what the user chose about the images brought into a
// document, in the dialog that asks where they go or in the editor's settings.
// An app keeps them, as with its other settings of a project, and gives them
// back to the documents of that project.
type ImageSettings struct {
	// CopyDropped copies the files dropped on the editor into Folder, as pasted
	// pictures are, unless they are in the document's folder already. Otherwise
	// the document names them where they are.
	CopyDropped bool `json:"copyDropped"`
	// Folder is where pasted pictures and copied files go, as the user typed it:
	// relative to the document's folder unless absolute. Empty is the usual
	// one, Options.ImageFolder.
	Folder string `json:"folder,omitempty"`
	// NameByContent names a pasted picture by what it shows, so that one
	// pasted again is the same file.
	NameByContent bool `json:"nameByContent"`
	// AddWithoutAsking sends dropped and pasted images to Folder at once.
	AddWithoutAsking bool `json:"addWithoutAsking"`
	// PasteWithoutAsking sends pasted pictures alone to Folder at once: the
	// dialog still asks whether to copy dropped files.
	PasteWithoutAsking bool `json:"pasteWithoutAsking,omitempty"`
}

// ImageSettings returns the document's settings of images: false until the
// user chose any or SetImageSettings gave some. Call it on the UI thread.
func (d *Document) ImageSettings() (ImageSettings, bool) {
	choice := d.images
	if choice.cleared {
		choice.folder = ""
	}
	return ImageSettings{CopyDropped: choice.copy, Folder: choice.folder, NameByContent: choice.byContent, AddWithoutAsking: choice.remember, PasteWithoutAsking: choice.pasteAtOnce}, choice.answered
}

// OpenSettings asks the document's editor to open its settings, for an app
// whose toolbar is its own: the editor's own toolbar has a button for it. The
// dialog opens in the editor shown, or in one made later. Call it on the UI
// thread.
func (d *Document) OpenSettings() {
	d.settingsAsked = true
	d.askedSignal().Set(d.askedSignal().Peek() + 1)
}

// askedSignal counts the calls of OpenSettings.
func (d *Document) askedSignal() *ui.Signal[int] {
	if d.asked == nil {
		d.asked = ui.NewSignal(0)
	}
	return d.asked
}

// followAsked runs open for each request to open the settings, one made
// before there was an editor included.
func (d *Document) followAsked(open func()) {
	ui.Watch(d.askedSignal().Get, func(int, int) {
		if d.settingsAsked {
			d.settingsAsked = false
			open()
		}
	})
}

// SetImageSettings gives the document the settings of images the app kept. It
// does not call Options.OnImageSettings. Call it on the UI thread.
func (d *Document) SetImageSettings(s ImageSettings) {
	d.images = imageChoice{answered: true, copy: s.CopyDropped, cleared: s.Folder == "", folder: s.Folder, byContent: s.NameByContent, remember: s.AddWithoutAsking, pasteAtOnce: s.PasteWithoutAsking}
}

// imageSettingsChanged tells the app when the document's settings of images
// are no longer those of before.
func (state *editorState) imageSettingsChanged(doc *Document, before imageChoice) {
	if doc.images == before || state.onImageSettings == nil {
		return
	}
	if s, ok := doc.ImageSettings(); ok {
		state.onImageSettings(s)
	}
}
