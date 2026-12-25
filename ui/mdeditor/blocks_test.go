package mdeditor

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func TestVisibleBlocksGroupRuns(t *testing.T) {
	text := richtext.TextOf(
		richtext.Paragraph{Style: richtext.ParagraphStyle{CodeBlock: true, CodeInfo: "go"}, Runs: []richtext.Run{{Text: "one"}}},
		richtext.Paragraph{Style: richtext.ParagraphStyle{CodeBlock: true, CodeInfo: "go"}, Runs: []richtext.Run{{Text: "two"}}},
		richtext.Paragraph{Style: richtext.ParagraphStyle{List: richtext.Bullets}, Runs: []richtext.Run{{Text: "item one"}}},
		richtext.Paragraph{Style: richtext.ParagraphStyle{List: richtext.Bullets}, Runs: []richtext.Run{{Text: "item two"}}},
		richtext.Paragraph{Style: richtext.ParagraphStyle{Quote: true, Callout: "NOTE"}, Runs: []richtext.Run{{Text: "alert one"}}},
		richtext.Paragraph{Style: richtext.ParagraphStyle{Quote: true, Callout: "NOTE"}, Runs: []richtext.Run{{Text: "alert two"}}},
	)
	var boxes []richtext.ParagraphBox
	for start := range text.Paragraphs() {
		boxes = append(boxes, richtext.ParagraphBox{Index: len(boxes), Start: start, Top: float32(len(boxes) * 10), Height: 10})
	}
	state := &editorState{doc: NewRichDocument(text)}
	blocks := state.shownBlocks(boxes)
	if len(blocks) != 4 {
		t.Fatalf("%d blocks, want code, two items and callout: %#v", len(blocks), blocks)
	}
	if blocks[0].End != 2 || blocks[3].End != 6 {
		t.Fatalf("group ends = %d, %d", blocks[0].End, blocks[3].End)
	}
}

func TestMoveBlockPreservesIDsAndUndo(t *testing.T) {
	doc := NewRichDocument(richtext.TextOf(
		richtext.Paragraph{Style: richtext.ParagraphStyle{ID: "a"}, Runs: []richtext.Run{{Text: "A"}}},
		richtext.Paragraph{Style: richtext.ParagraphStyle{ID: "b"}, Runs: []richtext.Run{{Text: "B"}}},
		richtext.Paragraph{Style: richtext.ParagraphStyle{ID: "c"}, Runs: []richtext.Run{{Text: "C"}}},
	))
	before := doc.Text()
	moveBlock(doc, block{Index: 0, End: 1}, 2)
	if got := doc.Text().String(); got != "B\nA\nC" {
		t.Fatalf("move = %q", got)
	}
	for i, id := range []string{"b", "a", "c"} {
		if got := doc.Text().ParagraphStyleAt(i * 2).ID; got != id {
			t.Errorf("paragraph %d ID = %q, want %q", i, got, id)
		}
	}
	if !doc.CanUndo() {
		t.Fatal("move is not undoable")
	}
	doc.Undo()
	if !doc.Text().Equal(before) {
		t.Fatalf("undo = %q, want original", doc.Text().String())
	}
	doc.Redo()
	if got := doc.Text().String(); got != "B\nA\nC" {
		t.Fatalf("redo = %q", got)
	}

	undoVersion := doc.Version()
	moveBlock(doc, block{Index: 0, End: 1}, 0)
	if doc.Version() != undoVersion {
		t.Fatal("no-op move created an undo step")
	}
}

func TestMoveBlockPreservesEmptyParagraphsAndFormatting(t *testing.T) {
	first := richtext.Paragraph{Style: richtext.ParagraphStyle{ID: "first", Heading: 2}, Runs: []richtext.Run{{Text: "日本語"}}}
	empty := richtext.Paragraph{Style: richtext.ParagraphStyle{ID: "empty"}}
	last := richtext.Paragraph{Style: richtext.ParagraphStyle{ID: "last"}, Runs: []richtext.Run{{Text: "last", Attributes: richtext.Attributes{Italic: true}}}}
	original := richtext.TextOf(first, empty, last)
	doc := NewRichDocument(original)
	moveBlock(doc, block{Index: 1, End: 3}, 0)
	if want := richtext.TextOf(empty, last, first); !doc.Text().Equal(want) {
		t.Fatalf("move to start = %v, want %v", doc.Text().String(), want.String())
	}
	moveBlock(doc, block{Index: 0, End: 2}, 3)
	if !doc.Text().Equal(original) {
		t.Fatalf("move to end = %v, want %v", doc.Text().String(), original.String())
	}
}

