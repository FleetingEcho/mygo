package mdeditor

import (
	"context"
	"sync"
	"testing"

	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/legacy/ui"
	"github.com/egoist/mygo/legacy/ui/richtext"
)

func TestDocumentMarkdownAndZeroValue(t *testing.T) {
	doc := NewDocument("# Hello\n\nWorld **bold**.")
	if got, want := doc.Markdown(), "# Hello\n\nWorld **bold**."; got != want {
		t.Fatalf("Markdown = %q, want %q", got, want)
	}
	doc.SetMarkdown("New <sup>2</sup>")
	if got := doc.Text().AttributesAt(4).Script; got != richtext.ScriptSuper {
		t.Fatalf("SetMarkdown script = %v", got)
	}
	if doc.CanUndo() {
		t.Fatal("SetMarkdown kept undo history")
	}

	var zero Document
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			zero.Rich().InsertText("x")
			_ = zero.Markdown()
		}()
	}
	wg.Wait()
	if zero.Text().Len() == 0 {
		t.Fatal("zero Document did not initialize")
	}
}

func TestEditorToolbarCommandsReportChanges(t *testing.T) {
	doc := NewDocument("Hello")
	doc.SetSelection(0, 5)
	changes := 0
	tt := ui.NewTester(func(c *ui.Context) {
		if Editor(c, doc).Changed() {
			changes++
		}
	}, 1000, 650)
	if changes != 0 {
		t.Fatalf("initial build reported %d changes", changes)
	}
	if err := tt.Click("Bold"); err != nil {
		t.Fatal(err)
	}
	if got := doc.Text().AttributesAt(1).Weight; got != 700 {
		t.Fatalf("bold weight = %d", got)
	}
	anchor, caret := doc.Selection()
	if anchor != 0 || caret != 5 {
		t.Fatalf("toolbar moved selection to %d,%d", anchor, caret)
	}
	if changes != 1 {
		t.Fatalf("toolbar command reported %d changes, want 1", changes)
	}
	tt.Frame()
	if changes != 1 {
		t.Fatalf("settled frame reported another change: %d", changes)
	}
	if err := tt.Click("Undo"); err != nil {
		t.Fatal(err)
	}
	if got := doc.Text().AttributesAt(1).Weight; got != 0 {
		t.Fatalf("Undo left weight %d", got)
	}
	if changes != 2 {
		t.Fatalf("Undo reported %d total changes, want 2", changes)
	}
	if err := tt.Click("Redo"); err != nil {
		t.Fatal(err)
	}
	if got := doc.Text().AttributesAt(1).Weight; got != 700 {
		t.Fatalf("Redo left weight %d", got)
	}
}

func TestEditorBasicKeyboardShortcutsAndBullet(t *testing.T) {
	doc := NewDocument("")
	tt := ui.NewTester(func(c *ui.Context) { Editor(c, doc, Options{Preset: Notion}) }, 900, 600)
	tt.ClickAt(320, 130)
	tt.Type("- ")
	if got := doc.Text(); got.String() != "" || got.ParagraphStyleAt(0).List != richtext.Bullets {
		t.Fatalf("typing a bullet prefix produced %q with style %+v", got.String(), got.ParagraphStyleAt(0))
	}
	tt.Type("Bold me")
	doc.SetSelection(0, 4)
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyB)
	if doc.Text().AttributesAt(0).Weight != 700 {
		t.Fatal("Control+B did not bold the selection")
	}
	tt.Key(ui.Ctrl, ui.KeyZ)
	if doc.Text().AttributesAt(0).Weight != 0 || doc.Text().String() != "Bold me" {
		t.Fatal("Control+Z did not undo bold")
	}
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyZ)
	if doc.Text().AttributesAt(0).Weight != 700 {
		t.Fatal("Control+Shift+Z did not redo bold")
	}
}

func TestEditorTiptapKeymap(t *testing.T) {
	for _, test := range []struct {
		name  string
		mods  ui.Modifiers
		key   ui.Key
		check func(*Document) bool
	}{
		{"code", ui.Cmd, ui.KeyE, func(d *Document) bool { return d.Text().AttributesAt(1).Code }},
		{"strike", ui.Cmd | ui.Shift, ui.KeyS, func(d *Document) bool { return d.Text().AttributesAt(1).Strikethrough }},
		{"highlight", ui.Cmd | ui.Shift, ui.KeyH, func(d *Document) bool { return d.Text().AttributesAt(1).Background.A > 0 }},
		{"task", ui.Cmd | ui.Shift, ui.Key9, func(d *Document) bool { return d.Text().ParagraphStyleAt(0).List == richtext.Tasks }},
		{"quote", ui.Cmd | ui.Shift, ui.KeyB, func(d *Document) bool { return d.Text().ParagraphStyleAt(0).Quote }},
		{"justify", ui.Cmd | ui.Shift, ui.KeyJ, func(d *Document) bool { return d.Text().ParagraphStyleAt(0).Justify }},
		{"superscript", ui.Cmd, ui.KeyPeriod, func(d *Document) bool { return d.Text().AttributesAt(1).Script == richtext.ScriptSuper }},
		{"code block", ui.Cmd | ui.Alt, ui.KeyC, func(d *Document) bool { return d.Text().ParagraphStyleAt(0).CodeBlock }},
	} {
		t.Run(test.name, func(t *testing.T) {
			doc := NewDocument("Hello")
			doc.SetSelection(0, 5)
			tt := ui.NewTester(func(c *ui.Context) { Editor(c, doc) }, 1000, 650)
			tt.ClickAt(400, 500)
			doc.SetSelection(0, 5)
			tt.Frame()
			tt.Key(test.mods, test.key)
			if !test.check(doc) {
				t.Errorf("%v + %v did not run its Tiptap command: %+v", test.mods, test.key, doc.Text().ParagraphStyleAt(0))
			}
		})
	}
}

func TestEditorLinkPopover(t *testing.T) {
	doc := NewDocument("Hello")
	doc.SetSelection(0, 5)
	var view View
	tt := ui.NewTester(func(c *ui.Context) { view = Editor(c, doc) }, 1000, 650)
	if err := tt.Click("Link"); err != nil {
		t.Fatal(err)
	}
	tt.Type("https://example.com")
	tt.Key(0, ui.KeyEnter)
	if got := doc.Text().AttributesAt(1).Link; got != "https://example.com" {
		t.Fatalf("link = %q", got)
	}
	if view.state.linkOpen {
		t.Fatal("Apply did not close the link popover")
	}
}

func TestEditorImagePicker(t *testing.T) {
	doc := NewDocument("")
	var view View
	tt := ui.NewTester(func(c *ui.Context) {
		view = Editor(c, doc, Options{ImagePicker: func(context.Context) (Image, error) {
			return Image{Name: "A picture", URL: "https://example.com/picture.png", Width: 320, Height: 200}, nil
		}})
	}, 1000, 650)
	if err := tt.Click("Add image"); err != nil {
		t.Fatal(err)
	}
	state := view.state
	wait.Until(t, "the image picker result", func() bool {
		return doc.Text().AttributesAt(0).Attachment != nil || state.imageResults != nil && len(state.imageResults) > 0
	})
	tt.Frame()
	attachment := doc.Text().AttributesAt(0).Attachment
	if attachment == nil || attachment.Name != "A picture" || attachment.Width != 320 {
		t.Fatalf("inserted attachment = %+v", attachment)
	}
	if !doc.CanUndo() {
		t.Fatal("image insertion is not undoable")
	}
}
