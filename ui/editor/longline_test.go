package editor

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

// overlayAll colors every byte as coloring each span over it in turn would.
func TestOverlayAllColorsEachByte(t *testing.T) {
	color := func(n int) style.Color { return style.Color{R: uint8(n), A: 255} }
	for range 2000 {
		var cc runColors
		var want [60]style.Color
		end := 0
		for end < rand.IntN(40) {
			next := end + 1 + rand.IntN(6)
			cc.ends, cc.colors = append(cc.ends, next), append(cc.colors, color(len(cc.ends)+1))
			for i := end; i < next; i++ {
				want[i] = cc.colors[len(cc.colors)-1]
			}
			end = next
		}
		var spans []colorSpan
		at := rand.IntN(5)
		for at < 45 {
			span := colorSpan{at, at + 1 + rand.IntN(7), color(100 + len(spans))}
			for i := span.a; i < span.b; i++ {
				want[i] = span.c
			}
			spans = append(spans, span)
			at = span.b + rand.IntN(6)
		}
		cc.overlayAll(spans)
		start := 0
		var got [60]style.Color
		for i, e := range cc.ends {
			if e <= start {
				t.Fatalf("runs out of order: %v", cc.ends)
			}
			for ; start < e; start++ {
				got[start] = cc.colors[i]
			}
		}
		if got != want {
			t.Fatalf("spans %v: got %v, want %v", spans, got, want)
		}
	}
}

// A line as long as minified JSON's colors and searches only what of it
// shows: the occurrences of the word at the caret, all along it, do not
// have all of it shaped.
func TestLongLinePaintsWhatItShows(t *testing.T) {
	st := &State{Buffer: NewBuffer("[" + strings.Repeat(`{"id":[1,2]},`, 8000) + "{}]")}
	st.Buffer.SetLanguage(LanguageNamed("json"))
	tt := newTester(func() { focus(View(st).Style(fillStyle)) }, 800, 600)
	tt.Frame()
	st.Select(3, 5) // id
	tt.Frame()
	tt.Frame()
	v := &st.ed.view
	l := v.line(0)
	shaped := 0
	for _, p := range l.rows[0].pieces {
		if p.l != nil {
			shaped++
		}
	}
	if shaped > 2 {
		t.Errorf("%d of %d pieces shaped", shaped, len(l.rows[0].pieces))
	}
	// The colors of a part are those the whole line has there.
	var all, part runColors
	v.colorsOf(l, &all)
	from, to := 50_000, 52_000
	v.colorsWithin(l, from, to, &part)
	for d := from; d < to; d++ {
		if a, b := all.at(d, v.theme.Text), part.at(d, v.theme.Text); a != b {
			t.Fatalf("byte %d is %v in part, %v in the whole", d, b, a)
		}
	}
	if all.at(0, v.theme.Text) != v.theme.Brackets[0] {
		t.Errorf("the first bracket is not colored by its depth")
	}
}

// A minimap reads only the start of a long line, whole characters of it.
func TestMinimapShownOfLongLine(t *testing.T) {
	if got := minimapShown("short"); got != "short" {
		t.Errorf("got %q", got)
	}
	long := "x" + strings.Repeat("界", 1000)
	got := minimapShown(long)
	if len(got) > 240 || len(got) < 237 || !strings.HasPrefix(long, got) || !strings.HasSuffix(got, "界") {
		t.Errorf("got %d bytes", len(got))
	}
}
