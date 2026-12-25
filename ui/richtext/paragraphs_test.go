package richtext

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

func styledParagraphs(name string, n int) Text {
	var out []Paragraph
	for i := range n {
		p := Paragraph{}
		if i%3 != 2 {
			p.Runs = []Run{{Text: fmt.Sprintf("%s %d", name, i)}}
		}
		switch i % 4 {
		case 1:
			p.Style.Heading = 2
		case 2:
			p.Style.List, p.Style.Indent = Bullets, 1
		case 3:
			p.Style.CodeBlock = true
		}
		out = append(out, p)
	}
	return TextOf(out...)
}

func describeParagraphs(t Text, ids bool) []string {
	var out []string
	for _, p := range t.Paragraphs() {
		if !ids {
			p.Style.ID = ""
		}
		out = append(out, fmt.Sprintf("%+v", p))
	}
	return out
}

// Whole paragraphs are taken and put in as lists of them are, at the ends of
// the text and of none too; those around keep their IDs, and an undo takes it
// back.
func TestReplaceParagraphs(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 500 {
		n := 1 + r.IntN(7)
		doc := NewDocument(styledParagraphs("old", n))
		id := 0
		doc.IdentifyParagraphs(func() string { id++; return fmt.Sprint(id) })
		before := doc.Text()
		first := r.IntN(n + 1)
		end := first + r.IntN(n+1-first)
		with, added := Text{}, r.IntN(4)
		if added > 0 {
			with = styledParagraphs("new", added)
		}
		if got, want := describeParagraphs(before.SliceParagraphs(first, end), true), describeParagraphs(before, true)[first:end]; end > first && strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Fatalf("paragraphs %d to %d are %q, not %q", first, end, got, want)
		}
		version := doc.Version()
		doc.Edit(func(e *Edit) { e.ReplaceParagraphs(first, end, with) })
		after := doc.Text()

		name := fmt.Sprintf("%d to %d of %d for %d", first, end, n, added)
		was, now := describeParagraphs(before, true), describeParagraphs(after, true)
		var in []string
		if added > 0 {
			in = describeParagraphs(with, false)
		}
		if left := n - (end - first) + added; left == 0 {
			if len(now) != 1 || after.Len() != 0 {
				t.Fatalf("%s left %q", name, now)
			}
		} else {
			if len(now) != left || after.ParagraphCount() != left {
				t.Fatalf("%s left %d paragraphs, not %d", name, len(now), left)
			}
			tail := len(now) - (n - end)
			if strings.Join(now[:first], "\n") != strings.Join(was[:first], "\n") || strings.Join(now[tail:], "\n") != strings.Join(was[end:], "\n") {
				t.Fatalf("%s changed those around: %q, were %q", name, now, was)
			}
			if got := describeParagraphs(after, false)[first:tail]; strings.Join(got, "\n") != strings.Join(in, "\n") {
				t.Fatalf("%s put in %q, not %q", name, got, in)
			}
		}
		seen := map[string]bool{}
		for _, p := range after.Paragraphs() {
			if p.Style.ID == "" || seen[p.Style.ID] {
				t.Fatalf("%s: the ID %q", name, p.Style.ID)
			}
			seen[p.Style.ID] = true
		}
		if start, oldEnd, newEnd, ok := doc.ChangedSince(version); !ok ||
			before.Slice(0, start).String() != after.Slice(0, start).String() ||
			before.Slice(oldEnd, before.Len()).String() != after.Slice(newEnd, after.Len()).String() {
			t.Fatalf("%s: the change is %d to %d, %d (%v)", name, start, oldEnd, newEnd, ok)
		}
		if doc.CanUndo() {
			doc.Undo()
		}
		if got := describeParagraphs(doc.Text(), true); strings.Join(got, "\n") != strings.Join(was, "\n") {
			t.Fatalf("%s undone to %q, not %q", name, got, was)
		}
	}
}

// Styles change by paragraphs, an empty last one too.
func TestFormatParagraphRange(t *testing.T) {
	doc := NewDocument(NewText("a\nb\n"))
	doc.Edit(func(e *Edit) { e.FormatParagraphRange(1, 3, func(p *ParagraphStyle) { p.List = Bullets }) })
	var got []ListKind
	for _, p := range doc.Text().Paragraphs() {
		got = append(got, p.Style.List)
	}
	if fmt.Sprint(got) != fmt.Sprint([]ListKind{NoList, Bullets, Bullets}) {
		t.Fatalf("lists %v", got)
	}
}

// Blocks on the clipboard read back as they were, and words are not blocks.
func TestBlocksData(t *testing.T) {
	text := styledParagraphs("block", 6)
	got, ok := ReadBlocks(BlocksData(text))
	if !ok || !got.Equal(text) {
		t.Fatalf("read %q (%v)", describeParagraphs(got, true), ok)
	}
	if empty, ok := ReadBlocks(BlocksData(Text{})); !ok || empty.ParagraphCount() != 1 || empty.Len() != 0 {
		t.Fatalf("an empty block reads as %q (%v)", describeParagraphs(empty, true), ok)
	}
}
