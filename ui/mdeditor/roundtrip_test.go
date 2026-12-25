package mdeditor

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// Each kind of block, in spellings the export would write another way.
const roundTripSource = "# One\n\nPara __b__ and *i*\nsoft line\n\n* a\n  * b\n    1) c\n* [ ] d\n\n> q\n>\n> > deep\n\n" +
	"| a | b |\n|---|--:|\n| 1 | 2 |\n\n```go\nx\n\ny\n```\n\n> [!TIP]\n> tip\n\n---\n\nLast $x^2$ [l](http://e.com) ~~s~~\n\n***\n"

// boundEditor opens source in an editor with a Binding, as an app that saves
// the file does.
func boundEditor(t testing.TB, source string) (*Document, *Binding, *ui.Tester) {
	t.Helper()
	d := NewDocument(source)
	b, err := NewBindingWithSource(d, ui.NewTextBuffer(source))
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(func() { Editor(d, Options{Preset: Notion, Binding: b}) }, 1000, 800)
	tt.Frame()
	if err := tt.Click("Markdown document"); err != nil {
		t.Fatal(err)
	}
	return d, b, tt
}

func savedSource(t testing.TB, b *Binding) string {
	t.Helper()
	snap, err := b.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	return snap.String()
}

// blockShapes is what each paragraph is and says, whatever its marks are and
// the spaces at its ends.
func blockShapes(text richtext.Text) (shapes []string) {
	for _, p := range text.Paragraphs() {
		var words strings.Builder
		for _, r := range p.Runs {
			words.WriteString(r.Text)
		}
		st := p.Style
		shapes = append(shapes, fmt.Sprintf("heading %d list %d quote %v code %v rule %v row %d %q",
			st.Heading, st.List, st.Quote, st.CodeBlock, st.Rule, st.Row, strings.Join(strings.Fields(words.String()), " ")))
	}
	return shapes
}

// blockLevels is how deep each paragraph that says something is nested.
func blockLevels(markdown string) (levels []string) {
	for _, p := range NewDocument(markdown).Text().Paragraphs() {
		if len(p.Runs) > 0 && strings.TrimSpace(p.Runs[0].Text+p.Runs[len(p.Runs)-1].Text) != "" {
			levels = append(levels, fmt.Sprintf("%d/%d", p.Style.Indent, p.Style.QuoteDepth))
		}
	}
	return levels
}

type randomEdit struct{ kind, at, length, to int }

var randomEdits = []struct {
	name string
	do   func(d *Document, tt *ui.Tester, e randomEdit)
}{
	{"type", func(_ *Document, tt *ui.Tester, _ randomEdit) { tt.Type("k") }},
	{"space", func(_ *Document, tt *ui.Tester, _ randomEdit) { tt.Type(" ") }},
	{"enter", func(_ *Document, tt *ui.Tester, _ randomEdit) { tt.Key(0, ui.KeyEnter) }},
	{"backspace", func(_ *Document, tt *ui.Tester, _ randomEdit) { tt.Key(0, ui.KeyBackspace) }},
	{"delete", func(_ *Document, tt *ui.Tester, _ randomEdit) { tt.Key(0, ui.KeyDelete) }},
	{"tab", func(_ *Document, tt *ui.Tester, _ randomEdit) { tt.Key(0, ui.KeyTab) }},
	{"shift-tab", func(_ *Document, tt *ui.Tester, _ randomEdit) { tt.Key(ui.Shift, ui.KeyTab) }},
	{"duplicate", func(_ *Document, tt *ui.Tester, _ randomEdit) { tt.Key(ui.Cmd, ui.KeyD) }},
	{"delete block", func(_ *Document, tt *ui.Tester, _ randomEdit) {
		tt.Key(0, ui.KeyEscape)
		tt.Key(0, ui.KeyBackspace)
	}},
	{"move block", func(_ *Document, tt *ui.Tester, e randomEdit) {
		tt.Key(0, ui.KeyEscape)
		tt.Key(ui.Cmd|ui.Shift, []ui.Key{ui.KeyUp, ui.KeyDown}[e.to%2])
	}},
	{"bold", func(d *Document, _ *ui.Tester, _ randomEdit) { d.ToggleBold() }},
	{"turn into", func(d *Document, _ *ui.Tester, e randomEdit) {
		blocks := DefaultSlashItems()[:9]
		d.FormatParagraphs(func(p *richtext.ParagraphStyle) { setSlashStyle(blocks[e.to%len(blocks)], p) })
	}},
	{"cut and paste", func(d *Document, tt *ui.Tester, e randomEdit) {
		tt.Key(ui.Cmd, ui.KeyX)
		at := e.to % (d.Text().Len() + 1)
		d.SetSelection(at, at)
		tt.Key(ui.Cmd, ui.KeyV)
	}},
	{"undo", func(d *Document, _ *ui.Tester, _ randomEdit) { d.Undo() }},
}

