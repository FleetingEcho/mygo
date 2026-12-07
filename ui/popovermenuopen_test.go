package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

func TestPopoverMenuOpen(t *testing.T) {
	var window *Context
	var seen []bool
	tt := NewTester(func() {
		window = Current()
		Watch(window.PopoverMenuOpen, func(on, _ bool) { seen = append(seen, on) })
		ButtonBase().Style(style.Width(80), style.Height(30)).Label("More").PopoverMenuButton(func(m *Menu) {
			m.Item("Open")
		})
	}, 400, 300)
	if err := tt.Click("More"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Open") || len(seen) == 0 || !seen[len(seen)-1] {
		t.Fatalf("the menu opened: %v, %q", seen, tt.Texts())
	}
	tt.Key(0, KeyEscape)
	if seen[len(seen)-1] {
		t.Fatalf("the menu closed: %v", seen)
	}
}
