package mdeditor

import (
	"testing"

	"github.com/egoist/mygo/legacy/ui"
)

// The toolbar's buttons step the size of the text, headings' too, and its
// number returns it to the theme's.
func TestToolbarSetsFontSize(t *testing.T) {
	for _, preset := range []Preset{Simple, Notion} {
		doc := NewDocument("# Title\n\ntext")
		tt := ui.NewTester(func(c *ui.Context) { Editor(c, doc, Options{Preset: preset}) }, 1400, 600)
		height := func(from, to int) float32 {
			tt.Frame()
			r, _ := doc.RangeRects(from, to)
			if len(r) == 0 {
				t.Fatal("no text")
			}
			return r[0].W
		}
		heading, body := height(0, 5), height(6, 10)
		for range 4 {
			if err := tt.Click("Increase font size"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
		}
		if doc.fontSize == 0 || height(0, 5) <= heading || height(6, 10) <= body {
			t.Fatalf("preset %d: size %v, widths %v %v then %v %v", preset, doc.fontSize, heading, body, height(0, 5), height(6, 10))
		}
		if err := tt.Click("Font size"); err != nil {
			t.Fatal(err)
		}
		if got := height(6, 10); doc.fontSize != 0 || got != body {
			t.Fatalf("preset %d: reset to %v, width %v, was %v", preset, doc.fontSize, got, body)
		}
		for range 30 {
			_ = tt.Click("Decrease font size")
			tt.Frame()
		}
		if doc.fontSize != minFontSize {
			t.Fatalf("least size %v", doc.fontSize)
		}
	}
}
