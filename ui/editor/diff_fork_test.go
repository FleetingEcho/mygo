package editor

import (
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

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

// Connector bands join changes whose sides keep their own heights; the
// shorter side does not grow a blank filler as high as the longer one.
func TestDiffViewerConnectorsKeepIndependentHeights(t *testing.T) {
	d := &DiffState{
		Old:             NewBuffer("before\none old line\nafter\n"),
		New:             NewBuffer("before\nfirst new line\nsecond new line\nthird new line\nafter\n"),
		Connectors:      true,
		ExpandUnchanged: true,
	}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 600, 400)
	tt.Frame()
	tt.Frame()

	oldHeight := d.eds[0].view.heights.total()
	newHeight := d.eds[1].view.heights.total()
	if oldHeight >= newHeight {
		t.Fatalf("connector diff heights old=%v new=%v, want the shorter side to stay shorter", oldHeight, newHeight)
	}
	// The bridge parts the sides, and a band crosses it: beside the second
	// line, not the background's color.
	old, new := d.eds[0].r, d.eds[1].r
	if gap := new.X - (old.X + old.W); gap != diffBridgeWidth {
		t.Fatalf("the sides are %v apart, want %v", gap, diffBridgeWidth)
	}
	lh := d.eds[1].view.lineHeight
	img := tt.Image()
	x := int(old.X + old.W + diffBridgeWidth/2)
	if band, bg := img.RGBAAt(x, int(1.5*lh)), img.RGBAAt(x, int(7*lh)); band == bg {
		t.Fatalf("no band in the bridge: %v", band)
	}
	// Turned off, the sides line up again, a line apart.
	d.Connectors = false
	d.Refresh()
	tt.Frame()
	tt.Frame()
	if a, b := d.eds[0].view.heights.total(), d.eds[1].view.heights.total(); a != b {
		t.Fatalf("without connectors old=%v new=%v, want them even", a, b)
	}
	old, new = d.eds[0].r, d.eds[1].r
	if gap := new.X - (old.X + old.W); gap != 1 {
		t.Fatalf("the sides are %v apart, want 1", gap)
	}
}

// A shorter side gets a transparent tail in the shared scroll range, so a
// wheel over it keeps moving both sides after its last line has passed.
func TestDiffViewerConnectorsScrollPastShortSide(t *testing.T) {
	oldLines := []string{"old 0", "old 1", "old 2", "old 3", "old 4", "old 5", "old 6", "old 7"}
	newLines := make([]string, 80)
	for i := range newLines {
		newLines[i] = "new " + strconv.Itoa(i)
	}
	d := &DiffState{
		Old:             NewBuffer(strings.Join(oldLines, "\n")),
		New:             NewBuffer(strings.Join(newLines, "\n")),
		Connectors:      true,
		ExpandUnchanged: true,
	}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 600, 100)
	tt.Frame()
	tt.Frame()

	shortEnd := d.eds[0].naturalScrollMax()
	if longEnd := d.eds[1].scrollMax(); shortEnd <= 0 || shortEnd >= longEnd {
		t.Fatalf("fixture scroll ends short=%v long=%v", shortEnd, longEnd)
	}
	d.SetScrollY(shortEnd)
	tt.Frame()
	tt.Scroll(100, 50, 0, 40)
	tt.Frame()
	if got := d.eds[0].scrollY; got <= shortEnd {
		t.Fatalf("wheel over the short side stopped at %v, its content end", got)
	}
	if d.eds[0].scrollY != d.eds[1].scrollY {
		t.Fatalf("shared scroll diverged: short=%v long=%v", d.eds[0].scrollY, d.eds[1].scrollY)
	}
}

// Each side of an unaligned view has its separators over its own half, the
// text and the buttons on the old side's.
func TestDiffViewerConnectorsSeparators(t *testing.T) {
	var lines []string
	for i := range 60 {
		lines = append(lines, "line "+strconv.Itoa(i))
	}
	old := strings.Join(lines, "\n")
	lines[30] = "changed\nand more"
	d := &DiffState{Old: NewBuffer(old), New: NewBuffer(strings.Join(lines, "\n")), Connectors: true}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 900, 600)
	tt.Frame()
	tt.Frame()
	expanding := 0
	for _, n := range tt.Access().Nodes {
		if n.Label == "Expand 27 unmodified lines" {
			expanding++
			if float32(n.Bounds.X) > d.eds[0].r.W {
				t.Fatalf("the buttons are on the new side: %+v", n.Bounds)
			}
		}
	}
	if expanding != 1 {
		t.Fatalf("%d first separators with a button, want 1: %v", expanding, tt.Texts())
	}
}

// Lines deleted from the end of a text with a final newline are marked below
// the last line shown, not below the empty line after the newline, which the
// diff hides.
func TestDiffViewerConnectorsMarkDeletionsAfterTheLastLine(t *testing.T) {
	d := &DiffState{
		Old:        NewBuffer("keep\ngone one\ngone two\n"),
		New:        NewBuffer("keep\n"),
		Connectors: true,
	}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 600, 400)
	tt.Frame()
	tt.Frame()
	last := d.shownLines(d.eds[1].view.text, false) - 1
	if last != 0 {
		t.Fatalf("the new side shows %d lines, want 1", last+1)
	}
	if st := d.sides[1].lineStyle(last); st.edgeBottom.A == 0 {
		t.Fatal("the last shown line has no mark under it for the deleted lines")
	}
}

// With connectors, the line between the sides that takes the focus and
// the arrows is still a line, in the middle of the bridge, so that its
// focus ring goes around the handle; each side's separator is read once,
// and a separator's half over the new side is Blank to the app's.
func TestDiffViewerConnectorsDividerAndSeparators(t *testing.T) {
	var old, nw strings.Builder
	for i := range 40 {
		old.WriteString("line " + strconv.Itoa(i) + "\n")
		if i == 20 {
			nw.WriteString("added\nand more\n")
		}
		nw.WriteString("line " + strconv.Itoa(i) + "\n")
	}
	var blanks, full int
	d := &DiffState{Old: NewBuffer(old.String()), New: NewBuffer(nw.String()), Connectors: true}
	d.RenderSeparator = func(sep ui.Element, s *DiffSeparator) {
		if s.Blank {
			blanks++
		} else {
			full++
		}
		DefaultSeparator(sep, s)
	}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 400)
	tt.Frame()
	tt.Frame()
	div, ok := accessOf(tt, ui.RoleSplitter, "")
	if !ok {
		t.Fatal("the diff has no divider")
	}
	ws := d.split.widths(d.width)
	if mid := float64(ws[0] + diffBridgeWidth/2); div.Bounds.W != 1 || div.Bounds.X+0.5 != mid {
		t.Fatalf("the divider is at %+v, want a line at %v, the middle of the bridge", div.Bounds, mid)
	}
	if blanks == 0 || blanks != full {
		t.Fatalf("built %d blank halves of separators and %d full ones, want a blank one for each", blanks, full)
	}
	groups := 0
	for _, n := range tt.Access().Nodes {
		if n.Role == ui.RoleGroup && strings.HasSuffix(n.Label, " unmodified lines") && !strings.HasPrefix(n.Label, "Expand") {
			groups++
			if n.Bounds.X >= float64(ws[0]) {
				t.Errorf("a separator over the new side is read: %+v", n)
			}
		}
	}
	if groups != full {
		t.Fatalf("%d separators read, want %d, one each", groups, full)
	}
}
