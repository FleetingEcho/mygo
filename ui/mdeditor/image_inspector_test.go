package mdeditor

import (
	"context"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// focusText gives the editor the keyboard, as a click in it does, and puts
// the caret back at the start, next to the picture there.
func focusText(tt *ui.Tester, doc *Document) {
	tt.ClickAt(ui.Point{X: 450, Y: 450})
	doc.SetSelection(0, 0)
	tt.Frame()
}

func TestScrollFromTheMarginBesideAnImage(t *testing.T) {
	doc := NewDocument(strings.Repeat("A paragraph to scroll through.\n\n", 60))
	doc.SetSelection(0, 0)
	insertBlockImage(doc, &richtext.Attachment{Name: "Preview", Width: 240, Height: 160})
	doc.SetSelection(0, 0)
	var bounds ui.Rect
	tt := ui.NewTester(func() {
		trackBounds(&bounds, Editor(doc, Options{Preset: Notion}))
	}, 900, 600)
	tt.Frame() // what is beside the text shows once it is measured
	focusText(tt, doc)
	handle, ok := tt.Find("Resize image left")
	if !ok {
		t.Fatal("image resize handle is not visible")
	}
	y := handle.Y + handle.H/2
	tt.Scroll(ui.Point{X: handle.X + handle.W/2, Y: y}, 0, 650)
	if first := doc.VisibleParagraphs()[0]; first.Index == 0 {
		t.Fatal("scrolling over the image handle did not move the document")
	}
	tt.Scroll(ui.Point{X: bounds.X - 75, Y: y}, 0, -650)
	if first := doc.VisibleParagraphs()[0]; first.Index != 0 {
		t.Fatalf("scrolling in the left margin left the document at paragraph %d", first.Index)
	}
}

func newImageInspectorTester(t *testing.T, picker ImagePicker, painted ...*ui.Rect) (*Document, *ui.Tester, View) {
	t.Helper()
	doc := NewDocument("")
	insertBlockImage(doc, &richtext.Attachment{Name: "old.png", Width: 200, Height: 100, Draw: func(p *ui.Painter, r ui.Rect) {
		if len(painted) > 0 {
			*painted[0] = r
		}
		p.Fill(r, style.RGB(80, 120, 180), 4)
	}})
	doc.SetSelection(0, 0)
	var view View
	tt := ui.NewTester(func() {
		view = Editor(doc, Options{Preset: Notion, ImagePicker: picker})
	}, 900, 600)
	tt.Frame() // what is beside the text shows once it is measured
	focusText(tt, doc)
	return doc, tt, view
}

func TestImageInspectorUsesPaintedImageGeometry(t *testing.T) {
	var painted ui.Rect
	_, tt, _ := newImageInspectorTester(t, nil, &painted)
	if painted.W != 200 || painted.H != 100 {
		t.Fatalf("painted image rect = %+v", painted)
	}
	left, leftOK := tt.Find("Resize image left")
	right, rightOK := tt.Find("Resize image right")
	if !leftOK || !rightOK {
		t.Fatalf("resize handles missing: left %v, right %v", leftOK, rightOK)
	}
	if left.X != painted.X-5 || right.X != painted.X+painted.W-3 {
		t.Fatalf("handles at %v and %v, painted image %+v", left.X, right.X, painted)
	}
	if left.W != 4 || right.W != 4 {
		t.Fatalf("resize handle widths = %v and %v, want 4", left.W, right.W)
	}
}

func TestImageResizeBySideHandleAndUndo(t *testing.T) {
	var painted ui.Rect
	doc, tt, _ := newImageInspectorTester(t, nil, &painted)
	before := doc.Text()
	rect, ok := tt.Find("Resize image right")
	if !ok {
		t.Fatal("right resize handle is not visible")
	}
	x, y := rect.X+rect.W/2, rect.Y+rect.H/2
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.MoveTo(ui.Point{X: x + 60, Y: y})
	tt.Frame() // the handles follow the picture as measured
	right, _ := tt.Find("Resize image right")
	if painted.W != 260 || painted.H != 130 || right.X != painted.X+painted.W-3 {
		t.Fatalf("drag preview = %+v, right handle = %+v", painted, right)
	}
	if !doc.Text().Same(before) {
		t.Fatal("drag changed the document before release")
	}
	tt.Release(ui.Point{X: x + 60, Y: y})
	tt.Frame()
	after := doc.Text().AttributesAt(0).Attachment
	if after == nil || after.Width != 260 || after.Height != 130 {
		t.Fatalf("resized attachment = %+v", after)
	}
	// Markdown has no sizes: a picture the user sized is written as HTML, and
	// reads back at that size; at its original size it is Markdown again.
	written := doc.Markdown()
	again := NewDocument(written).Text().AttributesAt(0).Attachment
	if !strings.Contains(written, `width="260" height="130"`) || again == nil || again.Width != 260 {
		t.Fatalf("Markdown of the resized picture = %q", written)
	}
	resizeImage(doc, 0, ui.Point{})
	if got := doc.Markdown(); strings.Contains(got, "<img") {
		t.Fatalf("Markdown at the original size = %q", got)
	}
	doc.Undo()
	doc.Undo()
	if doc.Text().AttributesAt(0).Attachment.Width != before.AttributesAt(0).Attachment.Width {
		t.Fatal("one Undo did not restore the original image size")
	}
}

func TestImageResizeCancelKeepsCenteredImageInPlace(t *testing.T) {
	var painted ui.Rect
	doc, tt, _ := newImageInspectorTester(t, nil, &painted)
	if err := tt.Click("Align image center"); err != nil {
		t.Fatal(err)
	}
	original, before := painted, doc.Text()
	left, ok := tt.Find("Resize image left")
	if !ok {
		t.Fatal("image has no left resize handle")
	}
	x, y := left.X+left.W/2, left.Y+left.H/2
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.MoveTo(ui.Point{X: x - 40, Y: y})
	if painted.W != 240 || painted.H != 120 || painted.X+painted.W/2 != original.X+original.W/2 {
		t.Fatalf("centered preview = %+v, original was %+v", painted, original)
	}
	tt.CancelPress()
	if painted != original || !doc.Text().Same(before) {
		t.Fatalf("cancel left a resized image: %+v, want %+v", painted, original)
	}
}

func TestImageReplaceAndDelete(t *testing.T) {
	doc, tt, _ := newImageInspectorTester(t, func(context.Context) (Image, error) {
		return Image{Name: "new.png", Width: 120, Height: 80, Draw: func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, style.RGB(200, 40, 80), 4)
		}}, nil
	})
	if err := tt.Click("Replace image"); err != nil {
		t.Fatal(err)
	}
	wait.Until(t, "replacement image", func() bool {
		tt.Frame()
		return doc.Text().AttributesAt(0).Attachment.Name == "new.png"
	})
	tt.Frame()
	attachment := doc.Text().AttributesAt(0).Attachment
	if attachment == nil || attachment.Name != "new.png" || attachment.Width != 120 || attachment.Height != 80 {
		t.Fatalf("replacement = %+v", attachment)
	}
	if err := tt.Click("Align image center"); err != nil {
		t.Fatal(err)
	}
	if got := doc.Text().ParagraphStyleAt(0).Align; got != richtext.AlignCenter {
		t.Fatalf("image alignment = %v", got)
	}
	if err := tt.Click("Delete image"); err != nil {
		t.Fatal(err)
	}
	if doc.Text().AttributesAt(0).Attachment != nil {
		t.Fatal("Delete left the attachment")
	}
	doc.Undo()
	if got := doc.Text().AttributesAt(0).Attachment; got == nil || got.Name != "new.png" {
		t.Fatalf("Delete Undo did not restore the replacement: %+v", got)
	}
}

