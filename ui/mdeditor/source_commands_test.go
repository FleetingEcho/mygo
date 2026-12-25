package mdeditor

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// fidelitySource spells its blocks in ways the export would not, so that one
// written anew shows.
var fidelitySource = strings.Join(fidelityBlocks, "\n\n") + "\n"

var fidelityBlocks = []string{
	"Title Setext\n============",
	"Intro with __bold__ and a [ref link][r].",
	"* star one\n* star two",
	"| Name    | Value |\n|:--------|------:|\n| alpha   |     1 |\n| beta    |    22 |",
	"~~~go\nfunc a() {}\n~~~",
	"> quote line one\n> quote line two",
	"Last _paragraph_.",
	`[r]: https://example.com "Ref"`,
}

// editSource opens fidelitySource, edits it and returns the source then.
func editSource(t *testing.T, edit func(doc *Document, at func(string) int)) string {
	t.Helper()
	doc := NewDocument(fidelitySource)
	binding, err := NewBindingWithSource(doc, ui.NewTextBuffer(fidelitySource))
	if err != nil {
		t.Fatal(err)
	}
	edit(doc, func(word string) int {
		text := doc.Text().String()
		i := strings.Index(text, word)
		if i < 0 {
			t.Fatalf("no %q in %q", word, text)
		}
		return utf8.RuneCountInString(text[:i])
	})
	got, err := binding.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	return got.String()
}

// keeps reports the blocks of fidelitySource, but for those holding one of
// edited, that got no longer has as written.
func keeps(t *testing.T, got string, edited ...string) {
	t.Helper()
next:
	for _, block := range fidelityBlocks {
		for _, word := range edited {
			if strings.Contains(block, word) {
				continue next
			}
		}
		if !strings.Contains(got, block) {
			t.Errorf("rewrote %q:\n%s", block, got)
		}
	}
}

// The rows of a table that stay keep their cells' padding, and the blocks
// around the table their spelling.
func TestTableCommandsKeepTheSource(t *testing.T) {
	for _, test := range []struct {
		name string
		run  func(*richtext.Document)
		rows []string // lines of the table that must stand
	}{
		{"row below", func(d *richtext.Document) { d.AddTableRow(false) }, []string{"| Name    | Value |", "| alpha   |     1 |", "| beta    |    22 |"}},
		{"row above", func(d *richtext.Document) { d.AddTableRow(true) }, []string{"| Name    | Value |", "| alpha   |     1 |", "| beta    |    22 |"}},
		{"column after", (*richtext.Document).AddTableColumnAfter, nil},
		{"column before", (*richtext.Document).AddTableColumnBefore, nil},
		{"delete row", (*richtext.Document).DeleteTableRow, []string{"| Name    | Value |", "| beta    |    22 |"}},
		{"delete column", (*richtext.Document).DeleteTableColumn, nil},
		{"delete table", (*richtext.Document).DeleteTable, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := editSource(t, func(doc *Document, at func(string) int) {
				p := at("alpha")
				doc.SetSelection(p, p)
				test.run(doc.Rich())
			})
			if got == fidelitySource {
				t.Fatal("nothing changed")
			}
			keeps(t, got, "| Name")
			for _, row := range test.rows {
				if !strings.Contains(got, row) {
					t.Errorf("rewrote the row %q:\n%s", row, got)
				}
			}
		})
	}
}

// Delete, duplicate and drag, of the block handles, leave the other blocks as
// they were written.
func TestBlockCommandsKeepTheSource(t *testing.T) {
	for _, target := range []string{"Title", "Intro", "star two", "alpha", "func a", "quote line", "Last"} {
		for _, command := range []string{"delete", "duplicate", "drag to the top", "drag to the end"} {
			t.Run(command+" "+target, func(t *testing.T) {
				got := editSource(t, func(doc *Document, at func(string) int) {
					var boxes []richtext.ParagraphBox
					for start := range doc.Text().Paragraphs() {
						boxes = append(boxes, richtext.ParagraphBox{Index: len(boxes), Start: start, Height: 20})
					}
					p := at(target)
					blocks := (&editorState{doc: doc}).shownBlocks(boxes)
					b, ok := blockAt(blocks, strings.Count(doc.Text().Slice(0, p).String(), "\n"))
					if !ok {
						t.Fatal("no block")
					}
					switch command {
					case "delete":
						deleteBlock(doc, b)
					case "duplicate":
						duplicateBlock(doc, b)
					case "drag to the top":
						moveBlock(doc, b, 0)
					default:
						moveBlock(doc, b, len(boxes))
					}
				})
				switch command {
				case "delete":
					keeps(t, got, target)
				case "duplicate":
					keeps(t, got)
					switch target {
					case "func a":
						if strings.Count(got, "```go")+strings.Count(got, "~~~go") != 2 {
							t.Errorf("the copy of the code is not a block of its own:\n%s", got)
						}
					case "star two":
						if !strings.Contains(got, "* star two\n* star two") {
							t.Errorf("the copy of the item is not in its list:\n%s", got)
						}
					case "quote line":
						if strings.Count(got, "> quote line one") != 2 {
							t.Errorf("no copy of the quotation:\n%s", got)
						}
					}
				default:
					// A list's item may leave its list; the rest stays.
					if target == "star two" {
						keeps(t, got, target)
					} else {
						keeps(t, got)
					}
				}
				if !strings.Contains(got, fidelityBlocks[len(fidelityBlocks)-1]) {
					t.Errorf("lost the link's definition:\n%s", got)
				}
			})
		}
	}
}
