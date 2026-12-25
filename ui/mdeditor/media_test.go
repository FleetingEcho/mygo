package mdeditor

import (
	"bytes"
	"image"
	"image/color"
	"image/color/palette"
	"image/gif"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// testPlayer is a player of a few frames, which no system's decoder is
// needed for.
func testPlayer(t *testing.T) *ui.VideoPlayer { return gifPlayer(t, 20) }

// longPlayer is a minute long, to seek in.
func longPlayer(t *testing.T) *ui.VideoPlayer { return gifPlayer(t, 600) }

func gifPlayer(t *testing.T, frames int) *ui.VideoPlayer {
	t.Helper()
	g := &gif.GIF{}
	for range frames {
		g.Image = append(g.Image, image.NewPaletted(image.Rect(0, 0, 16, 9), palette.Plan9))
		g.Delay = append(g.Delay, 10)
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		t.Fatal(err)
	}
	d, err := ui.NewGIFDecoder(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	p, err := ui.NewVideoPlayer(d)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// A paragraph naming a video or a sound shows its player, made once, and the
// Markdown is as it was.
func TestMediaPlayers(t *testing.T) {
	for _, source := range []string{
		"Intro.\n\n![a clip](media/clip.mp4)\n\nLast.",
		"Intro.\n\n<video src=\"media/clip.mp4\" controls></video>\n\nLast.",
		"Intro.\n\n<audio src=\"media/clip.mp3\"></audio>\n\nLast.",
		"Intro.\n\n<video controls>\n<source src=\"media/clip.mp4\">\n</video>\n\nLast.",
	} {
		var opened []string
		var player *ui.VideoPlayer
		e := newStandsEditor(t, source, Options{Preset: Notion, Media: func(src string) (*ui.VideoPlayer, error) {
			opened = append(opened, src)
			player = testPlayer(t)
			return player, nil
		}})
		before := e.doc.Markdown()
		e.frame()
		if len(opened) != 1 {
			t.Fatalf("%q opened %q", source, opened)
		}
		if player.Playing() {
			t.Fatalf("%q plays as it opens", source)
		}
		if err := e.tt.Click("Play"); err != nil {
			e.shot("media_fail")
			t.Fatalf("%q: %v", source, err)
		}
		e.frame()
		if !player.Playing() {
			t.Fatalf("%q: the player does not play", source)
		}
		e.shot("media")
		if got := e.doc.Markdown(); got != before {
			t.Fatalf("the Markdown changed:\n%s", got)
		}
	}
}

// Without Options.Media there is no player, and the text shows as ever.
func TestNoMedia(t *testing.T) {
	e := newStandsEditor(t, "![a clip](clip.mp4)", Options{})
	if _, ok := e.tt.Find("Play"); ok {
		t.Fatal("a player shows")
	}
}

// A player is not a picture: pressing it frames nothing and offers no size or
// place for it.
func TestPlayerIsNoPicture(t *testing.T) {
	for _, source := range []string{
		"Intro.\n\n![a sound](media/clip.mp3)\n\nLast.",
		"![a clip](media/clip.mp4)",
	} {
		e := newStandsEditor(t, source, Options{Preset: Notion, Media: func(string) (*ui.VideoPlayer, error) {
			return testPlayer(t), nil
		}})
		e.frame()
		if err := e.tt.Click("Play"); err != nil {
			t.Fatalf("%q: %v", source, err)
		}
		e.frame()
		e.frame()
		if _, ok := e.tt.Find(DefaultMessages().OriginalSize); ok {
			t.Fatalf("%q: the picture's toolbar shows", source)
		}
	}
}

// Over a player's and a diagram's controls the pointer is a hand, not the
// text's, and over a diagram it grabs.
func TestControlCursors(t *testing.T) {
	e := newStandsEditor(t, "![a sound](media/clip.mp3)\n\n```mermaid\ngraph LR\n  A --> B\n```\n\nText.", Options{Preset: Notion,
		Media: func(string) (*ui.VideoPlayer, error) { return testPlayer(t), nil }})
	e.frame()
	m := DefaultMessages()
	for _, want := range []struct {
		label  string
		cursor style.CursorShape
	}{
		{m.PlayMedia, style.CursorPointer},
		{m.SeekMedia, style.CursorPointer},
		{m.EditDiagram, style.CursorPointer},
		{"Mermaid", style.CursorGrab},
	} {
		if err := e.tt.Hover(want.label); err != nil {
			t.Fatal(err)
		}
		e.frame()
		if got := e.tt.Cursor(); got != want.cursor {
			t.Errorf("over %q: cursor %v, not %v", want.label, got, want.cursor)
		}
	}
}

// A changed source shows its own player at once, and the old one stops.
func TestChangedMediaSource(t *testing.T) {
	players := map[string]*ui.VideoPlayer{}
	e := newStandsEditor(t, "Intro.\n\n![a](one.mp3)\n\nLast.", Options{Preset: Notion, Media: func(src string) (*ui.VideoPlayer, error) {
		players[src] = testPlayer(t)
		return players[src], nil
	}})
	e.frame()
	if err := e.tt.Click("Play"); err != nil {
		t.Fatal(err)
	}
	e.frame()
	e.doc.SetMarkdown("Intro.\n\n![a](two.mp3)\n\nLast.")
	e.frame()
	if _, ok := e.tt.Find("two.mp3"); !ok || players["two.mp3"] == nil {
		t.Fatal("the new source does not show")
	}
	if players["one.mp3"].Playing() {
		t.Fatal("the old source plays on")
	}
	// Back again, it is made anew.
	old := players["one.mp3"]
	e.doc.SetMarkdown("Intro.\n\n![a](one.mp3)\n\nLast.")
	e.frame()
	if players["one.mp3"] == old {
		t.Fatal("the closed player shows again")
	}
}

// A video's controls set its speed and sound and show it over the window,
// which Escape ends.
func TestVideoControls(t *testing.T) {
	var player *ui.VideoPlayer
	var full []bool
	e := newStandsEditor(t, "Intro.\n\n![a](one.mp4)\n\nLast.", Options{Preset: Notion,
		Media:      func(string) (*ui.VideoPlayer, error) { player = testPlayer(t); return player, nil },
		FullScreen: func(on bool) { full = append(full, on) }})
	e.frame()
	m := DefaultMessages()
	e.press(m.MuteMedia)
	if !player.Muted() {
		t.Fatal("not muted")
	}
	e.press(m.UnmuteMedia)
	if player.Muted() {
		t.Fatal("still muted")
	}
	slider, ok := e.tt.Find(m.VolumeMedia)
	if !ok {
		t.Fatal("no volume")
	}
	y := slider.Y + slider.H/2
	e.tt.ClickAt(ui.Point{X: slider.X + slider.W/2, Y: y})
	e.frame()
	if v := player.Volume(); v < 0.4 || v > 0.6 {
		t.Fatalf("volume %v at the middle", v)
	}
	e.tt.Drag(ui.Point{X: slider.X + slider.W/2, Y: y}, ui.Point{X: slider.X - 20, Y: y})
	e.frame()
	if v := player.Volume(); v != 0 {
		t.Fatalf("volume %v at the start", v)
	}
	// Unmuting what is all the way down turns it up.
	e.press(m.UnmuteMedia)
	if player.Volume() != 1 || player.Muted() {
		t.Fatalf("unmuted at %v, muted %v", player.Volume(), player.Muted())
	}
	e.press(m.PlaybackSpeed)
	e.press("1.5×")
	if player.Rate() != 1.5 {
		t.Fatalf("speed %v", player.Rate())
	}
	e.press("one.mp4")
	if !player.Playing() {
		t.Fatal("a click on the picture does not play")
	}
	e.press(m.FullScreenMedia)
	if _, ok := e.tt.Find(m.ExitFullScreen); !ok {
		t.Fatal("not over the window")
	}
	e.shot("fullscreen")
	e.tt.Key(0, ui.KeyEscape)
	e.frame()
	if _, ok := e.tt.Find(m.ExitFullScreen); ok {
		t.Fatal("Escape did not end it")
	}
	if !slices.Contains(full, true) || full[len(full)-1] {
		t.Fatalf("the window was told %v", full)
	}
}

// With the keyboard on a video, a tap of an arrow steps back or on, and the
// right one held plays fast until it is let go.
func TestVideoArrowKeys(t *testing.T) {
	var player *ui.VideoPlayer
	e := newStandsEditor(t, "Intro.\n\n![a](one.mp4)\n\nLast.", Options{Preset: Notion,
		Media: func(string) (*ui.VideoPlayer, error) { player = longPlayer(t); return player, nil }})
	e.frame()
	e.press("one.mp4")
	player.Pause()
	player.Seek(30 * time.Second)
	e.frame()
	near := func(want time.Duration) {
		t.Helper()
		if got := player.Position(); got < want-time.Second || got > want+time.Second {
			t.Fatalf("at %v, not %v", got, want)
		}
	}
	e.tt.Key(0, ui.KeyRight)
	near(35 * time.Second)
	e.tt.Key(0, ui.KeyLeft)
	near(30 * time.Second)
	e.tt.KeyPress(0, ui.KeyRight)
	if player.Rate() != 1 {
		t.Fatal("a press alone plays fast")
	}
	e.tt.KeyRepeat(0, ui.KeyRight)
	e.frame()
	if player.Rate() != 3 || !player.Playing() {
		t.Fatalf("held, it plays at %v, playing %v", player.Rate(), player.Playing())
	}
	e.tt.KeyRelease(0, ui.KeyRight)
	e.frame()
	if player.Rate() != 1 || player.Playing() {
		t.Fatalf("let go, it plays at %v, playing %v", player.Rate(), player.Playing())
	}
	if got := e.doc.Markdown(); got != "Intro.\n\n![a](one.mp4)\n\nLast." {
		t.Fatalf("the Markdown changed: %q", got)
	}
}

// The keys a video player has: volume, speed, place, mute, loop and filling
// the window, and one player at a time.
func TestVideoKeys(t *testing.T) {
	players := map[string]*ui.VideoPlayer{}
	e := newStandsEditor(t, "![a](one.mp4)\n\n![b](two.mp3)\n\nText.", Options{Preset: Notion,
		Media: func(src string) (*ui.VideoPlayer, error) {
			players[src] = longPlayer(t)
			return players[src], nil
		}})
	e.frame()
	e.press("one.mp4")
	one := players["one.mp4"]
	key := func(k ui.Key) { e.tt.Key(0, k); e.frame() }
	key(ui.KeySpace)
	if one.Playing() {
		t.Fatal("Space did not pause")
	}
	key(ui.KeyK)
	if !one.Playing() {
		t.Fatal("K did not play")
	}
	one.Pause()
	key(ui.Key5)
	if at := one.Position(); at < 29*time.Second || at > 31*time.Second {
		t.Fatalf("5 went to %v", at)
	}
	key(ui.KeyHome)
	if one.Position() > time.Second {
		t.Fatalf("Home went to %v", one.Position())
	}
	key(ui.KeyL)
	if at := one.Position(); at < 9*time.Second || at > 11*time.Second {
		t.Fatalf("L went to %v", at)
	}
	key(ui.KeyDown)
	if v := one.Volume(); v < 0.89 || v > 0.91 {
		t.Fatalf("Down left %v", v)
	}
	key(ui.KeyUp)
	key(ui.KeyM)
	if one.Volume() != 1 || !one.Muted() {
		t.Fatalf("Up and M left %v, muted %v", one.Volume(), one.Muted())
	}
	e.tt.Key(ui.Shift, ui.KeyPeriod)
	e.frame()
	if one.Rate() != 1.25 {
		t.Fatalf("> gave %v", one.Rate())
	}
	e.press(DefaultMessages().LoopMedia)
	if !one.Loop() {
		t.Fatal("not looping")
	}
	e.press("one.mp4")
	key(ui.KeyF)
	if _, ok := e.tt.Find(DefaultMessages().ExitFullScreen); !ok {
		t.Fatal("F did not fill the window")
	}
	key(ui.KeyF)
	if _, ok := e.tt.Find(DefaultMessages().ExitFullScreen); ok {
		t.Fatal("F did not leave it")
	}
	// Another playing pauses this one.
	one.Play()
	e.press(DefaultMessages().PlayMedia)
	if one.Playing() && players["two.mp3"].Playing() {
		t.Fatal("both play")
	}
}

// Loop, once on, shows it, with the pointer still on its button.
func TestLoopShowsItIsOn(t *testing.T) {
	var player *ui.VideoPlayer
	e := newStandsEditor(t, "![a](one.mp4)", Options{Preset: Notion,
		Media: func(string) (*ui.VideoPlayer, error) { player = testPlayer(t); return player, nil }})
	e.frame()
	label := DefaultMessages().LoopMedia
	look := func() color.RGBA {
		r, ok := e.tt.Find(label)
		if !ok {
			t.Fatal("no loop button")
		}
		return e.tt.Image().RGBAAt(int(r.X)+4, int(r.Y+r.H/2))
	}
	if err := e.tt.Hover(label); err != nil {
		t.Fatal(err)
	}
	e.frame()
	off := look()
	e.press(label)
	if !player.Loop() {
		t.Fatal("not looping")
	}
	if on := look(); on == off {
		t.Fatalf("looks the same on: %v", on)
	}
}

// A video's controls go a while after anything was done with it, and come back
// as the pointer moves over it.
func TestVideoControlsHide(t *testing.T) {
	var player *ui.VideoPlayer
	e := newStandsEditor(t, "![a](one.mp4)", Options{Preset: Notion,
		Media: func(string) (*ui.VideoPlayer, error) { player = longPlayer(t); return player, nil }})
	e.frame()
	// How the picture looks by the play button, which the bar darkens.
	r, ok := e.tt.Find(DefaultMessages().PlayMedia)
	if !ok {
		t.Fatal("no play button")
	}
	glyph := func() (lit int) {
		img := e.tt.Image()
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			for x := int(r.X); x < int(r.X+r.W); x++ {
				if c := img.RGBAAt(x, y); c.R > 230 && c.G > 230 && c.B > 230 {
					lit++
				}
			}
		}
		return lit
	}
	over := ui.Point{X: r.X + 100, Y: r.Y - 100}
	e.tt.MoveTo(over)
	e.frame()
	if glyph() == 0 {
		t.Fatal("no controls under the pointer")
	}
	e.tt.Advance(controlsIdle + time.Second)
	e.frame()
	if n := glyph(); n != 0 {
		t.Fatalf("the controls stay, %d pixels of the button", n)
	}
	e.tt.MoveTo(ui.Point{X: over.X + 5, Y: over.Y})
	e.frame()
	if glyph() == 0 {
		t.Fatal("they do not come back")
	}
}

// A video is as wide as the text, and of its picture's shape, as the text's
// width changes too.
func TestVideoFillsTheText(t *testing.T) {
	var player *ui.VideoPlayer
	e := newStandsEditor(t, "![a](one.mp4)", Options{Preset: Notion,
		Media: func(string) (*ui.VideoPlayer, error) {
			g := &gif.GIF{Image: []*image.Paletted{image.NewPaletted(image.Rect(0, 0, 47, 20), palette.Plan9)}, Delay: []int{10}}
			var b bytes.Buffer
			if err := gif.EncodeAll(&b, g); err != nil {
				t.Fatal(err)
			}
			d, err := ui.NewGIFDecoder(b.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			player, err = ui.NewVideoPlayer(d)
			return player, err
		}})
	check := func() {
		t.Helper()
		for range 3 {
			e.tt.Advance(100 * time.Millisecond)
			e.frame()
		}
		v, ok := e.tt.Find("one.mp4")
		text, _ := e.tt.Find(DefaultMessages().Document)
		if !ok || v.W < text.W-2 || v.W > text.W+2 || v.H < v.W/2.35-2 || v.H > v.W/2.35+2 {
			t.Fatalf("the video is %v by %v in text %v wide", v.W, v.H, text.W)
		}
	}
	check()
	e.tt.Resize(700, 700)
	check()
}

// A video on the web is not asked for until its card is pressed, with
// AskRemoteMedia, and not at all without RemoteMedia.
func TestRemoteMediaWaitsForThePress(t *testing.T) {
	for _, remote := range []bool{true, false} {
		var asked []string
		var player *ui.VideoPlayer
		e := newStandsEditor(t, "![a](https://example.com/one.mp4?t=1)\n\nText.", Options{Preset: Notion, RemoteMedia: remote, AskRemoteMedia: true,
			Media: func(src string) (*ui.VideoPlayer, error) {
				asked = append(asked, src)
				player = testPlayer(t)
				return player, nil
			}})
		e.frame()
		e.frame()
		if len(asked) != 0 {
			t.Fatalf("RemoteMedia %v: asked for %q on opening", remote, asked)
		}
		card := "Play from example.com"
		if _, ok := e.tt.Find(card); ok != remote {
			t.Fatalf("RemoteMedia %v: card %v: %q", remote, ok, e.tt.Texts())
		}
		if !remote {
			continue
		}
		e.press(card)
		e.frame()
		if len(asked) != 1 || asked[0] != "https://example.com/one.mp4?t=1" || !player.Playing() {
			t.Fatalf("pressed: asked %q", asked)
		}
		if _, ok := e.tt.Find(card); ok {
			t.Fatal("the card stays")
		}
		if _, ok := e.tt.Find(DefaultMessages().LoopMedia); !ok {
			t.Fatal("no controls")
		}
	}
}

// Without AskRemoteMedia a video on the web is asked for once it has been in
// view a moment, and waits to be played.
func TestRemoteMediaLoadsAsItShows(t *testing.T) {
	var asked []string
	var player *ui.VideoPlayer
	source := "![a](https://example.com/one.mp4)\n\n" + strings.Repeat("Text.\n\n", 200) + "![b](https://example.com/two.mp4)"
	e := newStandsEditor(t, source, Options{Preset: Notion, RemoteMedia: true,
		Media: func(src string) (*ui.VideoPlayer, error) {
			asked = append(asked, src)
			player = testPlayer(t)
			return player, nil
		}})
	e.frame()
	if len(asked) != 0 {
		t.Fatalf("asked for %q at once", asked)
	}
	e.tt.Advance(remoteDelay)
	e.frame()
	if len(asked) != 1 || asked[0] != "https://example.com/one.mp4" || player.Playing() {
		t.Fatalf("asked for %q, playing %v", asked, player != nil && player.Playing())
	}
}
