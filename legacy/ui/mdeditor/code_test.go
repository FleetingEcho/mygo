package mdeditor

import (
	"testing"

	"github.com/egoist/mygo/legacy/ui"
)

// TestInlineCodeStandsOut paints code within a line in its own color, in a
// light window and a dark one: the editor replaces a color that cannot be
// read on the code's background.
func TestInlineCodeStandsOut(t *testing.T) {
	for _, dark := range []bool{false, true} {
		doc := NewDocument("Run `go test` now")
		tt := ui.NewTesterWith(func(c *ui.Context) { Editor(c, doc, Options{Preset: Notion}) }, 400, 200, ui.TesterOptions{Dark: dark})
		tt.Frame()
		image, red := tt.Image(), 0
		for y := range image.Bounds().Dy() {
			for x := range image.Bounds().Dx() {
				r, g, _, _ := image.At(x, y).RGBA()
				if int(r>>8)-int(g>>8) > 40 {
					red++
				}
			}
		}
		if red < 20 {
			t.Errorf("dark %v: %d pixels of the code's color", dark, red)
		}
	}
}
