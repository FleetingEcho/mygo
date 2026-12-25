package mdeditor

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The toolbar's drop-down sets the size of the text, headings' too, and
// choosing the theme's size follows it again.
func TestToolbarSetsFontSize(t *testing.T) {
	for _, preset := range []Preset{Simple, Notion} {
		doc := NewDocument("# Title\n\ntext")
		tt := ui.NewTester(func() { Editor(doc, Options{Preset: preset}) }, 1400, 600)
		height := func(from, to int) float32 {
			tt.Frame()
			r, _ := doc.RangeRects(from, to)
			if len(r) == 0 {
				t.Fatal("no text")
			}
			return r[0].W
		}
		heading, body := height(0, 5), height(6, 10)
		choose := func(size string) {
			t.Helper()
			chooseOption(t, tt, "Font size", size)
		}
		choose("Aa 18")
		if doc.fontSize == 0 || height(0, 5) <= heading || height(6, 10) <= body {
			t.Fatalf("preset %d: size %v, widths %v %v then %v %v", preset, doc.fontSize, heading, body, height(0, 5), height(6, 10))
		}
		// The theme's size and one, which is the system's.
		choose(fmt.Sprintf("Aa %.0f", ui.LightTheme().FontSize+1))
		if got := height(6, 10); doc.fontSize != 0 || got != body {
			t.Fatalf("preset %d: reset to %v, width %v, was %v", preset, doc.fontSize, got, body)
		}
		choose("Aa 10")
		if doc.fontSize != minFontSize {
			t.Fatalf("least size %v", doc.fontSize)
		}
	}
}
