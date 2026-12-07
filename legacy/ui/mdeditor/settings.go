package mdeditor

import (
	"fmt"
	"path"
	"strings"

	"github.com/egoist/mygo/legacy/ui"
	"github.com/egoist/mygo/legacy/ui/richtext"
)

// settingsDialog is the editor's settings: where images go, and the images of
// the document.
type settingsDialog struct {
	open bool
	// before are the document's settings of images as the dialog opened.
	before imageChoice
	folder string
	query  string
	list   ui.ListState
	// images are those of the document of version, counted while the dialog
	// is open and again only when the text changed.
	images  []documentImage
	version uint64
	counted bool
	// editing is the image whose name and address are being changed.
	editing       *richtext.Attachment
	name, address string
}

// documentImage is an image of the document and where it stands.
type documentImage struct {
	at, paragraph int
	attachment    *richtext.Attachment
}

const (
	settingsWidth    = 520
	settingsRow      = 52
	settingsBar      = 12  // the room of the scroll bar beside the controls
	settingsListRows = 4.5 // before the list scrolls, with a half to show it does
)

func openSettings(doc *Document, state *editorState) {
	state.settings = settingsDialog{open: true, before: doc.images}
	state.services.Invalidate()
}

func documentImages(text richtext.Text) (images []documentImage) {
	paragraph := 0
	for at, run := range text.Runs(0, text.Len()) {
		if a := run.Attributes.Attachment; a != nil && a.Kind == richtext.ImageObject {
			i := at
			for _, r := range run.Text {
				if r == richtext.ObjectReplacement {
					images = append(images, documentImage{at: i, paragraph: paragraph, attachment: a})
				}
				if r == '\n' {
					paragraph++
				}
				i++
			}
			continue
		}
		paragraph += strings.Count(run.Text, "\n")
	}
	return images
}

// title is what an image is listed as: its name, else its file's.
func (d documentImage) title(msg *Messages) string {
	if d.attachment.Name != "" {
		return d.attachment.Name
	}
	if d.attachment.URL != "" {
		return path.Base(d.attachment.URL)
	}
	return msg.UnnamedImage
}

func buildSettings(c *ui.Context, doc *Document, state *editorState, opts Options) {
	s := &state.settings
	if !s.open {
		return
	}
	msg := state.m()
	source := state.source != nil || state.sourceLoading
	if rich := doc.Rich(); !s.counted || s.version != rich.Version() {
		s.images, s.version, s.counted = documentImages(doc.Text()), rich.Version(), true
	}
	ui.Modal(c, &s.open, func() {
		ui.Text(c, msg.Settings).FontSize(18).Bold()
		// A window too low for it all scrolls what is between the title and
		// the button that closes.
		ui.Scroll(c).Width(settingsWidth+settingsBar).Padding(0, settingsBar, 0, 0).Shrink(1).MinHeight(0).Gap(14).Children(func() {
			if (state.imageStore != nil || state.fileStore != nil) && !opts.ReadOnly {
				buildFolderSettings(c, doc, state, opts)
				ui.Box(c).Height(1).FillWidth().Background(c.Theme().Border)
			}
			buildImageList(c, doc, state, opts.ReadOnly || source, source)
		})
		ui.Row(c).Justify(ui.End).Children(func() {
			if ui.PrimaryButton(c, msg.Done).Clicked() {
				s.open = false
			}
		})
	})
	if !s.open {
		state.imageSettingsChanged(doc, s.before)
		state.settings = settingsDialog{}
	}
}

// buildFolderSettings shows what the dialog of dropped images asked, to be
// changed at any time.
func buildFolderSettings(c *ui.Context, doc *Document, state *editorState, opts Options) {
	s, msg := &state.settings, state.m()
	choice := doc.images
	if !choice.answered {
		choice = imageChoice{folder: defaultImageFolder(opts), byContent: true}
	}
	if s.folder == "" && !choice.cleared {
		s.folder = choice.folder
	}
	changed := false
	ui.Column(c).Gap(4).Children(func() {
		ui.Text(c, msg.ImageFolder).Bold()
		input := ui.TextInput(c, &s.folder).Label(msg.ImageFolder).FillWidth().Placeholder(defaultImageFolder(opts))
		changed = input.Changed()
		ui.Text(c, msg.FolderNote).FontSize(12).TextColor(c.Theme().TextMuted)
	})
	option := func(label string, on *bool) {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).Grow(1)
			changed = ui.Switch(c, on).Label(label).Changed() || changed
		})
	}
	option(msg.CopyDropped, &choice.copy)
	option(msg.NameByContent, &choice.byContent)
	option(msg.AddWithoutAsking, &choice.remember)
	if changed {
		choice.answered = true
		choice.folder = strings.TrimSpace(s.folder)
		// An emptied field proposes the usual folder, and stays empty to be
		// typed in.
		choice.cleared = choice.folder == ""
		if choice.cleared {
			choice.folder = defaultImageFolder(opts)
		}
		doc.images = choice
		state.services.Invalidate()
	}
}