func TestDuplicateDeleteAndInsertBelow(t *testing.T) {
	doc := NewRichDocument(richtext.TextOf(
		richtext.Paragraph{Style: richtext.ParagraphStyle{ID: "keep"}, Runs: []richtext.Run{{Text: "A"}}},
		richtext.Paragraph{Style: richtext.ParagraphStyle{ID: "other"}, Runs: []richtext.Run{{Text: "B"}}},
	))
	duplicateBlock(doc, block{Index: 0, End: 1})
	if got := doc.Text().String(); got != "A\nA\nB" {
		t.Fatalf("duplicate = %q", got)
	}
	if doc.Text().ParagraphStyleAt(2).ID != "" || doc.Text().ParagraphStyleAt(0).ID != "keep" {
		t.Fatal("duplicate did not preserve source identity exclusively")
	}
	insertBlockBelow(doc, block{Index: 0, End: 1, EndAt: 1}, SlashItem{Kind: SlashText}, doc.Text())
	if got := doc.Text().String(); got != "A\n\nA\nB" {
		t.Fatalf("insert below = %q", got)
	}
	deleteBlock(doc, block{Index: 1, End: 2})
	if got := doc.Text().String(); got != "A\nA\nB" {
		t.Fatalf("delete = %q", got)
	}
	doc.Undo()
	if got := doc.Text().String(); got != "A\n\nA\nB" {
		t.Fatalf("delete undo = %q", got)
	}
}

func TestBubbleMenuFormatsSelection(t *testing.T) {
	doc := NewDocument("Hello")
	doc.SetSelection(0, 5)
	tt := ui.NewTester(func() {
		Editor(doc, Options{Bubble: true, Toolbar: &ToolbarOptions{}})
	}, 800, 500)
	tt.Frame()
	if err := tt.Click("Bold"); err != nil {
		t.Fatal(err)
	}
	if got := doc.Text().AttributesAt(1).Weight; got != 700 {
		t.Fatalf("bubble bold weight = %d", got)
	}
}

func TestHandlesInsertAndOutline(t *testing.T) {
	doc := NewDocument("# Heading\n\nBody")
	var view View
	var bounds ui.Rect
	tt := ui.NewTester(func() {
		view = Editor(doc, Options{Preset: Notion})
		trackBounds(&bounds, view)
	}, 900, 600)
	openInsert := func() {
		t.Helper()
		first := doc.VisibleParagraphs()[0]
		tt.MoveTo(ui.Point{X: bounds.X + 80, Y: bounds.Y + first.Top + first.Height/2})
		if err := tt.Click("Insert block below"); err != nil {
			t.Fatal(err)
		}
	}
	openInsert()
	if got := doc.Text().ParagraphCount(); got != 2 || doc.CanUndo() {
		t.Fatalf("opening the menu edited the document: %d paragraphs, undo %v", got, doc.CanUndo())
	}
	tt.Key(0, ui.KeyEscape)
	if doc.Text().String() != "Heading\nBody" || doc.CanUndo() {
		t.Fatal("dismissing the menu edited the document")
	}
	openInsert()
	if err := tt.Click("Heading 2"); err != nil {
		t.Fatal(err)
	}
	if text := doc.Text(); text.String() != "Heading\n\nBody" || text.ParagraphStyleAt(len("Heading\n")).Heading != 2 {
		t.Fatalf("choice did not insert a new H2 below the block: %q", text.String())
	}
	if !tt.Focused("Markdown document") {
		t.Fatal("choosing a block did not focus the new line")
	}
	doc.Undo()
	if doc.Text().String() != "Heading\nBody" || doc.CanUndo() {
		t.Fatal("one undo did not remove the inserted block")
	}
	tt.Frame()
	rail, ok := tt.Find("Table of contents")
	if !ok {
		t.Fatal("outline rail is missing")
	}
	tt.MoveTo(ui.Point{X: rail.X + rail.W/2, Y: rail.Y + rail.H/2})
	tt.Frame()
	if _, ok := tt.Find("Heading"); !ok {
		t.Fatal("outline did not name the tick")
	}
}