// playEdits runs edits, saving after each, and says what was saved that is not
// the document.
func playEdits(t testing.TB, edits []randomEdit) string {
	d, b, tt := boundEditor(t, roundTripSource)
	for _, e := range edits {
		n := d.Text().Len()
		at := e.at % (n + 1)
		d.SetSelection(at, min(n, at+e.length))
		randomEdits[e.kind].do(d, tt, e)
		// While the caret waits in a blank, the file may lack it alone.
		filled := func(shapes []string) []string {
			empty := blockShapes(richtext.TextOf(richtext.Paragraph{}))[0]
			return slices.DeleteFunc(shapes, func(s string) bool { return s == empty })
		}
		if got, want := filled(blockShapes(NewDocument(savedSource(t, b)).Text())), filled(blockShapes(d.Text())); !slices.Equal(got, want) {
			return fmt.Sprintf("saved %q\nread back %q\nthe document %q", savedSource(t, b), got, want)
		}
		if n := d.Text().Len(); n > 0 {
			d.SetSelection(0, n)
			// Markdown cannot hold every level: those of the export are as
			// near as it gets. It writes no blanks, so not all can be compared.
			got, want := blockLevels(savedSource(t, b)), blockLevels(d.Markdown())
			if len(got) == len(want) && !slices.Equal(got, want) {
				return fmt.Sprintf("saved %q at levels %q, exported %q at %q", savedSource(t, b), got, d.Markdown(), want)
			}
			if got, want := blockShapes(NewDocument(savedSource(t, b)).Text()), blockShapes(d.Text()); !slices.Equal(got, want) {
				return fmt.Sprintf("the caret gone, saved %q\nread back %q\nthe document %q", savedSource(t, b), got, want)
			}
		}
	}
	for d.CanUndo() {
		d.Undo()
	}
	if got := savedSource(t, b); got != roundTripSource {
		return fmt.Sprintf("all undone, saved %q", got)
	}
	return ""
}

// Whatever is done to a document, the file saved is the document, and is the
// file it was, byte for byte, once all is undone.
func TestRandomEditsSaveTheDocument(t *testing.T) {
	t.Parallel()
	for seed := range 400 {
		r := rand.New(rand.NewSource(int64(seed)))
		edits := make([]randomEdit, 6)
		for i := range edits {
			edits[i] = randomEdit{kind: r.Intn(len(randomEdits)), at: r.Intn(90), to: r.Intn(100)}
			if r.Intn(3) == 0 {
				edits[i].length = r.Intn(12)
			}
		}
		problem := playEdits(t, edits)
		if problem == "" {
			continue
		}
		// The fewest of the edits that still do it.
		for i := 0; i < len(edits); {
			fewer := slices.Delete(slices.Clone(edits), i, i+1)
			if p := playEdits(t, fewer); p != "" {
				edits, problem, i = fewer, p, 0
			} else {
				i++
			}
		}
		var names []string
		for _, e := range edits {
			names = append(names, fmt.Sprintf("%s at %d+%d to %d", randomEdits[e.kind].name, e.at, e.length, e.to))
		}
		t.Errorf("seed %d, %q: %s", seed, names, problem)
	}
}

// An empty block at the end is an empty range of the text, whose change of
// kind was once left out of the file.
func TestEmptyLastBlockIsSaved(t *testing.T) {
	for _, from := range []string{"---", "### ", "- "} {
		for _, to := range []struct {
			style richtext.ParagraphStyle
			want  string
		}{
			{richtext.ParagraphStyle{Rule: true}, "---"},
			{richtext.ParagraphStyle{Heading: 1}, "# "},
			{richtext.ParagraphStyle{List: richtext.Tasks}, "- [ ] "},
		} {
			for _, before := range []string{"", "* __a__\n\nb\n\n"} {
				source := before + from + "\n"
				d, b, _ := boundEditor(t, source)
				end := d.Text().Len()
				d.SetSelection(0, 0)
				d.Edit(func(e *richtext.Edit) {
					e.FormatParagraphs(end, end, func(p *richtext.ParagraphStyle) { *p = to.style })
				})
				want := before + to.want + "\n"
				if from == to.want {
					want = source
				}
				if got := savedSource(t, b); got != want {
					t.Errorf("%q made %q: saved %q", source, to.want, got)
				}
				d.Undo()
				if got := savedSource(t, b); got != source {
					t.Errorf("%q made %q, undone: saved %q", source, to.want, got)
				}
			}
		}
	}
}

// Bold over a formula is written in Markdown's marks, on both sides of it.
func TestBoldAroundFormula(t *testing.T) {
	d, b, _ := boundEditor(t, "Last $x^2$ ~~s~~ end\n")
	d.SetSelection(0, d.Text().Len())
	d.ToggleBold()
	if got := savedSource(t, b); got != "**Last** $x^2$ **~~s~~ end**\n" {
		t.Fatalf("saved %q", got)
	}
}

