package terminal

import (
	"math"
	"testing"
)

// An icon is as tall as fits, and only one before an empty cell goes past its own.
func TestIconPlace(t *testing.T) {
	near := func(a, b float32) bool { return math.Abs(float64(a-b)) < 0.001 }
	wide, tall := iconBox{0.1, -0.1, 1.1, 0.7}, iconBox{0, -0.2, 0.4, 0.8}
	for _, c := range []struct {
		name          string
		box           iconBox
		spill         bool
		width, height float32
		left          float32
	}{
		{"wide before a space", wide, true, 12, 9.6, 0},
		{"wide before text", wide, false, 7.2, 5.76, 0.4},
		{"tall", tall, true, 5.76, 14.4, 1.12},
	} {
		size, x, baseline := iconPlace(c.box, 8, 20, c.spill)
		w, h := (c.box.x1-c.box.x0)*size, (c.box.y1-c.box.y0)*size
		if !near(w, c.width) || !near(h, c.height) || !near(x+c.box.x0*size, c.left) {
			t.Errorf("%s: %v by %v at %v", c.name, w, h, x+c.box.x0*size)
		}
		if top := baseline - c.box.y1*size; !near(top, (20-h)/2) {
			t.Errorf("%s: not centered, %v from the top", c.name, top)
		}
	}
}
