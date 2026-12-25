package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// blinkGIF is a w×h GIF of a frame of 100 ms in each color.
func blinkGIF(t *testing.T, w, h int, colors ...color.Color) []byte {
	t.Helper()
	g := &gif.GIF{Config: image.Config{Width: w, Height: h}}
	for _, c := range colors {
		g.Image = append(g.Image, image.NewPaletted(image.Rect(0, 0, w, h), color.Palette{c}))
		g.Delay = append(g.Delay, 10)
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestDecodeAnimatedGIF(t *testing.T) {
	red, green, blue := color.RGBA{R: 255, A: 255}, color.RGBA{G: 255, A: 255}, color.RGBA{B: 255, A: 255}
	data := blinkGIF(t, 20, 10, red, green, blue)
	if n, pixels := gifFrames(data); n != 3 || pixels != 600 {
		t.Fatalf("%d frames of %d pixels", n, pixels)
	}
	for name, still := range map[string][]byte{"one frame": blinkGIF(t, 20, 10, red), "no GIF": []byte("GIF89a"), "too large": blinkGIF(t, 2100, 2100, red, green), "nothing": nil} {
		if _, ok := DecodeAnimatedGIF(still); ok {
			t.Errorf("%s plays", name)
		}
	}
	b, ok := DecodeAnimatedGIF(data)
	if !ok {
		t.Fatal("the GIF does not play")
	}
	if w, h := b.Size(); w != 20 || h != 10 || b.Bytes() < 3*200 {
		t.Errorf("%d×%d, %d bytes", w, h, b.Bytes())
	}
	shown := NewSignal(true)
	tt := NewTester(func() {
		Show(shown.Get, func() { Image(b).Style(style.Width(20), style.Height(10)) })
	}, 20, 10)
	defer tt.Close()
	at := func() color.RGBA { return tt.Image().RGBAAt(10, 5) }
	step := func(want color.RGBA) {
		t.Helper()
		if got := at(); got != want {
			t.Fatalf("shows %v, want %v", got, want)
		}
		tt.Advance(100 * time.Millisecond)
	}
	tt.Frame()
	for _, c := range []color.RGBA{red, green, blue, red} {
		step(c)
	}
	// Out of sight it rests, and goes on where it was.
	shown.Set(false)
	tt.Frame()
	tt.Advance(time.Second)
	shown.Set(true)
	tt.Frame()
	if got := at(); got != green && got != blue {
		t.Errorf("back in view it shows %v", got)
	}
	tt.SetReduceMotion(true)
	tt.Frame()
	was := at()
	tt.Advance(250 * time.Millisecond)
	if got := at(); got != was {
		t.Errorf("moves from %v to %v though less motion is asked for", was, got)
	}
}
