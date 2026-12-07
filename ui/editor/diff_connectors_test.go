package editor

import (
	"strconv"
	"strings"
	"testing"
)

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
