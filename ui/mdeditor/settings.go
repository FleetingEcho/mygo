package mdeditor

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// settingsDialog is the editor's settings: where images go, and the images of
// the document.
type settingsDialog struct {
	open *ui.Signal[bool]
	// before are the document's settings of images as the dialog opened.
	before imageChoice
	folder *ui.Signal[string]
	query  *ui.Signal[string]
	// copy, byContent and remember are its switches.
	copy, byContent, remember *ui.Signal[bool]
	// editing is the image whose name and address are being changed.
	editing       *ui.Signal[*richtext.Attachment]
	name, address *ui.Signal[string]
}

func (s *settingsDialog) init() {
	s.open = ui.NewSignal(false).OwnedWrite()
	s.folder = ui.NewSignal("").OwnedWrite()
	s.query = ui.NewSignal("").OwnedWrite()
	s.copy = ui.NewSignal(false).OwnedWrite()
	s.byContent = ui.NewSignal(false).OwnedWrite()
	s.remember = ui.NewSignal(false).OwnedWrite()
	s.editing = ui.NewSignal[*richtext.Attachment](nil).OwnedWrite()
	s.name = ui.NewSignal("").OwnedWrite()
	s.address = ui.NewSignal("").OwnedWrite()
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

// folderChoice is what the settings show: what the user answered, or else
// what the dialog of dropped images would propose.
func folderChoice(doc *Document, opts Options) imageChoice {
	if !doc.images.answered {
		return imageChoice{cleared: true, folder: defaultImageFolder(opts), byContent: true, copy: true}
	}
	return doc.images
}

func openSettings(doc *Document, state *editorState) {
	s := &state.settings
	choice := folderChoice(doc, state.opts)
	folder := choice.folder
	if choice.cleared && doc.images.answered {
		folder = ""
	}
	s.before = doc.images
	s.folder.Set(folder)
	s.query.Set("")
	s.copy.Set(choice.copy)
	s.byContent.Set(choice.byContent)
	s.remember.Set(choice.remember)
	s.editing.Set(nil)
	s.open.Set(true)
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

func buildSettings(doc *Document, state *editorState, opts Options) {
	s := &state.settings
	// However the dialog closes, the app hears what changed.
	ui.Watch(s.open.Get, func(open, was bool) {
		if was && !open {
			state.imageSettingsChanged(doc, s.before)
		}
	})
	ui.Dialog(s.open, func(panel ui.Element) {
		msg := state.m()
		source := state.mode() != modeText
		ui.Text(msg.Settings).Style(style.FontSize(18), style.FontWeight(style.Bold))
		// A window too low for it all scrolls what is between the title and
		// the button that closes.
		ui.ScrollView().Style(style.Width(settingsWidth+settingsBar), style.Padding(0, settingsBar, 0, 0), style.Shrink(1), style.MinHeight(0), style.Gap(14), style.Align(style.Stretch)).Children(func() {
			if !source {
				ui.Row().Style(style.Gap(16)).Children(func() {
					ui.Switch(doc.focusMode, msg.FocusMode)
					if !opts.ReadOnly {
						ui.Switch(doc.typewriterMode, msg.TypewriterMode)
					}
				})
				if state.spelling.checker != nil {
					ui.Switch(doc.spelling, msg.CheckSpelling).OnChange(func() {
						if opts.OnSpelling != nil {
							opts.OnSpelling(doc.spelling.Peek())
						}
					})
				}
				rule()
			}
			if (state.imageStore != nil || state.fileStore != nil) && !opts.ReadOnly {
				buildFolderSettings(doc, state, opts)
				rule()
			}
			buildImageList(doc, state, opts.ReadOnly || source, source)
		})
		ui.Row().Style(style.Justify(style.End)).Children(func() {
			ui.PrimaryButton(msg.Done).OnClick(func() { s.open.Set(false) })
		})
	})
}

// buildFolderSettings shows what the dialog of dropped images asked, to be
// changed at any time.
func buildFolderSettings(doc *Document, state *editorState, opts Options) {
	s, msg := &state.settings, state.m()
	opts = state.opts // the document may have been saved since
	changed := func() {
		choice := folderChoice(doc, opts)
		choice.answered = true
		choice.copy, choice.byContent, choice.remember = s.copy.Peek(), s.byContent.Peek(), s.remember.Peek()
		// An emptied field proposes the usual folder, and stays empty to be
		// typed in.
		choice.inFolder(s.folder.Peek(), opts)
		doc.images = choice
		state.invalidate()
	}
	ui.Column().Style(style.Gap(4), style.Align(style.Stretch)).Children(func() {
		ui.Text(msg.ImageFolder).Style(style.FontWeight(style.Bold))
		ui.TextInput(s.folder).Placeholder(defaultImageFolder(opts)).OnChange(changed).Label(msg.ImageFolder)
		ui.Text(msg.FolderNote).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	})
	option := func(label string, on *ui.Signal[bool]) {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text(label).Style(style.Grow(1))
			ui.Switch(on, "").Label(label).OnChange(changed)
		})
	}
	option(msg.CopyDropped, s.copy)
	option(msg.NameByContent, s.byContent)
	option(msg.AddWithoutAsking, s.remember)
}