// Undo brings back the author's spelling, after a save between too, and redo
// what was saved.
func TestUndoBringsBackSpelling(t *testing.T) {
	const source = "* a\n\nTitle\n=====\n\nTail __b__\n"
	d, b, tt := boundEditor(t, source)
	d.SetSelection(d.Text().Len(), d.Text().Len())
	tt.Key(0, ui.KeyEscape)
	tt.Key(0, ui.KeyBackspace)
	deleted := savedSource(t, b)
	if strings.Contains(deleted, "Tail") {
		t.Fatalf("deleted %q", deleted)
	}
	d.Undo()
	if got := savedSource(t, b); got != source {
		t.Errorf("undone %q", got)
	}
	d.Redo()
	if got := savedSource(t, b); got != deleted {
		t.Errorf("redone %q, want %q", got, deleted)
	}
	d.Undo()
	savedSource(t, b)
	// What the source's own editor changed since is not taken back.
	raw := b.Buffer()
	raw.Replace(0, 1, "+")
	if got := savedSource(t, b); got != "+"+source[1:] {
		t.Errorf("source edited: %q", got)
	}
}

// A link to a page keeps its brackets when its paragraph is edited, and one
// typed is a link.
func TestWikiLinksAreKept(t *testing.T) {
	for _, source := range []string{
		"see [[Note One]] now\n", "see [[a|b]] c\n", "x **[[a]]** ![[p.png]] y\n", "- [[a#b|c]] d\n",
		"see [[b]](http://c.d) e\n", "| a | b |\n|---|---|\n| q [[a\\|b]] | [[c]] |\n", "see \\[\\[a\\]\\] b\n",
		"see `[[a]]` b\n", "see [[中文 笔记]]，好\n",
	} {
		d, b, _ := boundEditor(t, source)
		at := strings.Index(d.Text().String(), " ")
		d.SetSelection(at, at)
		d.InsertText("k")
		want := strings.Replace(source, " ", "k ", 1)
		if source[0] == '|' {
			want = strings.Replace(source, "q ", "qk ", 1)
		} else if source[0] == '-' {
			want = strings.Replace(source, " d", "k d", 1)
		}
		if source[:5] == "see [" && strings.Contains(source, "](") {
			want = "seek [\\[b\\]](http://c.d) e\n"
		}
		if got := savedSource(t, b); got != want {
			t.Errorf("%q edited: %q, want %q", source, got, want)
		}
	}
	for _, c := range []struct{ typed, text, want string }{
		{"see [[Note]] x", "see Note x", "see [[Note]] x"},
		{"see [[Note|it]].", "see it.", "see [[Note|it]]."},
		{"`[[a]]", "`[[a]]`", ""},
		{"a[[]]", "a[[]]", ""},
	} {
		d := NewDocument("")
		tt, _ := emojiTester(d)
		typeEach(tt, c.typed)
		if got := d.Text().String(); got != c.text {
			t.Errorf("typed %q: %q", c.typed, got)
		}
		if got := strings.TrimSpace(d.Markdown()); c.want != "" && got != c.want {
			t.Errorf("typed %q: Markdown %q", c.typed, got)
		}
	}
}

// Blank lines and spaces the caret waits in are not written as HTML.
func TestSnapshotLeavesOutWaitingBlanks(t *testing.T) {
	const source = "* a\n\none\ntwo\n\nb\n"
	for _, c := range []struct {
		name string
		do   func(d *Document, tt *ui.Tester)
		want string
	}{
		{"enter", func(d *Document, tt *ui.Tester) { tt.Key(0, ui.KeyEnter) }, source},
		{"enter twice", func(d *Document, tt *ui.Tester) { tt.Key(0, ui.KeyEnter); tt.Key(0, ui.KeyEnter) }, source},
		{"space", func(d *Document, tt *ui.Tester) { tt.Type(" ") }, source},
		{"space before a line's end", func(d *Document, tt *ui.Tester) {
			d.SetSelection(5, 5)
			tt.Type(" ")
		}, source},
		{"a heading is no blank", func(d *Document, tt *ui.Tester) {
			tt.Key(0, ui.KeyEnter)
			tt.Type("# ")
		}, "* a\n\none\ntwo\n\nb\n\n# \n"},
		{"left behind", func(d *Document, tt *ui.Tester) {
			tt.Key(0, ui.KeyEnter)
			tt.Key(0, ui.KeyEnter)
			tt.Type("c")
		}, "* a\n\none\ntwo\n\nb\n\n<p></p>\n\nc\n"},
	} {
		d, b, tt := boundEditor(t, source)
		d.SetSelection(d.Text().Len(), d.Text().Len())
		c.do(d, tt)
		if got := savedSource(t, b); got != c.want {
			t.Errorf("%s: saved %q, want %q", c.name, got, c.want)
		}
	}
}
