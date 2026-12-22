package mdeditor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The toolbar's drop-down sets the height of the lines, which the text takes,
// kept with the document or given to the app.
func TestToolbarSetsLineHeight(t *testing.T) {
	for _, preset := range []Preset{Simple, Notion} {
		doc := NewDocument(strings.Repeat("A paragraph.\n\n", 5))
		tt := ui.NewTester(func() { Editor(doc, Options{Preset: preset}) }, 1200, 600)
		tt.Frame()
		second := func() float32 {
			tt.Frame()
			r, _ := doc.RangeRects(13, 14)
			if len(r) == 0 {
				t.Fatal("no second paragraph")
			}
			return r[0].Y
		}
		before := second()
		choose := func(height string) {
			t.Helper()
			chooseOption(t, tt, "Line height", height)
		}
		choose("↕ 1.8")
		if doc.lineHeight != 1.8 || second() <= before {
			t.Fatalf("preset %d: line height %v, second paragraph %v then %v", preset, doc.lineHeight, before, second())
		}
		choose("↕ 1.5")
		if after := second(); doc.lineHeight != 1.5 || after != before {
			t.Fatalf("preset %d: reset to %v, second paragraph %v then %v", preset, doc.lineHeight, before, after)
		}
		choose("↕ 1.0")
		if doc.lineHeight != 1 {
			t.Fatalf("least line height %v", doc.lineHeight)
		}
	}
}

func TestLineHeightKeptByTheApp(t *testing.T) {
	doc := NewDocument("text")
	kept := float32(2)
	tt := ui.NewTester(func() {
		Editor(doc, Options{Preset: Notion, LineHeight: kept, OnLineHeight: func(h float32) { kept = h }})
	}, 900, 600)
	tt.Frame()
	chooseOption(t, tt, "Line height", "↕ 2.5")
	if kept != 2.5 || doc.lineHeight != 0 {
		t.Fatalf("the app keeps %v, the document %v", kept, doc.lineHeight)
	}
}

// chooseOption opens the drop-down named label and chooses option.
func chooseOption(t *testing.T, tt *ui.Tester, label, option string) {
	t.Helper()
	for _, name := range []string{label, option} {
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
}

// A height of the app's own that the drop-down does not offer shows in it.
func TestLineHeightOfTheAppsOwn(t *testing.T) {
	doc := NewDocument("text")
	tt := ui.NewTester(func() {
		Editor(doc, Options{Preset: Notion, LineHeight: 1.9, OnLineHeight: func(float32) {}})
	}, 900, 600)
	tt.Frame()
	if err := tt.Click("Line height"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("↕ 1.9"); !ok {
		t.Fatal("the app's height is not offered")
	}
}
