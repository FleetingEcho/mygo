package mdeditor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/legacy/ui"
	codeeditor "github.com/egoist/mygo/legacy/ui/editor"
)

// The Source button shows the document's Markdown as text in the editor's
// place, what is typed there reaches the document, and the Editor button
// returns.
func TestSourceModeShowsEditsAndReturns(t *testing.T) {
	for _, preset := range []Preset{Simple, Notion} {
		doc := NewDocument("# Hi\n\nBody")
		dark := true
		var view View
		tt := ui.NewTester(func(c *ui.Context) {
			view = Editor(c, doc, Options{Preset: preset, SourceMode: true, Dark: &dark})
		}, 1000, 650)
		tt.Frame()
		if _, ok := tt.Find("Raw Markdown"); ok {
			t.Fatalf("preset %d: the source shows before it is asked for", preset)
		}
		openSource(t, tt)
		if _, ok := tt.Find("Raw Markdown"); !ok {
			t.Fatalf("preset %d: no source after Source: %q", preset, tt.Texts())
		}
		if _, ok := tt.Find("Markdown document"); ok {
			t.Fatalf("preset %d: the editor is still there beside the source", preset)
		}
		if _, ok := tt.Find("Bold"); ok {
			t.Fatalf("preset %d: formatting controls show over the source", preset)
		}
		// It is the code editor: Markdown highlighted, with a minimap beside it.
		if view.state.sourceEditor == nil || view.state.sourceEditor.state.Buffer.Language() == nil ||
			view.state.sourceEditor.state.Buffer.Language().Name != "Markdown" {
			t.Fatalf("preset %d: the source is not highlighted as Markdown", preset)
		}
		if _, ok := tt.Find("Go to line 1"); !ok {
			t.Fatalf("preset %d: the source has no minimap: %q", preset, tt.Texts())
		}
		// The source fills what is left under the toolbar, not a strip of it.
		raw, _ := tt.Find("Raw Markdown")
		back, _ := tt.Find("Editor")
		if raw.Y < back.Y+back.H || raw.H < 300 {
			t.Fatalf("preset %d: the source is laid out at %+v, the toolbar's button at %+v", preset, raw, back)
		}
		// The source is the document's Markdown, and it takes the caret.
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Key(ui.Cmd, ui.KeyC)
		if got := tt.Clipboard(); !strings.Contains(got, "# Hi") || !strings.Contains(got, "Body") {
			t.Fatalf("preset %d: the source reads %q", preset, got)
		}
		tt.Key(ui.Cmd, ui.KeyEnd)
		tt.Type("\n\nNew **bold**")
		if got := doc.Markdown(); !strings.Contains(got, "New **bold**") {
			t.Fatalf("preset %d: typing in the source did not reach the document: %q", preset, got)
		}
		if err := tt.Click("Editor"); err != nil {
			t.Fatalf("preset %d: no way back: %v", preset, err)
		}
		tt.Frame()
		if _, ok := tt.Find("Markdown document"); !ok {
			t.Fatalf("preset %d: the editor did not return: %q", preset, tt.Texts())
		}
		if _, ok := tt.Find("Raw Markdown"); ok {
			t.Fatalf("preset %d: the source is still there", preset)
		}
		if !strings.Contains(doc.Text().String(), "New bold") {
			t.Fatalf("preset %d: the editor lost what was typed in the source: %q", preset, doc.Text().String())
		}
		// And again: the source starts from the document as it is now.
		doc.SetSelection(0, 0)
		doc.InsertText("Edited ")
		openSource(t, tt)
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Key(ui.Cmd, ui.KeyC)
		if got := tt.Clipboard(); !strings.Contains(got, "Edited") {
			t.Fatalf("preset %d: the second source misses the edit made in the editor: %q", preset, got)
		}
	}
}