func buildImageList(doc *Document, state *editorState, locked, source bool) {
	s, msg := &state.settings, state.m()
	muted := style.TextColor(style.Palette.TextMuted)
	images := ui.NewMemoFunc(func() []documentImage { return documentImages(doc.Text()) }, slices.Equal[[]documentImage])
	ui.Text(func() string { return fmt.Sprintf(msg.DocumentImages, len(images.Get())) }).Style(style.FontWeight(style.Bold))
	// The image being edited takes the list's place.
	edited := ui.NewMemo(func() documentImage {
		editing := s.editing.Get()
		for _, image := range images.Get() {
			if image.attachment == editing && !locked {
				return image
			}
		}
		return documentImage{}
	})
	ui.Show(func() bool { return len(images.Get()) == 0 }, func() { ui.Text(msg.NoImages).Style(muted) })
	ui.DynamicOn(edited.Get, func(image documentImage) {
		if image.attachment == nil {
			return
		}
		buildImageRow(doc, state, image, locked, source)
		buildImageForm(doc, state, image.at)
	})
	shown := ui.NewMemoFunc(func() []documentImage {
		q := strings.ToLower(strings.TrimSpace(s.query.Get()))
		if q == "" {
			return images.Get()
		}
		var out []documentImage
		for _, image := range images.Get() {
			if strings.Contains(strings.ToLower(image.title(msg)+"\n"+image.attachment.URL), q) {
				out = append(out, image)
			}
		}
		return out
	}, slices.Equal[[]documentImage])
	listed := func() bool { return len(images.Get()) > 0 && edited.Get().attachment == nil }
	ui.Show(listed, func() {
		ui.TextInput(s.query).Placeholder(msg.SearchImages).Label(msg.SearchImages)
		ui.Show(func() bool { return len(shown.Get()) == 0 }, func() { ui.Text(msg.NoMatches).Style(muted) })
		height := func() float32 { return min(float32(len(shown.Get())), settingsListRows) * settingsRow }
		ui.ScrollView().Style(style.Height(height), style.NoShrink(true), style.Align(style.Stretch)).Children(func() {
			ui.Dynamic(func() {
				for _, image := range shown.Get() {
					buildImageRow(doc, state, image, locked, source)
				}
			})
		})
	})
}

