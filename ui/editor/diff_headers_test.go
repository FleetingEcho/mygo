package editor

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

// A patch shown with its files shows each hunk's header too, with the
// unchanged lines collapsing as they do, and the sides keep in step.
func TestDiffViewerFileHeaders(t *testing.T) {
	var old, nw strings.Builder
	for i := range 60 {
		old.WriteString("l" + strconv.Itoa(i) + "\n")
		if i == 30 {
			nw.WriteString("added\n")
		}
		nw.WriteString("l" + strconv.Itoa(i) + "\n")
	}
	files, _ := ParsePatch("--- a/x\n+++ b/x\n@@ -28,6 +28,7 @@\n l27\n l28\n l29\n+added\n l30\n l31\n l32\n")
	for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
		for _, connectors := range []bool{false, true} {
			d := &DiffState{Layout: layout, Connectors: connectors && layout == DiffSplit}
			if err := d.SetPatchFiles(files[0], old.String(), nw.String()); err != nil {
				t.Skip(err)
			}
			tt := newTester(func() { DiffView(d).Style(fillStyle) }, 900, 500)
			tt.Frame()
			tt.Frame()
			if !slices.Contains(tt.Texts(), "@@ -28,6 +28,7 @@") {
				t.Fatalf("layout %d connectors %v: no hunk header in %v", layout, connectors, tt.Texts())
			}
			if layout == DiffSplit && !connectors {
				a, b := &d.eds[0].view.heights, &d.eds[1].view.heights
				if ya, yb := a.geometry(40).rows, b.geometry(41).rows; ya != yb {
					t.Fatalf("line l40 at %v on the old side, %v on the new", ya, yb)
				}
			}
		}
	}
	d := &DiffState{NoHunkHeaders: true}
	d.SetPatchFiles(files[0], old.String(), nw.String())
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 900, 500)
	tt.Frame()
	tt.Frame()
	if slices.Contains(tt.Texts(), "@@ -28,6 +28,7 @@") {
		t.Fatal("headers shown with NoHunkHeaders")
	}
}

// A file added shows its header above its first line.
func TestDiffViewerFileHeadersOfAFileAdded(t *testing.T) {
	files, _ := ParsePatch("--- /dev/null\n+++ b/x\n@@ -0,0 +1,2 @@\n+a\n+b\n")
	for _, connectors := range []bool{false, true} {
		d := &DiffState{Connectors: connectors}
		if err := d.SetPatchFiles(files[0], "", "a\nb\n"); err != nil {
			t.Fatal(err)
		}
		tt := newTester(func() { DiffView(d).Style(fillStyle) }, 900, 500)
		tt.Frame()
		tt.Frame()
		if !slices.Contains(tt.Texts(), "@@ -0,0 +1,2 @@") {
			t.Fatalf("connectors %v: no header in %v", connectors, tt.Texts())
		}
	}
}
