package mdeditor

import (
	"testing"

	"github.com/egoist/mygo/legacy/ui"
	"github.com/egoist/mygo/legacy/ui/richtext"
)

func TestSlashDetectionAndFilter(t *testing.T) {
	text := richtext.NewText("start /heading\nnext")
	if at, query := slashAt(text, 7); at != 6 || query != "" {
		t.Fatalf("slash after space = %d %q", at, query)
	}
	at, query := slashAt(text, 13)
	if at != 6 || query != "headin" {
		t.Fatalf("query = %d %q", at, query)
	}
	if at, _ := slashAt(text, 5); at >= 0 {
		t.Fatal("slash inside a word triggered")
	}
	if !fuzzySlash("h2", DefaultSlashItems()[2]) || fuzzySlash("not-a-block", DefaultSlashItems()[0]) {
		t.Fatal("fuzzy filter did not classify queries")
	}
}

func TestSlashKeyboardChoiceAndUndo(t *testing.T) {
	doc := NewDocument("")
	var view View
	tt := ui.NewTester(func(c *ui.Context) {
		view = Editor(c, doc, Options{Preset: Notion})
	}, 900, 600)
	tt.ClickAt(300, 350)
	tt.Type("/h2")
	if !view.state.slashOpen || view.state.slashQuery != "h2" {
		t.Fatalf("slash state = open %v, query %q", view.state.slashOpen, view.state.slashQuery)
	}
	if got := doc.Text().String(); got != "/h2" {
		t.Fatalf("menu changed text before choice: %q", got)
	}
	tt.Key(0, ui.KeyEnter)
	if style := doc.Text().ParagraphStyleAt(0); style.Heading != 2 || doc.Text().String() != "" {
		t.Fatalf("slash choice: style %+v, text %q", style, doc.Text().String())
	}
	if view.state.slashOpen {
		t.Fatal("choice did not close the menu")
	}
	doc.Undo()
	if got := doc.Text().String(); got != "/h2" || doc.Text().ParagraphStyleAt(0).Heading != 0 {
		t.Fatalf("one Undo did not restore typed query: %q, %+v", got, doc.Text().ParagraphStyleAt(0))
	}

	// Undoing the conversion reopens the same menu; Escape closes it without
	// deleting the typed source.
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	if view.state.slashOpen || doc.Text().String() != "/h2" {
		t.Fatalf("Escape: open %v, text %q", view.state.slashOpen, doc.Text().String())
	}
}

func TestSlashTableAndRuleAreOneUndoStep(t *testing.T) {
	for _, test := range []struct {
		name  string
		item  SlashItem
		check func(*testing.T, *Document)
	}{
		{"table", SlashItem{Kind: SlashTable}, func(t *testing.T, doc *Document) {
			if got := doc.Text().ParagraphCount(); got != 2 {
				t.Fatalf("%d paragraphs, want 2", got)
			}
			if got := doc.Text().ParagraphStyleAt(0); got.Row != richtext.HeaderRow || got.Columns != "--" {
				t.Fatalf("header = %+v", got)
			}
			if got := doc.Text().ParagraphStyleAt(2); got.Row != richtext.BodyRow {
				t.Fatalf("body = %+v", got)
			}
		}},
		{"rule", SlashItem{Kind: SlashRule}, func(t *testing.T, doc *Document) {
			if got := doc.Text().ParagraphStyleAt(0); !got.Rule {
				t.Fatalf("rule = %+v", got)
			}
			if got := doc.Text().ParagraphStyleAt(1); got.Rule {
				t.Fatalf("paragraph after rule = %+v", got)
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			doc := NewDocument("/abc")
			doc.SetSelection(0, 4)
			var state editorState
			if test.item.Kind == SlashTable {
				doc.Edit(func(e *richtext.Edit) { insertTable(e, 0, 4, 2, 2) })
			} else {
				applySlash(doc, &state, test.item, 0, 4)
			}
			test.check(t, doc)
			if !doc.CanUndo() {
				t.Fatal("slash command is not undoable")
			}
			doc.Undo()
			if got := doc.Text().String(); got != "/abc" {
				t.Fatalf("undo = %q", got)
			}
		})
	}
}

// What was typed after the slash comes first: Enter takes it, not an earlier
// item whose letters merely contain the query in order.
func TestSlashRanksTheBestMatchFirst(t *testing.T) {
	for query, want := range map[string]string{
		"math":  "Math",
		"table": "Table",
		"code":  "Code",
		"quote": "Quote",
		"toc":   "Table of contents",
		"h2":    "Heading 2",
	} {
		best, bestRank := "", 99
		for _, item := range englishMessages.Blocks {
			if rank := slashRank(query, item); rank >= 0 && rank < bestRank {
				best, bestRank = item.Title, rank
			}
		}
		if best != want {
			t.Errorf("/%s ranks %q first, want %q", query, best, want)
		}
	}
	if slashRank("math", SlashItem{Title: "Heading 3", Description: "Small section heading"}) != 2 {
		t.Error("letters in order only should rank last")
	}
}
