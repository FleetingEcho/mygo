package ui

import (
	"testing"
	"time"
)

// A tip belongs to what the pointer rests on, so scrolling hides it, and it
// stays hidden until the pointer leaves and comes back.
func TestTooltipGoesAsTheWheelScrolls(t *testing.T) {
	tt := NewTester(func() {
		Column().Children(func() {
			Button("Open").Tooltip("Opens a file")
			Button("Elsewhere")
		})
	}, 400, 300)
	r := box(t, tt, "Open")
	tt.MoveTo(Point{r.X + r.W/2, r.Y + r.H/2})
	tt.Advance(time.Second)
	if !tt.HasText("Opens a file") {
		t.Fatalf("the tip did not show: %q", tt.Texts())
	}
	tt.Scroll(Point{r.X + r.W/2, r.Y + r.H/2}, 0, 40)
	tt.Advance(time.Second)
	if tt.HasText("Opens a file") {
		t.Fatal("the tip stayed as the wheel scrolled")
	}
	// Back after the pointer left.
	e := box(t, tt, "Elsewhere")
	tt.MoveTo(Point{e.X + e.W/2, e.Y + e.H/2})
	tt.Advance(time.Second)
	tt.MoveTo(Point{r.X + r.W/2, r.Y + r.H/2})
	tt.Advance(time.Second)
	if !tt.HasText("Opens a file") {
		t.Fatalf("the tip did not come back with the pointer: %q", tt.Texts())
	}
}
