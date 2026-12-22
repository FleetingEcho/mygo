package mdeditor

import (
	"strings"
	"testing"
)

// Blocks of code next to each other are blocks of their own, and stay so as
// whole blocks are duplicated, deleted and moved.
func TestAdjacentCodeBlockOperations(t *testing.T) {
	fence := func(code ...string) string {
		var blocks []string
		for _, c := range code {
			if c == "text" {
				blocks = append(blocks, c)
			} else {
				blocks = append(blocks, "```go\n"+c+"\n```")
			}
		}
		return strings.Join(blocks, "\n\n")
	}
	for _, c := range []struct {
		name string
		from []string
		do   func(doc *Document, blocks []block)
		want []string
	}{
		{"duplicate", []string{"a", "b"}, func(d *Document, b []block) { duplicateBlock(d, b[0]) }, []string{"a", "a", "b"}},
		{"delete", []string{"a", "text", "b"}, func(d *Document, b []block) { deleteBlock(d, b[1]) }, []string{"a", "b"}},
		{"move down", []string{"a", "text", "b"}, func(d *Document, b []block) { moveBlock(d, b[0], 3) }, []string{"text", "b", "a"}},
		{"move up", []string{"a", "text", "b"}, func(d *Document, b []block) { moveBlock(d, b[2], 0) }, []string{"b", "a", "text"}},
	} {
		doc := NewDocument(fence(c.from...))
		blocks := (&editorState{doc: doc}).allBlocks()
		if len(blocks) != len(c.from) {
			t.Fatalf("%s: %d blocks, want %d", c.name, len(blocks), len(c.from))
		}
		c.do(doc, blocks)
		if got, want := doc.Markdown(), fence(c.want...); got != want {
			t.Errorf("%s: %q, want %q", c.name, got, want)
		}
	}
}
