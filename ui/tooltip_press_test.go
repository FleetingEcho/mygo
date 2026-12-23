package ui

import (
	"testing"
	"time"

	st "github.com/egoist/mygo/style"
)

// A right click that opens a menu and rebuilds what is under the pointer shows no tip, while
// its menu is open or after, until the pointer moves.
func TestTooltipStaysAwayAfterAPressRebuilds(t *testing.T) {
	built := 0
	tt := NewTester(func() {
		Column().Style(st.Padding(40)).Children(func() {
			DynamicOn(func() int { return built }, func(int) {
				Button("row").Tooltip("TIP").PopoverMenu(func(m *Menu) { built = 1; m.Item("Act") })
			})
		})
	}, 800, 600)
	if err := tt.Hover("row"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText("TIP") {
		t.Fatal("no tip on hover")
	}
	if err := tt.RightClick("row"); err != nil {
		t.Fatal(err)
	}
	check := func(at string) {
		t.Helper()
		for range 5 {
			tt.Advance(300 * time.Millisecond)
			if tt.HasText("TIP") {
				t.Fatalf("tip shown %s", at)
			}
		}
	}
	check("with the menu open")
	tt.Key(0, KeyEscape)
	check("after the menu closed, the pointer unmoved")
	at, _ := tt.Find("row")
	tt.MoveTo(Point{X: at.X + 2, Y: at.Y + 2})
	tt.Advance(time.Second)
	if !tt.HasText("TIP") {
		t.Fatal("no tip once the pointer moved")
	}
}
