package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// TestListRowHighlighted shows rows as chosen apart from the choice, which
// clicks and keys still make, and follows what the function reads.
func TestListRowHighlighted(t *testing.T) {
	chosen := NewSignal(0)
	upTo := NewSignal(2)
	var l *ListElement[int, int]
	var shown [5]*Memo[bool]
	tt := NewTester(func() {
		l = List(ints(5), self, func(i int, r ListRow) {
			shown[i] = NewMemo(r.Selected)
			Textf("row %d", i)
		}).Select(chosen).RowHighlighted(func(i int) bool { return i >= 1 && i <= upTo.Get() })
		l.Style(style.Width(150))
	}, 300, 300)
	check := func(what string, want ...bool) {
		t.Helper()
		for i, w := range want {
			on := tt.e.n(nodeOfRow(l, i)).state&stateChecked != 0
			if on != w || shown[i].Peek() != w {
				t.Fatalf("%s: row %d highlighted %v, Selected %v, want %v", what, i, on, shown[i].Peek(), w)
			}
			if got := tt.e.x(nodeOfRow(l, i)).states&accessSelected != 0; got != (i == chosen.Peek()) {
				t.Fatalf("%s: row %d read as chosen %v", what, i, got)
			}
		}
	}
	check("at first", false, true, true, false, false)
	if err := tt.Click("row 3"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, KeyDown)
	if chosen.Peek() != 4 {
		t.Fatalf("the click and the key chose %d", chosen.Peek())
	}
	check("chosen elsewhere", false, true, true, false, false)
	if !sbAccent(tt, l, 1) {
		t.Fatal("the highlight of a focused list is not in the accent")
	}
	upTo.Set(3)
	tt.Frame()
	check("followed", false, true, true, true, false)
}

// TestListKeepsAccentOfTheme keeps the chosen rows of a list without the
// focus in the accent where the theme keeps the accent in every window.
func TestListKeepsAccentOfTheme(t *testing.T) {
	var l *ListElement[int, int]
	var window *Context
	tt := NewTester(func() {
		window = Current()
		l = List(ints(5), self, func(i int, r ListRow) { Textf("row %d", i) }).Select(NewSignal(1))
		l.Style(style.Width(150))
	}, 300, 300)
	if !sbGray(tt, l, 1) {
		t.Fatal("a list without the focus is not gray")
	}
	theme := *tt.e.lit
	theme.InactiveAccent = theme.Accent
	window.SetTheme(&theme)
	tt.Frame()
	if !sbAccent(tt, l, 1) {
		t.Fatal("the theme keeping its accent left the row gray")
	}
	gray := theme
	gray.InactiveAccent = style.Hex("#71717a")
	window.SetTheme(&gray)
	tt.Frame()
	if !sbGray(tt, l, 1) {
		t.Fatal("the row stayed in the accent")
	}
}
