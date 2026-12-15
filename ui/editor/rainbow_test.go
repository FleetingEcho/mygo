package editor

import (
	"testing"

	"github.com/egoist/mygo/style"
)

func TestBracketDepths(t *testing.T) {
	ct := newEditorTest(t, "go", "func f() {\n\ts := \"})\"\n\t// }\n\tif x {\n\t}\n}\n")
	// The brackets of a string or a comment nest no deeper.
	for line, depth := range []int{0, 1, 1, 1, 2, 1, 0} {
		if got, ok := ct.st.ed.bracketDepth(line); !ok || got != depth {
			t.Fatalf("line %d starts at depth %d, %v, want %d", line, got, ok, depth)
		}
	}
}

func TestBracketDepthsFollowEdits(t *testing.T) {
	ct := newEditorTest(t, "go", "|if x {\n\ty()\n}\n")
	ct.st.ed.bracketDepth(3)
	ct.typ("{")
	for line, depth := range []int{0, 2, 2, 1} {
		if got, ok := ct.st.ed.bracketDepth(line); !ok || got != depth {
			t.Fatalf("after the edit, line %d starts at depth %d, %v, want %d", line, got, ok, depth)
		}
	}
}

func TestRainbowBracketColors(t *testing.T) {
	ct := newEditorTest(t, "go", "|f(g(1))")
	ct.st.Theme = &Theme{Brackets: [4]style.Color{
		style.Hex("#ff0000"), style.Hex("#00ff00"), style.Hex("#0000ff"), style.Hex("#ffff00"),
	}}
	ct.st.Refresh()
	ct.tt.Frame()
	v := &ct.st.ed.view
	l := v.line(0)
	var cc runColors
	v.colorsOf(l, &cc)
	// Each pair shares its depth's color: f ( g ( 1 ) ).
	for _, w := range []struct{ off, depth int }{{1, 0}, {3, 1}, {5, 1}, {6, 0}} {
		if got, want := cc.at(l.toDisp(w.off, false), style.Color{}), v.theme.Brackets[w.depth]; got != want {
			t.Fatalf("the bracket at %d is %v, want the depth %d color %v", w.off, got, w.depth, want)
		}
	}
	if got := cc.at(l.toDisp(0, false), style.Color{}); got == v.theme.Brackets[0] || got == v.theme.Brackets[1] {
		t.Fatalf("the call's name took a bracket color: %v", got)
	}
}

func TestNoBracketColors(t *testing.T) {
	st := &State{Buffer: NewBuffer("f(g(1))"), NoBracketColors: true}
	st.Buffer.SetLanguage(LanguageNamed("go"))
	tt := newTester(func() { focus(View(st).Style(fillStyle)) }, 600, 400)
	tt.Frame()
	v := &st.ed.view
	l := v.line(0)
	var cc runColors
	v.colorsOf(l, &cc)
	for _, off := range []int{1, 3, 5, 6} {
		for _, c := range v.theme.Brackets {
			if got := cc.at(l.toDisp(off, false), style.Color{}); got == c {
				t.Fatalf("the bracket at %d took a depth color with NoBracketColors: %v", off, got)
			}
		}
	}
}
