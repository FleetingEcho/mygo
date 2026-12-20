package mdeditor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func TestSpreadsheetPaste(t *testing.T) {
	const src = "| Name | Value |\n| :--- | ---: |\n| **保留** | old |\n\nTail\n"
	doc := NewDocument(src)
	binding, err := NewBindingWithSource(doc, ui.NewTextBuffer(src))
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(func() { Editor(doc, Options{Binding: binding, Preset: Notion}) }, 900, 600)
	if err := tt.Focus("Markdown document"); err != nil {
		t.Fatal(err)
	}
	before := doc.Text()
	at := len([]rune("Name\tValue\n保留\to"))
	doc.SetSelection(at, at)
	tt.Frame()
	const cells = "甲\t\t乙\r\n\"hello\nworld\"\t\"x\"\"y\"\t42\r\n"
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.HTML, []byte("<table><tr><td>wrong</td></tr></table>")), transfer.Bytes(transfer.Text, []byte(cells)))))
	tt.Key(ui.Cmd, ui.KeyV)
	const want = "Name\tValue\t\t\n保留\t甲\t\t乙\n\thello\u2028world\tx\"y\t42\nTail"
	if got := doc.Text().String(); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if !doc.Text().AttributesAt(len([]rune("Name\tValue\t\t\n"))).Bold() {
		t.Fatal("lost formatting outside grid")
	}
	if got := doc.Text().ParagraphStyleAt(0).Columns; got != "lr--" {
		t.Fatalf("alignments %q", got)
	}
	if a, c := doc.Selection(); a != c || c != len([]rune(want))-5 {
		t.Fatalf("caret %d %d", a, c)
	}
	saved, err := binding.Snapshot()
	if err != nil || NewDocument(saved.String()).Text().String() != want {
		t.Fatalf("reopen %q: %v", saved.String(), err)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if !doc.Text().Equal(before) {
		t.Fatalf("undo %q", doc.Text().String())
	}
	restored, err := binding.Snapshot()
	if err != nil || restored.String() != src {
		t.Fatalf("undo source: %q %v", restored.String(), err)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if doc.Text().String() != want {
		t.Fatalf("redo %q", doc.Text().String())
	}
}

func TestSpreadsheetCells(t *testing.T) {
	for _, s := range []string{"text", "\n", "a\nb", "a\tb\nc", "\"a\tb\"", "a\t\"unterminated"} {
		if grid := spreadsheetCells(s); grid != nil {
			t.Errorf("ordinary paste %q parsed as %v", s, grid)
		}
	}
	for _, s := range []string{"\t\t", "a\t\t\r\n", "a\tb\t\n\t\t\n"} {
		rows := spreadsheetCells(s)
		if len(rows) == 0 || len(rows[0]) != 3 || !strings.HasSuffix(strings.Join(rows[0], "\t"), "\t") {
			t.Errorf("lost empty cells in %q: %v", s, rows)
		}
	}
}

func TestPasteCellsKeepsUnselectedColumns(t *testing.T) {
	doc := NewDocument("| A | B | C |\n|---|---|---|\n| first | second | **third** |")
	tt := ui.NewTester(func() { Editor(doc) }, 800, 500)
	if err := tt.Focus("Markdown document"); err != nil {
		t.Fatal(err)
	}
	doc.SetSelection(6, 6)
	tt.Frame()
	tt.SetClipboard("one\ttwo")
	tt.Key(ui.Cmd, ui.KeyV)
	if got := doc.Text().String(); got != "A\tB\tC\none\ttwo\tthird" || !doc.Text().AttributesAt(doc.Text().Len()-1).Bold() {
		t.Fatalf("paste %q", got)
	}
	if doc.Text().ParagraphStyleAt(6).Row != richtext.BodyRow {
		t.Fatal("lost body row")
	}
}

func TestSpreadsheetPasteBypass(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		mods         ui.Modifiers
		want         string
	}{
		{"match style", "| A | B |\n|---|---|\n| x | y |", ui.Cmd | ui.Shift, "A\tB\nxone two\ty"},
		{"code", "```\n12345\n```", ui.Cmd, "12345one\ttwo"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := NewDocument(tc.source)
			tt := ui.NewTester(func() { Editor(doc) }, 800, 500)
			if err := tt.Focus("Markdown document"); err != nil {
				t.Fatal(err)
			}
			doc.SetSelection(5, 5)
			tt.Frame()
			tt.SetClipboard("one\ttwo")
			tt.Key(tc.mods, ui.KeyV)
			if got := doc.Text().String(); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
