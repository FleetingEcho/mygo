package editor

import (
	"math/rand/v2"
	"testing"

	"github.com/egoist/mygo/legacy/ui"
)

// overlayAll colors every byte as coloring each span over it in turn would.
func TestOverlayAllColorsEachByte(t *testing.T) {
	color := func(n int) ui.Color { return ui.Color{R: uint8(n), A: 255} }
	for range 2000 {
		var cc runColors
		var want [60]ui.Color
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
		var got [60]ui.Color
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
