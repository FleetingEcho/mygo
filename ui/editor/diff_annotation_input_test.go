package editor

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// What an annotation holds takes the wheel, right-clicks and dropped files as
// it does elsewhere: the bars over the sides are not in the way of them.
func TestDiffAnnotationTakesWheelMenuAndDrops(t *testing.T) {
	old := strings.Repeat("a\nb\nc\nd\n", 20)
	nw := strings.ReplaceAll(old, "d\n", "changed\n")
	for name, layout := range map[string]DiffLayout{"unified": DiffUnified, "split": DiffSplit} {
		t.Run(name, func(t *testing.T) {
			var dropped []string
			over := false
			d := &DiffState{Layout: layout, Old: NewBuffer(old), New: NewBuffer(nw),
				Annotations: []DiffAnnotation{{Side: DiffNew, Line: 1, Height: 60, Key: "comment"}}}
			d.RenderAnnotation = func(DiffAnnotation) {
				box := ui.Box().Label("Comment").Style(style.Width(style.Fill), style.Height(60), style.Overflow(style.Scroll)).
					OnFileDragOver(func(v bool) { over = v }).
					OnFileDrop(func(files []string) { dropped = files }).
					ContextMenu(func(m *ui.Menu) { m.Item("Quote") })
				box.Children(func() { ui.Box().Label("Long").Style(style.Height(400), style.NoShrink(true)) })
			}
			tt := newTester(func() { DiffView(d).Style(fillStyle) }, 700, 400)
			tt.Frame()
			tt.Frame()
			at, ok := tt.Find("Comment")
			if !ok {
				t.Fatal("no annotation")
			}
			if !tt.DragFiles(at.Center()) || !over {
				t.Error("files dragged over the annotation are not taken")
			}
			if !tt.DropFiles(at.Center(), "/a.png") || !slices.Equal(dropped, []string{"/a.png"}) {
				t.Errorf("dropped %q", dropped)
			}
			if tt.DropFiles(ui.Point{X: at.Center().X, Y: at.Y + at.H + 60}, "/b.png") {
				t.Error("files dropped beside the annotation are taken")
			}
			tt.RightClickAt(at.Center())
			if menu := tt.Menu(); !slices.Contains(menu, "Quote") {
				t.Errorf("the right-click shows %q", menu)
			}
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			before := d.ScrollY()
			text, _ := tt.Find("Long")
			tt.Scroll(at.Center().X, at.Center().Y, 0, 50)
			tt.Frame()
			if now, _ := tt.Find("Long"); now.Y >= text.Y || d.ScrollY() != before {
				t.Errorf("the wheel moved the annotation's text from %v to %v and the diff from %v to %v", text.Y, now.Y, before, d.ScrollY())
			}
			// Beside it the wheel still scrolls the diff.
			tt.Scroll(at.Center().X, at.Y+at.H+60, 0, 50)
			if d.ScrollY() == before {
				t.Error("the wheel does not scroll the diff")
			}
		})
	}
}
