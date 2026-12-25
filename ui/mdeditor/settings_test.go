package mdeditor

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func TestDocumentImagesAreWhereTheyStand(t *testing.T) {
	doc := NewDocument("# Héllo\n\n![one](a/one.png)\n\ntext ![two](two.png)![two](two.png) and $x$\n\n![three](three.png)")
	images := documentImages(doc.Text())
	if len(images) != 4 {
		t.Fatalf("%d images", len(images))
	}
	runes := []rune(doc.Text().String())
	for _, image := range images {
		if runes[image.at] != richtext.ObjectReplacement || doc.Text().AttributesAt(image.at).Attachment != image.attachment {
			t.Fatalf("%s is not at %d", image.attachment.URL, image.at)
		}
		paragraph := 0
		for _, r := range runes[:image.at] {
			if r == '\n' {
				paragraph++
			}
		}
		if paragraph != image.paragraph {
			t.Fatalf("%s is in paragraph %d, not %d", image.attachment.URL, paragraph, image.paragraph)
		}
	}
}

func TestSettingsListAndChangeImages(t *testing.T) {
	doc := NewDocument("# Title\n\n![one](assets/one.png)\n\n![two](assets/two.png)")
	doc.SetSelection(0, 0)
	var view View
	var saved []ImageSettings
	tt := ui.NewTester(func() {
		view = Editor(doc, Options{OnImageSettings: func(s ImageSettings) { saved = append(saved, s) }, ImageBase: "/notes", ImageStore: func(context.Context, []ImageFile, string) ([]Image, error) { return nil, nil }})
	}, 900, 700)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
	}
	has := func(text string) bool { _, ok := tt.Find(text); return ok }
	click("Settings")
	if !has("Images in this document (2)") || !has("assets/one.png") || !has("assets/two.png") {
		t.Fatalf("the settings do not list the images: %q", tt.Texts())
	}
	// Nothing is answered by looking.
	if doc.images.answered {
		t.Fatal("opening the settings answered the dialog of images")
	}
	click("Image folder")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("pictures")
	// The switch is at the right end of its row, after its text.
	label, ok := tt.Find("Add without asking")
	if !ok {
		t.Fatal("no switch")
	}
	tt.ClickAt(ui.Point{X: label.X + label.W + 16, Y: label.Y + label.H/2})
	if got := doc.images; got != (imageChoice{answered: true, folder: "pictures", byContent: true, remember: true, copy: true}) {
		t.Fatalf("settings gave %+v", got)
	}
	// The app is told once, when the dialog closes.
	if len(saved) != 0 {
		t.Fatalf("saved %+v while the settings are open", saved)
	}
	click("Search images")
	tt.Type("TWO")
	if has("assets/one.png") || !has("assets/two.png") {
		t.Fatalf("searching shows %q", tt.Texts())
	}
	click("Edit name and address")
	address, ok := tt.Find("Address") // its caption, left of the field
	if !ok {
		t.Fatal("no address")
	}
	tt.ClickAt(ui.Point{X: address.X + 200, Y: address.Y + address.H/2})
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("assets/second.png")
	click("Save")
	if got := doc.Markdown(); got != "# Title\n\n![one](assets/one.png)\n\n![two](assets/second.png)" {
		t.Fatalf("after editing: %q", got)
	}
	click("Search images")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	click("Delete image") // the first
	if !has("Images in this document (1)") || has("assets/one.png") {
		t.Fatalf("after deleting: %q", tt.Texts())
	}
	click("Show in document")
	if view.state.settings.open.Peek() {
		t.Fatal("the settings stayed over the image")
	}
	if want := (ImageSettings{CopyDropped: true, Folder: "pictures", NameByContent: true, AddWithoutAsking: true}); len(saved) != 1 || saved[0] != want {
		t.Fatalf("the app was told %+v", saved)
	}
	a, b := doc.Selection()
	if b-a != 1 || doc.Text().AttributesAt(a).Attachment == nil {
		t.Fatalf("selection %d-%d is not the image", a, b)
	}
	doc.Undo()
	if got := len(documentImages(doc.Text())); got != 2 {
		t.Fatalf("undo left %d images", got)
	}
	// What was set is shown again.
	click("Settings")
	if view.state.settings.folder.Peek() != "pictures" {
		t.Fatalf("the folder set is gone: %q", tt.Texts())
	}
}