// buildImageForm changes the name and the address of the image at rune at.
func buildImageForm(doc *Document, state *editorState, at int) {
	s, msg := &state.settings, state.m()
	save := func() {
		if s.editing.Peek() == nil {
			return
		}
		describeImage(doc, at, strings.TrimSpace(s.name.Peek()), strings.TrimSpace(s.address.Peek()))
		s.editing.Set(nil)
	}
	ui.Column().Style(style.Gap(6), style.Padding(10), style.Radius(8), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Align(style.Stretch)).Children(func() {
		field := func(label string, value *ui.Signal[string]) {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Text(label).Style(style.Width(70))
				ui.TextInput(value).OnSubmit(save).Style(style.Grow(1)).Label(label)
			})
		}
		field(msg.ImageName, s.name)
		field(msg.ImageAddress, s.address)
		ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
			ui.Button(msg.Cancel).OnClick(func() { s.editing.Set(nil) })
			ui.Button(msg.Save).OnClick(save)
		})
	})
}

func buildImageRow(doc *Document, state *editorState, image documentImage, locked, source bool) {
	s, msg := &state.settings, state.m()
	a := image.attachment
	icons := toolbarIcons()
	row := ui.Row().Group().Style(style.Height(settingsRow), style.NoShrink(true), style.Gap(8), style.Padding(0, settingsBar, 0, 0), style.Align(style.Center))
	row.Children(func() {
		thumb := ui.Box().Style(style.Width(40), style.Height(40), style.NoShrink(true), style.Radius(4), style.Overflow(style.Clip), style.Background(style.Palette.Surface))
		switch {
		case a.Draw != nil:
			thumb.Draw(a.Draw)
		case a.Image != nil:
			thumb.Draw(func(p *ui.Painter, r ui.Rect) { p.Image(a.Image, r, ui.Cover) })
		}
		if state.loads(a) {
			// Read as the row shows: drawn once it is there.
			thumb.Draw(func(p *ui.Painter, r ui.Rect) {
				if src := state.withPicture(a).Image; src != nil {
					p.Image(src, r, ui.Cover)
				}
			})
			ui.Watch(state.loader.version.Get, func(int, int) { thumb.Repaint() })
		}
		if state.previewable(a) {
			thumb.Label(msg.PreviewImage).Style(style.Cursor(style.CursorPointer)).OnClick(func() { state.openPreview(image.at) })
		}
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(image.title(msg)).Style(style.SingleLine(true))
			ui.Text(a.URL).Style(style.SingleLine(true), style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		})
		actions := ui.Row().Style(style.Gap(8), style.NoShrink(true), style.Align(style.Center))
		// The row's buttons show under the pointer, and while the keyboard is
		// among them; a screen without a hovering pointer shows them always.
		// Unseen, they keep their room, so that the text does not move.
		if ui.Untrack(state.c.Preferences).Hover() {
			actions.Style(style.Opacity(0), style.GroupHover(style.Opacity(1)), style.GroupFocusWithin(style.Opacity(1)))
		}
		actions.Children(func() {
			// What cannot be done here, in the source, a read-only editor or an
			// app without the means, has no button.
			if !source {
				iconButton(icons.locate, msg.ShowInDocument).OnClick(func() {
					s.open.Set(false)
					state.rememberJump()
					doc.SetSelection(image.at, image.at+1)
					doc.GlideToParagraph(image.paragraph, style.Center)
				})
			}
			if !locked {
				iconButton(icons.edit, msg.EditImage).OnClick(func() {
					s.name.Set(a.Name)
					s.address.Set(a.URL)
					s.editing.Set(a)
				})
			}
			if !locked && state.imagePicker != nil {
				iconButton(icons.replace, msg.ReplaceImage).
					Disabled(func() bool { state.follow(); return state.imageLoading }).
					OnClick(func() {
						if startImageReplacement(state, image.at) {
							state.imageReplaceOriginal = a
						}
					})
			}
			if state.downloadImage != nil {
				iconButton(icons.download, msg.DownloadImage).OnClick(func() {
					state.downloadImage(Image{Name: a.Name, URL: a.URL, Source: state.withPicture(a).Image, Width: a.Width, Height: a.Height, Draw: a.Draw})
				})
			}
			if !locked {
				iconButton(icons.trash, msg.DeleteImage).OnClick(func() { deleteImage(doc, image.at) })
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
