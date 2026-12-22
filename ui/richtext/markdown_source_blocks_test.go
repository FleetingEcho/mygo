package richtext

import (
	"strings"
	"testing"
)

// untidy is a source spelled in ways the export would not: each block of it an
// edit leaves alone must stay as written.
const untidy = `Title Setext
============

Intro with __bold__, _italic_ and a [ref link][r].
This line is soft wrapped by hand.
Hard break here  
next line.

* star one
* star two
    * nested four spaces

1. same
1. same again
1. third

- [ ] task open

| Name    | Value |
|:--------|------:|
| alpha   |     1 |

~~~go
func a() {}
~~~

> quote line one
> quote line two

***

Last __paragraph__ with [ref][r].

[r]: https://example.com "Ref"
`

// Deleting or moving a block rewrites no other, and no link definition is lost.
func TestMarkdownSourceKeepsSpellingOfUntouchedBlocks(t *testing.T) {
	kept := []string{
		"Title Setext\n============",
		"Intro with __bold__, _italic_ and a [ref link][r].\nThis line is soft wrapped by hand.\nHard break here  \nnext line.",
		"| Name    | Value |\n|:--------|------:|\n| alpha   |     1 |",
		"~~~go\nfunc a() {}\n~~~",
		"> quote line one\n> quote line two",
		`[r]: https://example.com "Ref"`,
	}
	for _, target := range []string{"Title", "Intro", "task open", "func a", "quote line", "Last"} {
		for _, move := range []bool{false, true} {
			options := MarkdownSourceOptions{PreserveSoftBreaks: true, Extensions: true}
			source, err := NewMarkdownSourceWithOptions(NewDocument(ParseMarkdownWith(untidy, options.markdown())), nil, options)
			if err != nil {
				t.Fatal(err)
			}
			source.Raw().Set(untidy)
			if _, err := source.Sync(); err != nil {
				t.Fatal(err)
			}
			doc := source.Rich()
			text := doc.Text().String()
			before := text[:strings.Index(text, target)]
			at, paragraph := len([]rune(before)), strings.Count(before, "\n")
			doc.Edit(func(e *Edit) {
				start, end := e.Text().ParagraphRange(at)
				switch {
				case move && paragraph > 0:
					e.MoveParagraphs(paragraph, paragraph+1, 0)
				case move:
					e.MoveParagraphs(paragraph, paragraph+1, e.Text().ParagraphCount())
				case end >= e.Text().Len():
					e.Replace(start-1, end, Text{})
				default:
					e.Replace(start, end+1, Text{})
				}
			})
			if _, err := source.Sync(); err != nil {
				t.Fatal(err)
			}
			got := source.Raw().String()
			for _, block := range kept {
				// The block edited, and no other, may change.
				if !strings.Contains(block, target) && !strings.Contains(got, block) {
					t.Errorf("move %v of %q rewrote %q:\n%s", move, target, block, got)
				}
			}
		}
	}
}