// The inspector's Download hands the selected image to the app, which saves it;
// without a callback the button is off.
func TestImageDownloadGivesTheImageToTheApp(t *testing.T) {
	doc := NewDocument("")
	insertBlockImage(doc, &richtext.Attachment{Name: "old", URL: "assets/old.png", Width: 200, Height: 100, Draw: func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, style.RGB(80, 120, 180), 4)
	}})
	doc.SetSelection(0, 0)
	var got []Image
	enabled := true
	tt := ui.NewTester(func() {
		options := Options{Preset: Notion}
		if enabled {
			options.DownloadImage = func(image Image) { got = append(got, image) }
		}
		Editor(doc, options)
	}, 900, 600)
	tt.Frame() // what is beside the text shows once it is measured
	focusText(tt, doc)
	if err := tt.Click("Download image"); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "old" || got[0].URL != "assets/old.png" || got[0].Width != 200 {
		t.Fatalf("the app was given %+v", got)
	}
	// Options are read once: an editor without DownloadImage has the button
	// disabled.
	enabled = false
	other := ui.NewTester(func() { Editor(doc, Options{Preset: Notion}) }, 900, 600)
	other.Frame()
	focusText(other, doc)
	_ = other.Click("Download image")
	if len(got) != 1 {
		t.Fatalf("a disabled Download button called the app: %+v", got)
	}
}

