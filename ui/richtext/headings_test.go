package richtext

import (
	"slices"
	"testing"
)

func TestHeadingIndexFollowsDocumentEdits(t *testing.T) {
	doc := NewDocument(ParseMarkdown("# First\n\nPlain\n\n## Last"))
	var index HeadingIndex
	check := func(want ...Heading) {
		t.Helper()
		if got := index.Update(doc); !slices.Equal(got, want) {
			t.Fatalf("headings = %+v, want %+v", got, want)
		}
	}
	first, last := Heading{0, 1, "First", "First"}, Heading{2, 2, "Last", "Last"}
	check(first, last)
	doc.Edit(func(e *Edit) {
		e.ReplaceString(0, 5, "Renamed", Attributes{})
		e.ReplaceString(8, 8, "Inserted\n", Attributes{})
	})
	renamed, shifted := Heading{0, 1, "Renamed", "Renamed"}, Heading{3, 2, "Last", "Last"}
	check(renamed, shifted)
	doc.Undo()
	check(first, last)
	doc.Redo()
	check(renamed, shifted)
	doc.Edit(func(e *Edit) { e.MoveParagraphs(3, 4, 0) })
	check(Heading{0, 2, "Last", "Last"}, Heading{1, 1, "Renamed", "Renamed"})
	doc.SetText(ParseMarkdown("### Replacement"))
	check(Heading{0, 3, "Replacement", "Replacement"})
}
