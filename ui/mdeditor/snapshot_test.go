package mdeditor

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSnapshotPreservesOriginalAndFinalNewlines(t *testing.T) {
	const input = "* one\n* two\n\n\nBody\n\n"
	d := NewDocument(input)
	b, err := NewBindingWithSource(d, ui.NewTextBuffer(input))
	if err != nil {
		t.Fatal(err)
	}
	saved, err := b.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	d.SetSelection(d.Text().Len(), d.Text().Len())
	d.InsertText("2")
	got, err := b.Snapshot()
	if err != nil || got.String() != "* one\n* two\n\n\nBody2\n\n" {
		t.Fatalf("edit: %q %v", got.String(), err)
	}
	if saved.String() != input {
		t.Fatal("snapshot changed after edit")
	}
	d.Undo()
	got, err = b.Snapshot()
	if err != nil || got.String() != input {
		t.Fatalf("undo: %q %v", got.String(), err)
	}
	d.Redo()
	got, err = b.Snapshot()
	if err != nil || got.String() != "* one\n* two\n\n\nBody2\n\n" {
		t.Fatalf("redo: %q %v", got.String(), err)
	}
}

func TestSourceSpellingSurvivesModeSwitch(t *testing.T) {
	const input = "* 例子\n"
	const edited = "- 例子\n"
	d := NewDocument(input)
	b, err := NewBindingWithSource(d, ui.NewTextBuffer(input))
	if err != nil {
		t.Fatal(err)
	}
	var view View
	var saved, download string
	tt := ui.NewTester(func() {
		view = Editor(d, Options{Binding: b, SourceMode: true, OnChange: func() {
			snap, err := b.Snapshot()
			if err != nil {
				t.Error(err)
			}
			saved = snap.String()
		}, OnError: func(err error) { t.Error(err) }, DownloadMarkdown: func(s string) { download = s }})
	}, 1100, 600)
	tt.Frame()
	openSource(t, tt)
	buffer := view.state.sourceEditor.state.Buffer
	if got := buffer.String(); got != input {
		t.Fatalf("original %q", got)
	}
	buffer.Set(edited)
	settle(tt)
	if !view.Changed() || view.Changed() {
		t.Fatal("source edit must be reported once")
	}
	if saved != edited {
		t.Fatalf("saved %q", saved)
	}
	for _, label := range []string{"Editor", view.state.m().CopyMarkdown, view.state.m().DownloadMarkdown} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	if tt.Clipboard() != edited || download != edited {
		t.Fatalf("clipboard %q download %q", tt.Clipboard(), download)
	}
	openSource(t, tt)
	if got := view.state.sourceEditor.state.Buffer.String(); got != edited {
		t.Fatalf("reopened %q", got)
	}
}

func TestSnapshotIncludesPendingSpace(t *testing.T) {
	doc := NewDocument("Body")
	b, err := NewBinding(doc)
	if err != nil {
		t.Fatal(err)
	}
	doc.InsertText(" ")
	snap, err := b.Snapshot()
	if err != nil || NewDocument(snap.String()).Text().String() != "Body " {
		t.Fatalf("pending space: %q, %v", snap.String(), err)
	}
	doc.InsertText("text")
	snap, err = b.Snapshot()
	if err != nil || snap.String() != "Body text" {
		t.Fatalf("after space: %q, %v", snap.String(), err)
	}
}