// The frame of a selected picture is cut where the text is, as the picture.
func TestSelectedImageFrameStaysInTheText(t *testing.T) {
	doc := NewDocument(strings.Repeat("A paragraph to scroll through.\n\n", 40))
	doc.SetSelection(0, 0)
	insertBlockImage(doc, &richtext.Attachment{Name: "Preview", Width: 240, Height: 300})
	doc.SetSelection(0, 0)
	var view View
	var text ui.Rect
	tt := ui.NewTester(func() {
		view = Editor(doc, Options{Preset: Notion})
		trackBounds(&text, view)
	}, 900, 600)
	tt.Frame() // what is beside the text shows once it is measured
	focusText(tt, doc)
	r, ok := doc.AttachmentRect(0)
	if !ok {
		t.Fatal("no picture")
	}
	// The middle of the frame's left side, a little above the text, before
	// and after the picture is scrolled up past it.
	x, y := int(text.X+r.X-1), int(text.Y-10)
	if y < 0 {
		t.Fatalf("no room above the text: %+v", text)
	}
	before := tt.Image().At(x, y)
	doc.ScrollBy(r.Y + 120)
	tt.Frame()
	if moved, ok := doc.AttachmentRect(0); !ok || moved.Y > -100 {
		t.Fatalf("the picture did not scroll up: %+v", moved)
	}
	if _, ok := tt.Find("Resize image left"); !ok {
		t.Fatalf("the picture lost its selection: %q", tt.Texts())
	}
	if got := tt.Image().At(x, y); got != before {
		t.Fatalf("the frame shows above the text: %v over %v", got, before)
	}
}

// A document that opens with a picture first shows no frame and toolbar on it
// before the user has touched the editor: the caret at the start is not a
// choice of the picture.
func TestImageToolbarWaitsForTheUser(t *testing.T) {
	doc := NewDocument("")
	insertBlockImage(doc, &richtext.Attachment{Name: "old.png", Width: 200, Height: 100, Draw: func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, style.RGB(80, 120, 180), 4)
	}})
	doc.SetSelection(0, 0)
	tt := ui.NewTester(func() { Editor(doc, Options{Preset: Notion}) }, 900, 600)
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("Align image center"); ok {
		t.Fatal("the toolbar shows on a picture nobody chose")
	}
	focusText(tt, doc)
	if _, ok := tt.Find("Align image center"); !ok {
		t.Fatal("the toolbar is gone with the caret next to the picture in the editor")
	}
}
