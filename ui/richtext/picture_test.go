package richtext

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
)

// An image without a picture shows the one the app has for it, in its size,
// in a line and in a cell of a table, and the document stays as it is.
func TestPictureOfTheApp(t *testing.T) {
	red := image.NewRGBA(image.Rect(0, 0, 120, 60))
	for i := range red.Pix {
		red.Pix[i] = 255
		if i%4 == 1 || i%4 == 2 {
			red.Pix[i] = 0
		}
	}
	doc := NewDocument(ParseMarkdown("![a](a.png)\n\n| x | y |\n| --- | --- |\n| ![b](b.png) | 2 |"))
	var there ui.ImageSource
	version := ui.NewSignal(0).OwnedWrite()
	asked := map[string]bool{}
	tt := ui.NewTester(func() {
		Editor(doc, EditorOptions{PictureVersion: version.Get, Picture: func(at *Attachment) (ui.ImageSource, float32, float32) {
			asked[at.URL] = true
			if there == nil {
				return nil, 200, 30
			}
			return there, 120, 60
		}})
	}, 600, 400)
	tt.Frame()
	if r, ok := doc.AttachmentRect(0); !ok || r.W != 200 || r.H != 30 {
		t.Fatalf("waiting: %+v", r)
	}
	edits := doc.Version()
	there = ui.NewBitmap(red)
	version.Set(1)
	tt.Frame()
	tt.Frame()
	r, ok := doc.AttachmentRect(0)
	if !ok || r.W != 120 || r.H != 60 {
		t.Fatalf("there: %+v", r)
	}
	if c := tt.Image().RGBAAt(int(r.X+r.W/2), int(r.Y+r.H/2)); c != (color.RGBA{255, 0, 0, 255}) {
		t.Errorf("drawn %v", c)
	}
	if !asked["b.png"] {
		t.Error("the picture in a cell is not asked for")
	}
	if doc.Version() != edits || doc.CanUndo() {
		t.Error("showing a picture edited the document")
	}
}
