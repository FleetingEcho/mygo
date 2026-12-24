package editor

import (
	"image"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// near reports whether two pictures differ by at most by in any channel, and
// where they first do.
func near(a, b *image.RGBA, by int) (bool, image.Point) {
	for i := range a.Pix {
		if d := int(a.Pix[i]) - int(b.Pix[i]); d > by || d < -by {
			return false, image.Pt(i%a.Stride/4, i/a.Stride)
		}
	}
	return true, image.Point{}
}

// A Transparent theme shows what is behind an editor or a diff: over
// Background it looks as an opaque one does, and over another color that color
// comes through, the tinted lines included.
func TestThemeTransparent(t *testing.T) {
	const old, nw = "a\ngone\nchanged one\nb\nc\nd\n", "a\nchanged two\nb\nnew\nc\nd\n"
	for _, bg := range []style.Color{style.Hex("#ffffff"), style.Hex("#0d1117"), style.Hex("#f6f1e4")} {
		views := map[string]func(*Theme){
			"editor": func(theme *Theme) { View(&State{Buffer: NewBuffer(nw), Theme: theme}).Style(fillStyle) },
		}
		for name, d := range map[string]DiffState{
			"split": {}, "unified": {Layout: DiffUnified}, "connected": {Connectors: true},
		} {
			views[name] = func(theme *Theme) {
				state := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw), Layout: d.Layout, Connectors: d.Connectors, Theme: theme,
					Flagged: []DiffFlag{{DiffNew, 5, 5}}}
				state.SetSelectedLines(DiffLineRange{Side: DiffNew, Start: 2, End: 3}, false)
				DiffView(state).Style(fillStyle)
			}
		}
		for name, view := range views {
			paint := func(behind style.Color, transparent bool) *image.RGBA {
				tt := newTester(func() {
					ui.Column().Style(fillStyle, style.Background(behind)).Children(func() {
						view(&Theme{Background: bg, Transparent: transparent})
					})
				}, 600, 200)
				tt.Frame()
				tt.Frame()
				return tt.Image()
			}
			opaque := paint(bg, false)
			if same, at := near(opaque, paint(bg, true), 3); !same {
				t.Errorf("%s on %v: transparent looks different over its own background at %v", name, bg, at)
			}
			red := style.Hex("#c02020")
			through := paint(red, true)
			if hidden, _ := near(paint(red, false), opaque, 0); !hidden {
				t.Errorf("%s: an opaque theme shows what is behind it", name)
			}
			kept := 0
			for i := 0; i < len(through.Pix); i += 4 {
				if through.Pix[i] == opaque.Pix[i] && through.Pix[i+1] == opaque.Pix[i+1] && through.Pix[i+2] == opaque.Pix[i+2] {
					kept++
				}
			}
			if share := float64(kept) / float64(len(through.Pix)/4); share > 0.1 {
				t.Errorf("%s on %v: %.0f%% of it hides what is behind", name, bg, share*100)
			}
		}
	}
}

// Turning Transparent on paints an editor shown already anew.
func TestThemeTransparentTurnsOn(t *testing.T) {
	d := &DiffState{Old: NewBuffer("a\nb\n"), New: NewBuffer("a\nc\n")}
	red := style.Hex("#c02020")
	tt := newTester(func() {
		ui.Column().Style(fillStyle, style.Background(red)).Children(func() { DiffView(d).Style(fillStyle) })
	}, 400, 200)
	tt.Frame()
	at := func() [3]uint8 {
		c := tt.Image().RGBAAt(100, 180)
		return [3]uint8{c.R, c.G, c.B}
	}
	if got := at(); got == [3]uint8{0xc0, 0x20, 0x20} {
		t.Fatal("the red shows at first")
	}
	d.Theme = &Theme{Transparent: true}
	d.Refresh()
	tt.Frame()
	if got := at(); got != [3]uint8{0xc0, 0x20, 0x20} {
		t.Fatalf("%x shows, not the red behind", got)
	}
}
