package mdeditor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestHeadingSearchAndHistory(t *testing.T) {
	d := NewDocument("# One\n\n" + strings.Repeat("body\n\n", 60) + "# 安装 Beta")
	d.SetSelection(1, 1)
	tt := ui.NewTester(func() { Editor(d) }, 960, 600)
	tt.Frame()
	d.ScrollBy(380)
	tt.Frame()
	start, _ := d.ScrollViewport()
	if err := tt.Click("Go to heading"); err != nil {
		t.Fatal(err)
	}
	tt.Type("beta")
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if _, c := d.Selection(); c != d.Text().Len() {
		t.Fatalf("jump %d, %q", c, tt.Texts())
	}
	if err := tt.Click("Go back"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if v, _ := d.ScrollViewport(); v.Anchor.Start != start.Anchor.Start {
		t.Errorf("back viewport %+v want %+v", v.Anchor, start.Anchor)
	}
	if _, c := d.Selection(); c != 1 {
		t.Errorf("back %d", c)
	}
	if err := tt.Click("Go forward"); err != nil {
		t.Fatal(err)
	}
	if _, c := d.Selection(); c != d.Text().Len() {
		t.Errorf("forward %d", c)
	}
}

func TestWritingModes(t *testing.T) {
	d := NewDocument(strings.Repeat("paragraph\n\n", 75))
	d.SetSelection(0, 0)
	tt := ui.NewTester(func() { Editor(d) }, 960, 560)
	tt.Frame()
	for _, s := range []string{"Settings", "Focus mode", "Typewriter mode", "Done"} {
		if err := tt.Click(s); err != nil {
			t.Fatal(err)
		}
	}
	if !d.typewriterMode.Peek() || !d.focusMode.Peek() {
		t.Fatal("mode switches")
	}
	for _, at := range []int{350, d.Text().Len(), 0} {
		d.SetSelection(at, at)
		settle(tt)
		b, _ := tt.Find("Markdown document")
		c, ok := d.CaretRect()
		if !ok || c.Y+c.H/2 < b.H/2-3 || c.Y+c.H/2 > b.H/2+3 {
			t.Errorf("at %d: caret %+v, editor %+v", at, c, b)
		}
	}
}

func TestPreviewImage(t *testing.T) {
	var r ui.Rect
	d, tt, _ := newImageInspectorTester(t, nil, &r)
	before := d.Version()
	if err := tt.Click("Preview image"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if r.W <= 200 {
		t.Errorf("not enlarged %+v", r)
	}
	if err := tt.Click("Zoom in"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("125%") {
		t.Errorf("zoom: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if tt.HasText("Close preview") || d.Version() != before {
		t.Error("preview did not close cleanly")
	}
}

func TestOpenPreviewByDoubleClick(t *testing.T) {
	var r ui.Rect
	_, tt, _ := newImageInspectorTester(t, nil, &r)
	tt.ClickCount(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 2)
	settle(tt)
	if _, ok := tt.Find("Close preview"); !ok {
		t.Fatal("no image preview")
	}
}
