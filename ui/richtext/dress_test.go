package richtext

import (
	"strings"
	"testing"
)

// What attachments show is no edit: it makes no step of undo, and the steps
// there are keep it.
func TestDressAttachments(t *testing.T) {
	doc := NewDocument(ParseMarkdown("![A](a.png)\n\ntext"))
	version := doc.Version()
	dress := func(n int) {
		doc.DressAttachments(func(at *Attachment) *Attachment {
			b := *at
			b.Data = n
			return &b
		})
	}
	data := func() any { return doc.Text().AttributesAt(0).Attachment.Data }
	dress(1)
	if doc.CanUndo() || data() != 1 || doc.Version() == version {
		t.Fatalf("undo %v, data %v", doc.CanUndo(), data())
	}
	n := doc.Text().Len()
	doc.Edit(func(e *Edit) { e.ReplaceString(n, n, "!", Attributes{}) })
	dress(2)
	doc.Undo()
	if got := doc.Text().String(); strings.HasSuffix(got, "!") || data() != 2 {
		t.Fatalf("undone to %q, data %v", got, data())
	}
	dress(3)
	doc.Redo()
	if got := doc.Text().String(); !strings.HasSuffix(got, "!") || data() != 3 {
		t.Fatalf("redone to %q, data %v", got, data())
	}
	version = doc.Version()
	doc.DressAttachments(func(at *Attachment) *Attachment { return at })
	if doc.Version() != version {
		t.Error("dressing nothing changed the document")
	}
}
