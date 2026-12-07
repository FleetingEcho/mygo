package editor

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestExtraSelectedLinesPaintBesideTheMainRange(t *testing.T) {
	d := &DiffState{}
	d.SetSelectedLines(DiffLineRange{Side: DiffNew, Start: 4, End: 4}, true)
	d.SetExtraSelectedLines([]DiffLineRange{
		{Side: DiffNew, Start: 1, End: 2},
		{Side: DiffOld, Start: 7, End: 7},
	})
	for _, test := range []struct {
		side DiffSide
		line int
		want bool
	}{
		{DiffNew, 4, true}, {DiffNew, 1, true}, {DiffNew, 2, true},
		{DiffNew, 3, false}, {DiffNew, 7, false}, {DiffOld, 7, true}, {DiffOld, 4, false},
	} {
		if got := d.lineSelected(test.side, test.line); got != test.want {
			t.Errorf("lineSelected(%v, %d) = %v, want %v", test.side, test.line, got, test.want)
		}
	}
	d.SetExtraSelectedLines(nil)
	if d.lineSelected(DiffNew, 1) {
		t.Error("extra ranges survived being cleared")
	}
}

// The actions of lines show at the right edge of their rows, take their
// clicks, and go as the app takes them away.
func TestDiffLineActions(t *testing.T) {
	for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
		var clicked []any
		d := &DiffState{Old: NewBuffer("a\nb\nc\n"), New: NewBuffer("a\nx\nc\n"), Layout: layout, ExpandUnchanged: true}
		d.LineActions = []DiffLineAction{{Side: DiffNew, Line: 1, Key: "keep"}}
		d.RenderLineActions = func(bar ui.Element, a DiffLineAction) {
			ui.Button("Accept").OnClick(func() { clicked = append(clicked, a.Key) })
		}
		tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 300)
		tt.Frame()
		tt.Frame()
		r, ok := tt.Find("Accept")
		if !ok {
			t.Fatalf("layout %v: no action: %v", layout, tt.Texts())
		}
		lh := d.eds[1].view.lineHeight
		if r.X < 600 || r.Y < lh || r.Y > 2*lh+4 {
			t.Fatalf("layout %v: the action is at %+v, want at the right of the second row", layout, r)
		}
		if err := tt.Click("Accept"); err != nil {
			t.Fatal(err)
		}
		if len(clicked) != 1 || clicked[0] != "keep" {
			t.Fatalf("layout %v: clicked %v", layout, clicked)
		}
		d.LineActions = nil
		d.Refresh()
		tt.Frame()
		if _, ok := tt.Find("Accept"); ok {
			t.Fatalf("layout %v: the action stayed", layout)
		}
	}
}

// A split diff has one find bar, which counts and steps through the matches
// of both sides.
func TestDiffSplitFindSearchesBothSides(t *testing.T) {
	d := &DiffState{Old: NewBuffer("needle old\nsame\n"), New: NewBuffer("new\nsame needle\nneedle\n"), Layout: DiffSplit, ExpandUnchanged: true}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 1200, 400)
	tt.Frame()
	tt.Frame()
	// On the new side, with "needle" as the query.
	tt.ClickAt(700, d.eds[1].view.lineHeight/2)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("needle")
	tt.Frame()
	tt.Frame()
	finds := 0
	for _, n := range tt.Access().Nodes {
		if n.Role == ui.RoleGroup && n.Label == "Find" {
			finds++
		}
	}
	if finds != 1 {
		t.Fatalf("%d find bars, want one", finds)
	}
	count := func() (int, int) {
		f := &d.eds[1].find
		return f.together()
	}
	total, first := count()
	if total != 3 {
		t.Fatalf("counted %d matches, want 3 (old %v, new %v)", total, d.eds[0].find.matches, d.eds[1].find.matches)
	}
	if !tt.HasText(d.eds[1].find.status(d.eds[1].texts)) {
		t.Fatalf("the bar does not say %q: %v", d.eds[1].find.status(d.eds[1].texts), tt.Texts())
	}
	seen := map[int]bool{first: true}
	for range 2 {
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		_, at := count()
		seen[at] = true
	}
	if len(seen) != 3 {
		t.Fatalf("stepping visited %v, want every match of both sides", seen)
	}
	// The current match is lit on one side alone.
	if d.eds[0].find.ownsCurrent() == d.eds[1].find.ownsCurrent() {
		t.Fatal("both sides, or neither, hold the current match")
	}
	// Escape closes the one search.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Frame()
	if d.eds[0].find.open || d.eds[1].find.open {
		t.Fatalf("still open: old %v, new %v", d.eds[0].find.open, d.eds[1].find.open)
	}
}

// Cmd+F on the old side opens the one bar, and Escape there closes it.
func TestDiffSplitFindFromTheOldSide(t *testing.T) {
	d := &DiffState{Old: NewBuffer("alpha\nbeta\n"), New: NewBuffer("alpha\ngamma\n"), Layout: DiffSplit, ExpandUnchanged: true}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 1200, 400)
	tt.Frame()
	tt.Frame()
	tt.ClickAt(200, d.eds[0].view.lineHeight/2)
	tt.Frame()
	if d.ActiveSide() != DiffOld {
		t.Fatal("the old side is not active")
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	tt.Frame()
	if !d.eds[1].find.open || d.eds[1].find.query != "alpha" {
		t.Fatalf("the new side's bar: open %v, query %q", d.eds[1].find.open, d.eds[1].find.query)
	}
	if !d.eds[1].parts.findOpen.Peek() || d.eds[0].parts.findOpen.Peek() {
		t.Fatal("the bar is not the new side's alone")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("beta")
	tt.Frame()
	tt.Frame()
	if q := d.eds[0].find.query; q != "beta" || len(d.eds[0].find.matches) != 1 {
		t.Fatalf("the old side follows %q, %v", q, d.eds[0].find.matches)
	}
}
