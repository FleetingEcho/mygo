package mdeditor

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func TestTableDialogAndCellNavigation(t *testing.T) {
	doc := NewDocument("")
	var bounds ui.Rect
	tt := ui.NewTester(func() {
		trackBounds(&bounds, Editor(doc, Options{Preset: Notion}))
	}, 900, 600)
	tt.Frame() // what is beside the text shows once it is measured
	tt.ClickAt(ui.Point{X: 320, Y: 130})
	tt.Type("/table")
	tt.Key(0, ui.KeyEnter)
	if got := doc.Text().String(); got != "/table" {
		t.Fatalf("opening table dialog edited text: %q", got)
	}
	for _, field := range []struct{ label, value string }{{"Number of rows", "4"}, {"Number of columns", "5"}} {
		box, ok := tt.Find(field.label)
		if !ok {
			t.Fatalf("missing %s input", field.label)
		}
		tt.ClickAt(ui.Point{X: box.X + 10, Y: box.Y + box.H/2})
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type(field.value)
	}
	if err := tt.Click("Insert table"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Split(doc.Text().String(), "\n"); len(got) != 4 || got[0] != "\t\t\t\t" || got[3] != got[0] {
		t.Fatalf("table = %q, want four rows of five columns", got)
	}
	tt.Type("one")
	tt.Key(0, ui.KeyTab)
	tt.Type("two")
	tt.Key(0, ui.KeyTab)
	tt.Type("three")
	if got, _, _ := strings.Cut(doc.Text().String(), "\n"); got != "one\ttwo\tthree\t\t" {
		t.Fatalf("third cell was not editable: %q", got)
	}
	caret, ok := doc.CaretRect()
	if !ok {
		t.Fatal("caret not visible in the third cell")
	}
	tt.ClickAt(ui.Point{X: bounds.X + caret.X + 2, Y: bounds.Y + caret.Y + caret.H/2})
	tt.Type("!")
	if got, _, _ := strings.Cut(doc.Text().String(), "\n"); got != "one\ttwo\tthree!\t\t" {
		t.Fatalf("click did not place the caret in the third cell: %q", got)
	}
}

func TestTablePlusMenuCanCancel(t *testing.T) {
	doc := NewDocument("Existing")
	tt := ui.NewTester(func() { Editor(doc, Options{Preset: Notion}) }, 900, 600)
	tt.Frame()
	if err := tt.Click("Insert block below"); err != nil {
		t.Fatal(err)
	}
	if err := choose(tt, "Table"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("Columns"); !ok || doc.Text().String() != "Existing" || doc.CanUndo() {
		t.Fatal("table menu did not defer insertion until confirmation")
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	if doc.Text().String() != "Existing" || doc.CanUndo() {
		t.Fatal("cancel edited the document")
	}
}

func TestTableActionsAndLegacyThirdColumn(t *testing.T) {
	var text richtext.Text
	if err := json.Unmarshal([]byte(`{"paragraphs":[{"style":{"Row":1,"columns":"l|r"},"runs":[{"text":"a\tb"}]},{"style":{"Row":2,"columns":"l|r"},"runs":[{"text":"c\td"}]}]}`), &text); err != nil {
		t.Fatal(err)
	}
	if text.String() != "a\tb\t\nc\td\t" {
		t.Fatalf("loaded table is missing a physical third cell: %q", text.String())
	}
	doc := NewRichDocument(text)
	doc.SetSelection(3, 3)
	tt := ui.NewTester(func() { Editor(doc, Options{Preset: Notion}) }, 900, 600)
	tt.Frame()
	choose := func(label string) {
		t.Helper()
		if err := tt.Click("Table actions"); err != nil {
			t.Fatal(err)
		}
		if err := choose(tt, label); err != nil {
			t.Fatal(err)
		}
	}
	choose("Add column to the right")
	if got := doc.Text().String(); got != "a\tb\t\t\nc\td\t\t" {
		t.Fatalf("inserted column: %q", got)
	}
	choose("Add row above")
	if got := doc.Text(); got.String() != "\t\t\t\na\tb\t\t\nc\td\t\t" || got.ParagraphStyleAt(0).Row != richtext.HeaderRow || got.ParagraphStyleAt(4).Row != richtext.BodyRow {
		t.Fatalf("inserted top row: %q", got.String())
	}
	choose("Add row below")
	if got := doc.Text().String(); got != "\t\t\t\n\t\t\t\na\tb\t\t\nc\td\t\t" {
		t.Fatalf("inserted middle row: %q", got)
	}
	last := doc.Text().Len()
	doc.SetSelection(last, last)
	tt.Frame()
	choose("Add row below")
	if got := doc.Text().String(); got != "\t\t\t\n\t\t\t\na\tb\t\t\nc\td\t\t\n\t\t\t" {
		t.Fatalf("inserted bottom row: %q", got)
	}
	doc.Undo()
	if doc.Text().ParagraphCount() != 4 {
		t.Fatal("one Undo did not remove the new row")
	}
}

func TestTableDeletionFromActions(t *testing.T) {
	doc := NewDocument("Before\n\n| Name | State | Time |\n| :--- | :---: | ---: |\n| A | **Ready** | today |\n| B | Open | tomorrow |\n\nAfter")
	start := len("Before\n")
	doc.SetSelection(start, start)
	tt := ui.NewTester(func() { Editor(doc, Options{Preset: Notion}) }, 900, 600)
	tt.Frame()
	choose := func(label string) {
		t.Helper()
		if err := tt.Click("Table actions"); err != nil {
			t.Fatal(err)
		}
		if err := choose(tt, label); err != nil {
			t.Fatal(err)
		}
	}
	before := doc.Text()
	choose("Delete row")
	if text := doc.Text(); text.String() != "Before\nA\tReady\ttoday\nB\tOpen\ttomorrow\nAfter" || text.ParagraphStyleAt(start).Row != richtext.HeaderRow || text.AttributesAt(start+2).Weight != 700 {
		t.Fatalf("deleting the header lost the next row's style or text: %q", text.String())
	}
	undo := func() {
		t.Helper()
		doc.Undo()
		tt.Frame()
		if !doc.Text().Equal(before) {
			t.Fatal("one Undo did not restore the table")
		}
	}
	undo()
	cell := start + len("Name\t")
	doc.SetSelection(cell, cell)
	tt.Frame()
	choose("Delete column")
	if text := doc.Text(); text.String() != "Before\nName\tTime\nA\ttoday\nB\ttomorrow\nAfter" || text.ParagraphStyleAt(start).Columns != "lr" {
		t.Fatalf("deleting the middle column gave %q (%s)", text.String(), text.ParagraphStyleAt(start).Columns)
	}
	undo()
	choose("Delete table")
	if got := doc.Text().String(); got != "Before\nAfter" {
		t.Fatalf("deleting the table left %q", got)
	}
	undo()
}

func TestDeletingLastTableColumnKeepsFollowingParagraph(t *testing.T) {
	doc := NewDocument("| One |\n| --- |\n| Two |\n\nAfter")
	before := doc.Text()
	doc.SetSelection(0, 0)
	doc.DeleteTableColumn()
	if got := doc.Text(); got.String() != "After" || got.ParagraphStyleAt(0).Row != richtext.NoRow {
		t.Fatalf("deleting the last column left %q with style %+v", got.String(), got.ParagraphStyleAt(0))
	}
	doc.Undo()
	if !doc.Text().Equal(before) {
		t.Fatal("one Undo did not restore the one-column table")
	}
}

// Enter in the size dialog inserts the table, as in any small form.
func TestTableDialogInsertsOnEnter(t *testing.T) {
	doc := NewDocument("")
	tt := ui.NewTester(func() { Editor(doc, Options{Preset: Notion}) }, 900, 600)
	tt.Frame()
	tt.ClickAt(ui.Point{X: 320, Y: 130})
	tt.Type("/table")
	tt.Key(0, ui.KeyEnter)
	if _, ok := tt.Find("Number of rows"); !ok {
		t.Fatal("the dialog did not open")
	}
	tt.Key(0, ui.KeyEnter)
	if got := strings.Split(doc.Text().String(), "\n"); len(got) != 2 {
		t.Fatalf("Enter in the dialog left %q, want a table of two rows", got)
	}
	if _, ok := tt.Find("Number of rows"); ok {
		t.Fatal("the dialog stayed open")
	}
}
