package mdeditor

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/ui"
)

// A GIF of the document plays in the text, which showing it does not edit.
func TestAnimatedGIFPlays(t *testing.T) {
	g := &gif.GIF{}
	for _, c := range []color.Color{color.RGBA{R: 255, A: 255}, color.RGBA{G: 255, A: 255}} {
		g.Image = append(g.Image, image.NewPaletted(image.Rect(0, 0, 80, 60), color.Palette{c}))
		g.Delay = append(g.Delay, 10)
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		t.Fatal(err)
	}
	moving, ok := ui.DecodeAnimatedGIF(b.Bytes())
	if !ok {
		t.Fatal("the GIF does not play")
	}
	d := NewDocument("Before\n\n![a](a.gif)\n\nAfter\n")
	tt := ui.NewTester(func() {
		Editor(d, Options{LoadImage: func(string) (ui.ImageSource, error) { return moving, nil }})
	}, 500, 400)
	defer tt.Close()
	// count is how many pixels of each color show.
	count := func() (red, green int) {
		img := tt.Image()
		for i := 0; i < len(img.Pix); i += 4 {
			switch [3]byte(img.Pix[i : i+3]) {
			case [3]byte{255, 0, 0}:
				red++
			case [3]byte{0, 255, 0}:
				green++
			}
		}
		return red, green
	}
	wait.Until(t, "the picture", func() bool {
		tt.Frame()
		red, green := count()
		return red+green > 1000
	})
	version := d.Rich().Version()
	seenRed, seenGreen := false, false
	for range 4 {
		red, green := count()
		seenRed, seenGreen = seenRed || red > 1000, seenGreen || green > 1000
		tt.Advance(100 * time.Millisecond)
	}
	if !seenRed || !seenGreen {
		t.Errorf("the GIF stands still: red %v, green %v", seenRed, seenGreen)
	}
	if d.Rich().Version() != version {
		t.Error("playing edited the document")
	}
}
