package mdeditor

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const embeddedText = "### Title\n\nSome text.\n\n- [ ] one\n- [x] two\n\n```go\nfunc main() {}\n```\n\n| a | b |\n|---|---|\n| 1 | 2 |\n"

// An editor as tall as its text, in a page that scrolls, keeps its height in
// step with its tables, which are made as they come into view.
func TestEmbeddedEditorIsAsTallAsItsText(t *testing.T) {
	var docs []*Document
	for range 12 {
		docs = append(docs, NewDocument(embeddedText))
	}
	views := make([]View, len(docs))
	tt := ui.NewTester(func() {
		ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.NoShrink(true)).Children(func() {
				for i, doc := range docs {
					ui.Column().Style(style.Width(style.Fill), style.NoShrink(true)).Children(func() {
						views[i] = Editor(doc, Options{ReadOnly: true, NoFind: true, Toolbar: &ToolbarOptions{}})
					})
				}
			})
		})
	}, 800, 500)
	defer tt.Close()
	tt.Frame()
	for step := range 80 {
		tt.Scroll(ui.Point{X: 300, Y: 250}, 0, 60)
		tt.Frame()
		tt.Frame()
		for i, doc := range docs {
			want, ok := doc.ContentHeight()
			if got := views[i].Text().Bounds().H; !ok || got < want-0.5 || got > want+0.5 {
				t.Fatalf("step %d: editor %d is %v high and its text %v", step, i, got, want)
			}
		}
	}
}

// Embedded leaves no room around the text, as the app's page gives its own.
func TestEmbeddedEditorHasNoRoomAroundItsText(t *testing.T) {
	var view View
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill)).Children(func() {
			view = Editor(NewDocument("one\n\ntwo\n"), Options{ReadOnly: true, Embedded: true, NoFind: true, Toolbar: &ToolbarOptions{}})
		})
	}, 1000, 500)
	defer tt.Close()
	tt.Frame()
	root, text := view.Root.Bounds(), view.Text().Bounds()
	if text != root || text.X != 0 || text.W != 1000 || text.H <= 0 || text.H > 80 {
		t.Fatalf("the text is at %v in %v", text, root)
	}
}

// A read-only editor tells of the check box pressed, and changes nothing.
func TestReadOnlyTasksAreTheApps(t *testing.T) {
	type press struct {
		task    int
		checked bool
	}
	var got []press
	doc := NewDocument("- [ ] one\n- [x] two\n\ntext\n\n- [ ] three\n")
	before := doc.Markdown()
	var view View
	tt := ui.NewTester(func() {
		view = Editor(doc, Options{ReadOnly: true, Embedded: true, NoFind: true, Toolbar: &ToolbarOptions{},
			OnTask: func(task int, checked bool) { got = append(got, press{task, checked}) }})
	}, 600, 400)
	defer tt.Close()
	tt.Frame()
	b := view.Text().Bounds()
	for _, box := range doc.VisibleParagraphs() {
		tt.ClickAt(ui.Point{X: b.X + 10, Y: b.Y + box.Top + box.Height/2})
	}
	if want := []press{{0, true}, {1, false}, {2, true}}; !slices.Equal(got, want) {
		t.Errorf("the presses are %v, want %v", got, want)
	}
	if doc.Markdown() != before {
		t.Errorf("the document became %q", doc.Markdown())
	}
}

// The app has the first word on a link.
func TestAppOpensLinksFirst(t *testing.T) {
	var asked, local []string
	doc := NewDocument("[one](https://example.com/1)\n\n[two](file.md)\n")
	var view View
	tt := ui.NewTester(func() {
		view = Editor(doc, Options{ReadOnly: true, Embedded: true, NoFind: true, Toolbar: &ToolbarOptions{},
			OnLink:        func(link string) bool { asked = append(asked, link); return link == "https://example.com/1" },
			OpenLocalLink: func(link string) { local = append(local, link) },
		})
	}, 600, 400)
	defer tt.Close()
	tt.Frame()
	b := view.Text().Bounds()
	for _, box := range doc.VisibleParagraphs() {
		tt.ClickAt(ui.Point{X: b.X + 6, Y: b.Y + box.Top + box.Height/2})
	}
	if len(asked) != 2 || len(local) != 1 || local[0] != "file.md" {
		t.Errorf("asked about %q, and the file was %q", asked, local)
	}
}
