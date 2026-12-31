package richtext

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// readmeEmoji are the shortcodes these tests know.
func readmeEmoji(name string) string {
	return map[string]string{"rocket": "🚀", "+1": "👍"}[name]
}

func readReadme(s string) Text {
	return ParseMarkdownWith(s, MarkdownOptions{Extensions: true, PreserveSoftBreaks: true, Emoji: readmeEmoji})
}

// TestReadmeMarkdownRoundTrips checks that what READMEs use is written so that
// it reads back the same.
func TestReadmeMarkdownRoundTrips(t *testing.T) {
	for _, s := range []string{
		"1. one\n2. two\n\n   ```\n   x\n   ```\n3. three\n\n   under\n4. four\n",
		"3. three\n4. four\n",
		"> [!CAUTION]\n> text\n>\n> - a\n>   - b\n>\n> after\n",
		"> [!TIP]\n> one\n\n> [!NOTE]\n> two\n",
		"- ### Heading\n  - [ ] child\n",
		"- [ ] # a\n",
		"go :rocket: **bold :+1:** and `:rocket:` at 10:30:45\n",
		"## Fast :rocket:\n",
		"<img src=\"a.png\" width=\"50%\">\n",
		"<table><tr><td align=\"center\">a</td><td align=\"right\">b</td></tr><tr><td>c</td><td>d</td></tr></table>\n",
	} {
		text := readReadme(s)
		again := readReadme(text.Markdown())
		was, err := json.Marshal(text)
		if err != nil {
			t.Fatal(err)
		}
		if now, err := json.Marshal(again); err != nil || !bytes.Equal(was, now) {
			t.Errorf("%q is written %q, which reads as something else", s, text.Markdown())
		}
	}
}

func TestReadmeStructure(t *testing.T) {
	styles := func(s string) (out []ParagraphStyle) {
		for _, p := range readReadme(s).Paragraphs() {
			out = append(out, p.Style)
		}
		return out
	}
	if st := styles("3. a\n4. b\n"); st[0].Start != 3 || st[1].Start != 0 {
		t.Errorf("a list from 3 starts at %d, then %d", st[0].Start, st[1].Start)
	}
	if st := styles("- ### a\n"); st[0].Heading != 3 || st[0].List != Bullets {
		t.Errorf("a heading in an item is %+v", st[0])
	}
	for _, st := range styles("> [!TIP]\n> a\n>\n> - b\n") {
		if st.Callout != "TIP" {
			t.Errorf("a paragraph of the alert is %+v", st)
		}
	}
	rows := styles("<table><tr><td align=\"center\">a</td></tr><tr><td align=\"right\">b</td></tr></table>")
	if len(rows) != 2 || rows[0].headerRow() || rows[0].Columns != "c" || rows[1].Columns != "r" {
		t.Errorf("the rows of a table without a header are %+v", rows)
	}
	if rows := styles("<table><tr><th>a</th></tr><tr><td>b</td></tr></table>"); !rows[0].headerRow() {
		t.Errorf("a row of <th> is no header: %+v", rows[0])
	}
}

func TestEmojiShortcodes(t *testing.T) {
	find := func(s string) (found []string) {
		for _, p := range readReadme(s).Paragraphs() {
			for _, r := range p.Runs {
				if a := r.Attributes.Attachment; a != nil && a.Kind == EmojiObject {
					found = append(found, a.Source+a.Name)
				}
			}
		}
		return found
	}
	for s, want := range map[string][]string{
		":rocket: :+1:":    {"rocket🚀", "+1👍"},
		"`:rocket:`":       nil,
		"10:rocket:":       nil,
		":nothing:":        nil,
		"**a :rocket:** b": {"rocket🚀"},
	} {
		if got := find(s); !slices.Equal(got, want) {
			t.Errorf("%q has emoji %q, want %q", s, got, want)
		}
	}
	if got := ExpandEmoji("a :rocket: b:c: :+1:", readmeEmoji); got != "a 🚀 b:c: 👍" {
		t.Errorf("ExpandEmoji gives %q", got)
	}
}

// TestMathBeforeALetter checks that a letter typed right after math, which
// would make $x^2$ text, leaves it math.
func TestMathBeforeALetter(t *testing.T) {
	for _, after := range []string{"k", "5", " k", "，", "_k"} {
		text := TextOf(Paragraph{Runs: []Run{
			{Text: "a $ "},
			{Text: string(ObjectReplacement), Attributes: Attributes{Attachment: NewObject(MathObject, "x^2")}},
			{Text: after},
		}})
		again := readReadme(text.Markdown())
		if again.String() != text.String() || again.AttributesAt(4).Attachment == nil || again.AttributesAt(4).Attachment.Kind != MathObject {
			t.Errorf("math before %q is written %q, which reads as %q", after, text.Markdown(), again.String())
		}
	}
}

// TestEmojiTextStaysInStep types a shortcode as text: the source has it, and
// what is written after still goes to the file.
func TestEmojiTextStaysInStep(t *testing.T) {
	doc := NewDocument(readReadme("start\n\nend\n"))
	source, err := NewMarkdownSourceWithOptions(doc, ui.NewTextBuffer("start\n\nend\n"), MarkdownSourceOptions{Extensions: true, PreserveSoftBreaks: true, Emoji: readmeEmoji})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{" :rocket:", " more"} {
		doc.Edit(func(e *Edit) { e.ReplaceString(5, 5, s, Attributes{}) })
		if _, err := source.Sync(); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := source.Raw().String(), "start more :rocket:\n\nend\n"; got != want {
		t.Errorf("the source is %q, want %q", got, want)
	}
	// Edited there, the paragraph is read again, now with the emoji.
	source.Raw().Replace(0, 5, "begin")
	if _, err := source.Sync(); err != nil {
		t.Fatal(err)
	}
	if got, want := doc.Text().String(), "begin more \ufffc\nend"; got != want {
		t.Errorf("the document is %q, want %q", got, want)
	}
}
