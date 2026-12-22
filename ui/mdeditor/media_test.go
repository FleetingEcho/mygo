package mdeditor

import (
	"bytes"
	"image"
	"image/color/palette"
	"image/gif"
	"testing"

	"github.com/egoist/mygo/ui"
)

// testPlayer is a player of a few frames, which no system's decoder is
// needed for.
func testPlayer(t *testing.T) *ui.VideoPlayer {
	t.Helper()
	g := &gif.GIF{}
	for range 20 {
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