func TestSourceButtonIsOptInAndNotInReadOnly(t *testing.T) {
	for name, options := range map[string]Options{
		"not asked for": {Preset: Simple},
		"read only":     {Preset: Simple, SourceMode: true, ReadOnly: true},
	} {
		doc := NewDocument("# Hi")
		tt := ui.NewTester(func(c *ui.Context) { Editor(c, doc, options) }, 1000, 650)
		tt.Frame()
		if _, ok := tt.Find("Source"); ok {
			t.Errorf("%s: there is a Source button", name)
		}
	}
}

func TestChangedRangeIsTheOneRegionThatDiffers(t *testing.T) {
	for _, c := range []struct {
		old, now          string
		start, oldE, newE int
	}{
		{"abc", "abc", 3, 3, 3},
		{"abc", "abXc", 2, 2, 3},
		{"abcd", "ad", 1, 3, 1},
		{"abc", "xyz", 0, 3, 3},
		{"你好世界", "你好，世界", 2, 2, 3},
		{"a b c d", "a X c Y", 2, 7, 7}, // two edits: the region between them
		{"", "new", 0, 0, 3},
		{"aaa", "aa", 2, 3, 2},
	} {
		start, oldEnd, newEnd := changedRange([]rune(c.old), []rune(c.now))
		if start != c.start || oldEnd != c.oldE || newEnd != c.newE {
			t.Errorf("changedRange(%q, %q) = %d,%d,%d, want %d,%d,%d", c.old, c.now, start, oldEnd, newEnd, c.start, c.oldE, c.newE)
		}
		// Whatever the range is, applying it makes the new text.
		old, now := []rune(c.old), []rune(c.now)
		if got := string(old[:start]) + string(now[start:newEnd]) + string(old[oldEnd:]); got != c.now {
			t.Errorf("replacing %q's range gave %q, want %q", c.old, got, c.now)
		}
	}
}

// The code editor's edits reach the raw buffer, as one region and whatever
// their characters; a raw buffer changed from elsewhere reaches the editor.
func TestSourceEditorMirrorsBothWays(t *testing.T) {
	doc := NewDocument("# 标题\n\nBody text")
	binding, err := NewBinding(doc)
	if err != nil {
		t.Fatal(err)
	}
	se := newSourceEditor(binding)
	buffer := se.state.Buffer
	if buffer.String() != binding.Buffer().String() {
		t.Fatalf("the editor starts with %q, the raw buffer holds %q", buffer.String(), binding.Buffer().String())
	}
	before := binding.Buffer().Version()
	end := len(buffer.String())
	buffer.Edit(codeeditor.Edit{Start: end, End: end, Text: " 更多"})
	se.mirror()
	if got := binding.Buffer().String(); got != buffer.String() || !strings.HasSuffix(got, "Body text 更多") {
		t.Fatalf("the raw buffer holds %q after the editor's edit", got)
	}
	if binding.Buffer().Version() != before+1 {
		t.Fatalf("one edit made %d changes of the raw buffer", binding.Buffer().Version()-before)
	}
	// Nothing changed: nothing is written.
	version := binding.Buffer().Version()
	se.mirror()
	if binding.Buffer().Version() != version {
		t.Fatal("mirroring an unchanged buffer wrote to the raw buffer")
	}
	// A change from elsewhere comes into the editor, and is not written back.
	binding.Buffer().Replace(0, 0, "Intro\n\n")
	se.mirror()
	if !strings.HasPrefix(buffer.String(), "Intro") {
		t.Fatalf("the editor did not take the raw buffer's change: %q", buffer.String())
	}
	if binding.Buffer().Version() != version+1 {
		t.Fatal("a change taken into the editor was written back")
	}
}