func buildImageList(c *ui.Context, doc *Document, state *editorState, locked, source bool) {
	s, msg := &state.settings, state.m()
	muted := c.Theme().TextMuted
	ui.Text(c, fmt.Sprintf(msg.DocumentImages, len(s.images))).Bold()
	if len(s.images) == 0 {
		ui.Text(c, msg.NoImages).TextColor(muted)
		return
	}
	// The image being edited takes the list's place.
	if s.editing != nil {
		for _, image := range s.images {
			if image.attachment == s.editing && !locked {
				buildImageRow(c, doc, state, image, locked, source)
				buildImageForm(c, doc, state, image.at)
				return
			}
		}
		s.editing = nil
	}
	ui.TextInput(c, &s.query).Label(msg.SearchImages).Placeholder(msg.SearchImages).FillWidth()
	shown := s.images
	if q := strings.ToLower(strings.TrimSpace(s.query)); q != "" {
		shown = nil
		for _, image := range s.images {
			if strings.Contains(strings.ToLower(image.title(msg)+"\n"+image.attachment.URL), q) {
				shown = append(shown, image)
			}
		}
	}
	if len(shown) == 0 {
		ui.Text(c, msg.NoMatches).TextColor(muted)
	} else {
		height := min(float32(len(shown)), settingsListRows) * settingsRow
		ui.List(c, &s.list, len(shown), func(i int) {
			buildImageRow(c, doc, state, shown[i], locked, source)
		}).Height(height).FillWidth()
	}
}

// buildImageForm changes the name and the address of the image at rune at.
func buildImageForm(c *ui.Context, doc *Document, state *editorState, at int) {
	s, msg := &state.settings, state.m()
	ui.Column(c).Gap(6).Padding(10).Radius(c.Theme().Radius).Border(1, c.Theme().Border).Children(func() {
		save := false
		field := func(label string, value *string) {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).Width(70)
				save = ui.TextInput(c, value).Label(label).Grow(1).Submitted() || save
			})
		}
		field(msg.ImageName, &s.name)
		field(msg.ImageAddress, &s.address)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, msg.Cancel).Clicked() {
				s.editing = nil
			}
			save = ui.Button(c, msg.Save).Clicked() || save
		})
		if save && s.editing != nil {
			describeImage(doc, at, strings.TrimSpace(s.name), strings.TrimSpace(s.address))
			s.editing = nil
			state.services.Invalidate()
		}
	})
}

func buildImageRow(c *ui.Context, doc *Document, state *editorState, image documentImage, locked, source bool) {
	s, msg := &state.settings, state.m()
	a := image.attachment
	icons := toolbarIcons()
	row := ui.Row(c).Height(settingsRow).FillWidth().Gap(8).Padding(0, settingsBar, 0, 0).AlignItems(ui.Center)
	// The row's buttons show under the pointer, and while the keyboard is
	// among them; a screen without a hovering pointer shows them always.
	shown := row.Hovered() || row.FocusWithin() || !c.Preferences().Hover()
	row.Children(func() {
		thumb := ui.Box(c).Size(40, 40).Shrink(0).Radius(4).Clip().Background(c.Theme().Surface)
		switch {
		case a.Draw != nil:
			thumb.Draw(a.Draw)
		case a.Image != nil:
			thumb.Children(func() { ui.Image(c, a.Image).Size(40, 40).Fit(ui.Cover) })
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, image.title(msg)).SingleLine()
			ui.Text(c, a.URL).SingleLine().FontSize(12).TextColor(c.Theme().TextMuted)
		})
		actions := ui.Row(c).Gap(8).Shrink(0).AlignItems(ui.Center)
		if !shown {
			// Unseen, they keep their room, so that the text does not move.
			actions.Opacity(0)
		}
		actions.Children(func() {
			// What cannot be done here, in the source, a read-only editor or an
			// app without the means, has no button.
			if !source && iconButton(c, icons.locate, msg.ShowInDocument, false).Clicked() {
				doc.SetSelection(image.at, image.at+1)
				doc.GlideToParagraph(image.paragraph, ui.ScrollCenter)
				s.open = false
				state.services.Invalidate()
			}
			if !locked && iconButton(c, icons.edit, msg.EditImage, false).Clicked() {
				s.editing, s.name, s.address = a, a.Name, a.URL
				state.services.Invalidate()
			}
			if !locked && state.imagePicker != nil && iconButton(c, icons.replace, msg.ReplaceImage, state.imageLoading).Clicked() {
				if startImageReplacement(state, image.at) {
					state.imageReplaceOriginal = a
				}
			}
			if state.downloadImage != nil && iconButton(c, icons.download, msg.DownloadImage, false).Clicked() {
				state.downloadImage(Image{Name: a.Name, URL: a.URL, Source: a.Image, Width: a.Width, Height: a.Height, Draw: a.Draw})
			}
			if !locked && iconButton(c, icons.trash, msg.DeleteImage, false).Clicked() {
				deleteImage(doc, image.at)
				state.services.Invalidate()
			}
		})
	})
}

// describeImage changes the name and the address of the image at rune at, in
// one undo step. At another address it is another picture: what was loaded is
// dropped, for the app to load what is there.
func describeImage(doc *Document, at int, name, address string) {
	attrs := doc.Text().AttributesAt(at)
	old := attrs.Attachment
	if old == nil || old.Name == name && old.URL == address {
		return
	}
	changed := *old
	changed.Name, changed.URL = name, address
	if old.URL != address {
		changed.Image, changed.Draw, changed.Data = nil, nil, nil
	}
	attrs.Attachment = &changed
	anchor, caret := doc.Selection()
	doc.Edit(func(e *richtext.Edit) {
		e.ReplaceString(at, at+1, string(richtext.ObjectReplacement), attrs)
		e.Select(anchor, caret)
	})
}
