package mdeditor

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// TestLocalLinksAreTheAppsToOpen clicks a link to a file and a picture within
// one: the text's goes to the app, the picture is selected.
func TestLocalLinksAreTheAppsToOpen(t *testing.T) {
	doc := NewDocument("[archive](assets/a.zip)\n\n[![pic](p.png)](other.md)\n\nend")
	text := doc.Text()
	picture := *text.AttributesAt(8).Attachment
	picture.Width, picture.Height = 200, 100
	picture.Draw = func(p *ui.Painter, r ui.Rect) { p.Fill(r, ui.RGB(1, 2, 3), 0) }
	attrs := text.AttributesAt(8)
	attrs.Attachment = &picture
	doc.Edit(func(e *richtext.Edit) { e.ReplaceString(8, 9, string(richtext.ObjectReplacement), attrs) })
	var opened []string
	tt := ui.NewTester(func(c *ui.Context) {
		Editor(c, doc, Options{OpenLocalLink: func(link string) { opened = append(opened, link) }})
	}, 900, 600)
	tt.Frame()
	// Geometry is in the text's own coordinates.
	click := func(r ui.Rect) {
		at, _ := tt.Find("Markdown document")
		tt.ClickAt(at.X+r.X+r.W/2, at.Y+r.Y+r.H/2)
	}
	r, ok := doc.RangeRects(1, 4)
	if !ok || len(r) == 0 {
		t.Fatal("the link is not shown")
	}
	click(r[0])
	if want := []string{"assets/a.zip"}; !slices.Equal(opened, want) {
		t.Fatalf("opened %q, want %q", opened, want)
	}
	box, ok := doc.AttachmentRect(8)
	if !ok {
		t.Fatal("the picture is not shown")
	}
	click(box)
	tt.Frame()
	if _, ok := tt.Find("Delete image"); !ok {
		t.Errorf("a click does not select the linked picture: %q", tt.Texts())
	}
	if len(opened) != 1 {
		t.Errorf("a click on the picture opened %q", opened)
	}
}
