package editor

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// ExpandUp shows Step lines at the bottom of a separator's gap, the
// ones above the change below it, and ExpandDown the ones at its top.
func TestSeparatorExpands(t *testing.T) {
	var lines []byte
	for range 20 {
		lines = append(lines, "line\n"...)
	}
	// One change in the middle: 11 lines collapse on each side of it,
	// 3 shown around it.
	old := string(lines[:6*5]) + "changed\n" + string(lines[7*5:])
	d := &DiffState{Old: NewBuffer(old), New: NewBuffer(string(lines)), ExpansionLines: 3}
	tt := newTester(func() {
		DiffView(d).Style(fillStyle)
	}, 900, 500)
	tt.Frame()
	if len(d.gapList) != 2 || d.gapList[0].hidden != 3 || d.gapList[1].hidden != 10 {
		t.Fatalf("gaps %+v", d.gapList)
	}
	g := d.gapList[1]
	sep := &DiffSeparator{Lines: g.hidden, Step: d.expansionLines(), Last: true, d: d, a: g.a}

	if d.Expanded() {
		t.Fatal("expanded before any line was")
	}

	// ExpandUp reveals the lines just above the change: the hidden run
	// shortens at its end, its start staying.
	sep.ExpandUp()
	tt.Frame()
	if got := d.gapList[1]; got.hidden != 7 || got.hideA != g.hideA {
		t.Fatalf("after ExpandUp %+v", got)
	}

	// ExpandDown reveals the lines below the change above: the hidden
	// run's start moves down.
	sep.ExpandDown()
	tt.Frame()
	if got := d.gapList[1]; got.hidden != 4 || got.hideA != g.hideA+3 {
		t.Fatalf("after ExpandDown %+v", got)
	}
	if !d.Expanded() {
		t.Fatal("not expanded after lines were")
	}
	d.CollapseAll()
	if d.Expanded() {
		t.Fatal("expanded after CollapseAll")
	}
}

// Keep makes the change's new lines the old side's, so that it is no
// longer a change.
func TestHunkActionsKeep(t *testing.T) {
	d := &DiffState{Old: NewBuffer("a\nb\nc"), New: NewBuffer("a\nx\nc")}
	tt := newTester(func() {
		DiffView(d).Style(fillStyle)
	}, 900, 500)
	tt.Frame()
	if len(d.Hunks()) != 1 {
		t.Fatalf("hunks %v", d.Hunks())
	}
	(&DiffHunkActions{Index: 0, d: d}).Keep()
	if d.Old.String() != "a\nx\nc" {
		t.Fatalf("the old side is %q", d.Old.String())
	}
	tt.Frame()
	if len(d.Hunks()) != 0 {
		t.Fatalf("the change kept is still %v", d.Hunks())
	}
}

// Expanding the lines above a change brings them in above the view: what was
// being read stays where it was.
func TestExpandUpKeepsTheViewInPlace(t *testing.T) {
	var old, nw strings.Builder
	for i := range 400 {
		fmt.Fprintf(&old, "line %d\n", i)
		if i == 200 || i == 399 {
			fmt.Fprintf(&nw, "changed %d\n", i)
		} else {
			fmt.Fprintf(&nw, "line %d\n", i)
		}
	}
	for _, layout := range []DiffLayout{DiffUnified, DiffSplit} {
		for _, all := range []bool{false, true} {
			d := &DiffState{Old: NewBuffer(old.String()), New: NewBuffer(nw.String()), Layout: layout, ExpansionLines: 50}
			tt := newTester(func() {
				DiffView(d).Style(fillStyle)
			}, 900, 160)
			tt.Frame()
			g := d.gapList[0]
			sep := &DiffSeparator{Lines: g.hidden, Step: d.expansionLines(), First: true, d: d, a: g.a}
			read := g.hideA + g.hidden
			at := d.LineTop(DiffNew, read) - d.ScrollY()
			if all {
				sep.ExpandAll()
			} else {
				sep.ExpandUp()
			}
			tt.Frame()
			tt.Frame()
			if got := d.LineTop(DiffNew, read) - d.ScrollY(); math.Abs(got-at) > 1 {
				t.Errorf("layout %v, all %v: the line read moved from %v to %v (scroll %v)", layout, all, at, got, d.ScrollY())
			}
		}
	}
}

// An app that steps between changes with its own buttons moves the caret
// without focusing the viewer: the actions follow it when asked to.
func TestHunkActionsFollowTheCaretWithoutFocus(t *testing.T) {
	d := &DiffState{Old: NewBuffer("a\nb\nc\nd\ne\nf\ng"), New: NewBuffer("a\nB\nc\nd\ne\nF\ng"), HunkActions: true}
	tt := newTester(func() {
		DiffView(d).Style(fillStyle)
	}, 900, 500)
	tt.Frame()
	if len(d.Hunks()) != 2 {
		t.Fatalf("hunks %v", d.Hunks())
	}
	d.GoToHunk(1)
	tt.Frame()
	if got := d.activeHunk(); got != -1 {
		t.Fatalf("an unfocused viewer showed the actions on change %d", got)
	}
	d.HunkActionsOnCaret = true
	d.GoToHunk(0)
	tt.Frame()
	if got := d.activeHunk(); got != 0 {
		t.Fatalf("the actions did not follow the caret to change 0: %d", got)
	}
	d.GoToHunk(1)
	tt.Frame()
	if got := d.activeHunk(); got != 1 {
		t.Fatalf("the actions did not follow the caret to change 1: %d", got)
	}
}
