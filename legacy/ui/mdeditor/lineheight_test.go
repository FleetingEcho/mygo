package mdeditor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/legacy/ui"
)

// The toolbar's buttons step the height of the lines, which the text takes,
// kept with the document or given to the app.
func TestToolbarSetsLineHeight(t *testing.T) {
	for _, preset := range []Preset{Simple, Notion} {
		doc := NewDocument(strings.Repeat("A paragraph.\n\n", 5))
		tt := ui.NewTester(func(c *ui.Context) { Editor(c, doc, Options{Preset: preset}) }, 1200, 600)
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
		for range 3 {
			if err := tt.Click("Increase line height"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
		}
		if doc.lineHeight != 1.8 || second() <= before {
			t.Fatalf("preset %d: line height %v, second paragraph %v then %v", preset, doc.lineHeight, before, second())
		}
		if err := tt.Click("Line height"); err != nil {
			t.Fatal(err)
		}
		if after := second(); doc.lineHeight != 1.5 || after != before {
			t.Fatalf("preset %d: reset to %v, second paragraph %v then %v", preset, doc.lineHeight, before, after)
		}
		for range 20 {
			_ = tt.Click("Decrease line height")
			tt.Frame()
		}
		if doc.lineHeight != 1 {
			t.Fatalf("least line height %v", doc.lineHeight)
		}
	}
}

func TestLineHeightKeptByTheApp(t *testing.T) {
	doc := NewDocument("text")
	kept := float32(2)
	tt := ui.NewTester(func(c *ui.Context) {
		Editor(c, doc, Options{Preset: Notion, LineHeight: kept, OnLineHeight: func(h float32) { kept = h }})
	}, 900, 600)
	tt.Frame()
	if err := tt.Click("Increase line height"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if kept != 2.1 || doc.lineHeight != 0 {
		t.Fatalf("the app keeps %v, the document %v", kept, doc.lineHeight)
	}
}