// Several versions of the editor between two mirrors, edits at several places,
// and characters of more than one byte: the raw buffer ends up with the editor's
// text, whether the log of changes could be followed or not.
func TestSourceEditorMirrorsManyEditsAtOnce(t *testing.T) {
	for _, mirrorEach := range []bool{true, false} {
		doc := NewDocument("# 标题\n\nBody text\n\n- 一\n- two")
		binding, err := NewBinding(doc)
		if err != nil {
			t.Fatal(err)
		}
		se := newSourceEditor(binding)
		buffer := se.state.Buffer
		for i, e := range []codeeditor.Edit{
			{Start: 0, End: 0, Text: "前言\n\n"},
			{Start: len(buffer.String()), End: len(buffer.String()), Text: "\n- 三"},
			{Start: 8, End: 10, Text: "XYZ"},
			{Start: 3, End: 3, Text: "é"},
		} {
			n := len(buffer.String())
			e.Start, e.End = min(e.Start, n), min(e.End, n)
			for e.Start > 0 && !utf8Boundary(buffer.String(), e.Start) {
				e.Start--
			}
			for e.End < n && !utf8Boundary(buffer.String(), e.End) {
				e.End++
			}
			e.End = max(e.End, e.Start)
			buffer.Edit(e)
			if mirrorEach {
				se.mirror()
				if binding.Buffer().String() != buffer.String() {
					t.Fatalf("edit %d: raw holds %q, the editor %q", i, binding.Buffer().String(), buffer.String())
				}
			}
		}
		se.mirror()
		if binding.Buffer().String() != buffer.String() {
			t.Fatalf("mirrorEach=%v: raw holds %q, the editor %q", mirrorEach, binding.Buffer().String(), buffer.String())
		}
	}
}

func utf8Boundary(s string, i int) bool { return i == 0 || i >= len(s) || s[i]&0xC0 != 0x80 }

// openSource clicks Source and waits for the source, which is built off the UI
// thread.
func openSource(t testing.TB, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("Source"); err != nil {
		t.Fatal(err)
	}
	wait.Until(t, "the source", func() bool {
		tt.Frame()
		_, ok := tt.Find("Raw Markdown")
		return ok
	})
}

// The source is built off the UI thread: the editor gives way to a note at
// once, leaving drops what was built, and a document that changed meanwhile has
// it built again.
func TestSourceIsBuiltOffTheUIThread(t *testing.T) {
	doc := NewDocument("# Hi\n\nBody")
	var view View
	tt := ui.NewTester(func(c *ui.Context) { view = Editor(c, doc, Options{Preset: Simple, SourceMode: true}) }, 1000, 650)
	tt.Frame()
	state := view.state
	ready := func() bool { return len(state.sourceResults) > 0 }

	startSource(doc, state)
	if !state.sourceLoading || !state.inSource() || state.source != nil {
		t.Fatal("a source being built is not marked as loading")
	}
	// A frame before it is ready shows the note; one after it shows the source.
	tt.Frame()
	if _, ok := tt.Find("Preparing the Markdown source…"); !ok && state.sourceLoading {
		t.Fatalf("no note while the source is built: %q", tt.Texts())
	}
	toggleSource(doc, state) // leave
	if state.inSource() {
		t.Fatal("leaving did not drop the source")
	}
	// Leaving before any frame takes the result in: it arrives and is ignored.
	startSource(doc, state)
	toggleSource(doc, state)
	wait.Until(t, "the dropped source", ready)
	drainSourceResult(doc, state)
	if state.source != nil || state.sourceLoading {
		t.Fatal("a dropped source arrived")
	}

	// The document changes while the source is built.
	startSource(doc, state)
	wait.Until(t, "the first source", ready)
	doc.SetSelection(0, 0)
	doc.InsertText("Changed ")
	drainSourceResult(doc, state)
	if state.source != nil || !state.sourceLoading {
		t.Fatal("a source of an older document was taken in")
	}
	wait.Until(t, "the second source", ready)
	drainSourceResult(doc, state)
	if state.source == nil || !strings.Contains(state.source.Buffer().String(), "Changed") {
		t.Fatalf("the rebuilt source misses the change")
	}
}
