package mdeditor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func TestBindingViewChangedTerminatesAfterSync(t *testing.T) {
	doc := NewDocument("Start")
	binding, err := NewBinding(doc)
	if err != nil {
		t.Fatal(err)
	}
	notified := 0
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Fill().Children(func() {
			raw := binding.RawEditor(c)
			raw.Fill()
			rich := Editor(c.Key("rich"), doc)
			if _, err := binding.Synchronize(raw, rich); err != nil {
				t.Error(err)
			}
			if rich.Changed() {
				notified++
			}
		})
	}, 1000, 600)
	if notified != 0 {
		t.Fatalf("initial build reported %d changes", notified)
	}
	if err := tt.Click("Raw Markdown"); err != nil {
		t.Fatal(err)
	}
	tt.Type("!")
	if notified != 1 {
		t.Fatalf("raw edit reported %d changes, want 1", notified)
	}
	for range 3 {
		tt.Frame()
	}
	if notified != 1 {
		t.Fatalf("idle builds reported %d redundant changes", notified-1)
	}
	if got := doc.Text().String(); got != "Start!" {
		t.Fatalf("document = %q, want Start!", got)
	}
}

func TestBindingRejectsMismatchedViews(t *testing.T) {
	firstDoc, secondDoc := NewDocument("first"), NewDocument("second")
	first, err := NewBinding(firstDoc)
	if err != nil {
		t.Fatal(err)
	}
	var syncErr error
	ui.NewTester(func(c *ui.Context) {
		raw := first.RawEditor(c)
		rich := Editor(c.Key("second"), secondDoc)
		_, syncErr = first.Synchronize(raw, rich)
	}, 900, 500)
	if syncErr == nil || !strings.Contains(syncErr.Error(), "different Document") {
		t.Fatalf("mismatched synchronization error = %v", syncErr)
	}
}

func TestBindingPreservesExactNoncanonicalSource(t *testing.T) {
	doc := NewDocument("Heading\n======")
	binding, err := NewBinding(doc)
	if err != nil {
		t.Fatal(err)
	}
	const rawText = "Heading\n======"
	tt := ui.NewTester(func(c *ui.Context) {
		raw := binding.RawEditor(c)
		rich := Editor(c.Key("rich"), doc)
		if _, err := binding.Synchronize(raw, rich); err != nil {
			t.Error(err)
		}
	}, 1000, 600)
	binding.Buffer().Set(rawText)
	tt.Frame()
	doc.Edit(func(edit *richtext.Edit) {
		edit.FormatParagraphs(0, 0, func(style *richtext.ParagraphStyle) { style.Align = ui.Center })
	})
	tt.Frame()
	if got := binding.Buffer().String(); got != rawText {
		t.Fatalf("rich-only format normalized source: %q, want %q", got, rawText)
	}
}