// In the source an image cannot be changed or gone to, and the settings offer
// neither.
func TestSettingsInTheSourceOfferOnlyWhatWorks(t *testing.T) {
	doc := NewDocument("![one](one.png)")
	tt := ui.NewTester(func() {
		Editor(doc, Options{SourceMode: true, DownloadImage: func(Image) {}})
	}, 900, 700)
	openSource(t, tt)
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("Download image"); !ok {
		t.Fatalf("no download: %q", tt.Texts())
	}
	for _, label := range []string{"Show in document", "Edit name and address", "Replace image", "Delete image"} {
		if _, ok := tt.Find(label); ok {
			t.Fatalf("%s is offered in the source", label)
		}
	}
}

// Nothing of the text floats over a dialog.
func TestDialogsAreNotCoveredByTheSelectionsToolbar(t *testing.T) {
	doc := NewDocument("Some selected words")
	tt := ui.NewTester(func() { Editor(doc, Options{Preset: Notion}) }, 900, 700)
	tt.Frame()
	doc.SetSelection(5, 13)
	tt.Frame()
	if _, ok := tt.Find("Selection formatting"); !ok {
		t.Fatalf("no toolbar for the selection: %q", tt.Texts())
	}
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("Selection formatting"); ok {
		t.Fatal("the selection's toolbar floats over the settings")
	}
}

// Settings the app kept send a drop where they say.
func TestImageSettingsGivenBack(t *testing.T) {
	doc := NewDocument("")
	if _, ok := doc.ImageSettings(); ok {
		t.Fatal("a new document has settings")
	}
	for _, s := range []ImageSettings{{Folder: "pictures", AddWithoutAsking: true}, {NameByContent: true}} {
		doc.SetImageSettings(s)
		if got, ok := doc.ImageSettings(); !ok || got != s {
			t.Fatalf("gave %+v, got %+v", s, got)
		}
	}
}

// The handles beside the text do not follow a pointer over a dialog.
func TestDialogsHideTheBlockHandles(t *testing.T) {
	doc := NewDocument("One\n\nTwo\n\nThree")
	tt := ui.NewTester(func() { Editor(doc, Options{Preset: Notion}) }, 900, 700)
	tt.Frame()
	if _, ok := tt.Find("Block menu and drag"); !ok {
		t.Fatalf("no handles: %q", tt.Texts())
	}
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.MoveTo(ui.Point{X: 60, Y: 150})
	if _, ok := tt.Find("Block menu and drag"); ok {
		t.Fatal("the handles are beside the dialog")
	}
	if err := tt.Click("Done"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("Block menu and drag"); !ok {
		t.Fatal("the handles did not come back")
	}
}

func TestOpenSettingsFromOutsideTheEditor(t *testing.T) {
	doc := NewDocument("# Title\n\n![one](assets/one.png)")
	tt := ui.NewTester(func() {
		// An app with its own toolbar: the editor has none.
		Editor(doc, Options{ImageBase: "/notes", ImageStore: func(context.Context, []ImageFile, string) ([]Image, error) { return nil, nil }})
	}, 900, 700)
	has := func(text string) bool { _, ok := tt.Find(text); return ok }
	if has("Images in this document (1)") {
		t.Fatal("the settings are open before they were asked for")
	}
	doc.OpenSettings()
	tt.Frame()
	tt.Frame()
	if !has("Images in this document (1)") || !has("assets/one.png") {
		t.Fatalf("the settings did not open: %q", tt.Texts())
	}
	if doc.settingsAsked {
		t.Fatal("the request stays after it was answered")
	}
	if err := tt.Click("Done"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if has("Images in this document (1)") {
		t.Fatal("the settings stay open after Done")
	}
}
