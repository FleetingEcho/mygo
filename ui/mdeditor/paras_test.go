package mdeditor

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// allBlocks returns the blocks of the whole document.
func (state *editorState) allBlocks() []block {
	var out []block
	s := state.indexStands()
	for i := 0; i < s.count(); i = out[len(out)-1].End {
		out = append(out, s.blockOf(i))
	}
	return out
}

// moveBlock moves source before paragraph target, at its own level or the
// nearest it may have there.
func moveBlock(doc *Document, source block, target int) {
	p := paras{text: ui.Untrack(doc.Text)}
	least, _ := p.branches(source.Index, source.End)
	moveBlockTo(doc, source, target, least)
}

// blockEditor is an editor of a document bound to its Markdown.
type blockEditor struct {
	*standsEditor
	binding *Binding
	source  string
}

func newBlockEditor(t *testing.T, source string) *blockEditor {
	t.Helper()
	doc := NewDocument(source)
	binding, err := NewBindingWithSource(doc, ui.NewTextBuffer(source))
	if err != nil {
		t.Fatal(err)
	}
	e := &standsEditor{t: t, doc: doc}
	e.tt = ui.NewTester(func() { e.view = Editor(doc, Options{Preset: Notion, Binding: binding}) }, 900, 800)
	e.frame()
	if err := e.tt.Focus("Markdown document"); err != nil {
		t.Fatal(err)
	}
	return &blockEditor{e, binding, source}
}

func (e *blockEditor) key(mods ui.Modifiers, keys ...ui.Key) {
	for _, k := range keys {
		e.tt.Key(mods, k)
		e.frame()
	}
}

// selectAt selects the block of word, as Escape does.
func (e *blockEditor) selectAt(word string) {
	e.t.Helper()
	e.caretAt(word)
	e.key(0, ui.KeyEscape)
}

func (e *blockEditor) selected() string {
	a, z := e.doc.Selection()
	return e.doc.Text().Slice(min(a, z), max(a, z)).String()
}

// want checks the document, what its source saves as, and what that reads as.
func (e *blockEditor) want(step, markdown string) {
	e.t.Helper()
	if got := outlineOf(e.doc.Text()); got != outlineOf(NewDocument(markdown).Text()) {
		e.t.Fatalf("%s:\n%s\nnot:\n%s", step, got, outlineOf(NewDocument(markdown).Text()))
	}
	saved, err := e.binding.Snapshot()
	if err != nil {
		e.t.Fatalf("%s: %v", step, err)
	}
	if got := NewDocument(saved.String()).Text(); outlineOf(got) != outlineOf(e.doc.Text()) {
		e.t.Fatalf("%s: saved as\n%s\nwhich reads as\n%s\nnot:\n%s", step, saved.String(), outlineOf(got), outlineOf(e.doc.Text()))
	}
}

// undone checks that one undo brings back the text and its source.
func (e *blockEditor) undone(step string) {
	e.t.Helper()
	e.key(ui.Cmd, ui.KeyZ)
	saved, err := e.binding.Snapshot()
	want := NewDocument(e.source).Text()
	if got := NewDocument(saved.String()).Text(); err != nil || !e.doc.Text().Equal(want) || !got.Equal(want) {
		e.t.Fatalf("%s: undone to\n%s\nnot:\n%s\n(%v)", step, saved.String(), e.source, err)
	}
	if e.doc.CanUndo() {
		e.t.Fatalf("%s took more than a step of undo", step)
	}
}

// outlineOf writes text a paragraph a line, with its style.
func outlineOf(text richtext.Text) string {
	var b strings.Builder
	for _, p := range text.Paragraphs() {
		st := p.Style
		b.WriteString(strings.Repeat("  ", st.Indent))
		if st.Quote {
			b.WriteString(strings.Repeat(">", quoteDepth(st)) + st.Callout + " ")
		}
		switch {
		case st.Heading > 0:
			b.WriteString(strings.Repeat("#", st.Heading) + " ")
		case st.Rule:
			b.WriteString("---")
		case st.CodeBlock:
			fmt.Fprintf(&b, "code %s %d: ", st.CodeInfo, st.Verbatim)
		case st.Row != richtext.NoRow:
			fmt.Fprintf(&b, "row %d: ", st.Row)
		case st.List != richtext.NoList:
			b.WriteString([]string{"", "* ", "1. ", "[ ] "}[st.List])
			if st.Checked {
				b.WriteString("x ")
			}
		}
		b.WriteString(plainText(p) + "\n")
	}
	return b.String()
}

const nested = "* parent\n  * child\n    * deep\n* next"

func TestItemTakesWhatItHolds(t *testing.T) {
	mod := ui.Cmd | ui.Shift
	for _, c := range []struct {
		name, source, at string
		do               func(e *blockEditor)
		want             string
	}{
		{"down", nested, "parent", func(e *blockEditor) { e.key(mod, ui.KeyDown) }, "* next\n* parent\n  * child\n    * deep"},
		{"up", nested, "next", func(e *blockEditor) { e.key(mod, ui.KeyUp) }, "* next\n* parent\n  * child\n    * deep"},
		{"delete", nested, "parent", func(e *blockEditor) { e.key(0, ui.KeyBackspace) }, "* next"},
		{"duplicate", nested, "parent", func(e *blockEditor) { e.key(ui.Cmd, ui.KeyD) },
			"* parent\n  * child\n    * deep\n* parent\n  * child\n    * deep\n* next"},
		{"past a sibling with children", "* a\n* b\n  * c\n\n    text\n* d", "a", func(e *blockEditor) { e.key(mod, ui.KeyDown) },
			"* b\n  * c\n\n    text\n* a\n* d"},
		{"what is under it", "* a\n\n  text\n\n  ```go\n  x\n  y\n  ```\n\n  | h |\n  | - |\n  | b |\n\n  > quoted\n* b", "a", func(e *blockEditor) { e.key(mod, ui.KeyDown) },
			"* b\n* a\n\n  text\n\n  ```go\n  x\n  y\n  ```\n\n  | h |\n  | - |\n  | b |\n\n  > quoted"},
		// Past its item's edge, a child goes into the next item, and back.
		{"a child into the next item", "* a\n  * b\n* c\n  * d", "b", func(e *blockEditor) { e.key(mod, ui.KeyDown) }, "* a\n* c\n  * b\n  * d"},
		{"a child into the item before", "* a\n* c\n  * b\n  * d", "b", func(e *blockEditor) { e.key(mod, ui.KeyUp) }, "* a\n  * b\n* c\n  * d"},
		{"a child to the top", "* a\n  * b", "b", func(e *blockEditor) { e.key(mod, ui.KeyUp) }, "* b\n* a"},
		{"a child out of the list", "* a\n  * b\n    * c\n\ntext", "b", func(e *blockEditor) { e.key(mod, ui.KeyDown) }, "* a\n\ntext\n\n* b\n  * c"},
		{"text past a list", "text\n\n* a\n  * b\n* c", "text", func(e *blockEditor) { e.key(mod, ui.KeyDown) }, "* a\n  * b\n\ntext\n\n* c"},
		{"in a quotation", "> * a\n>   * b\n> * c\n\nend", "a", func(e *blockEditor) { e.key(mod, ui.KeyDown) }, "> * c\n> * a\n>   * b\n\nend"},
		{"several", "* a\n  * b\n* c\n  * d\n* e", "a", func(e *blockEditor) { e.key(ui.Shift, ui.KeyDown); e.key(mod, ui.KeyDown) },
			"* e\n* a\n  * b\n* c\n  * d"},
		{"nest", "* a\n* b\n  * c\n* d", "b", func(e *blockEditor) { e.key(0, ui.KeyTab) }, "* a\n  * b\n    * c\n* d"},
		{"nest several", "* a\n* b\n  * c\n* d", "b", func(e *blockEditor) { e.key(ui.Shift, ui.KeyDown); e.key(0, ui.KeyTab) }, "* a\n  * b\n    * c\n  * d"},
		{"less deep", "* a\n  * b\n    * c\n* d", "b", func(e *blockEditor) { e.key(ui.Shift, ui.KeyTab) }, "* a\n* b\n  * c\n* d"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newBlockEditor(t, c.source)
			e.selectAt(c.at)
			c.do(e)
			e.want(c.name, c.want)
			if !e.tt.Focused("Markdown document") {
				t.Error("the text lost the keyboard")
			}
			e.undone(c.name)
		})
	}
}

// Where a level more would be too deep, or there is none less, Tab does
// nothing, and the keyboard stays.
func TestTabStaysValid(t *testing.T) {
	for _, c := range []struct {
		at   string
		mods ui.Modifiers
	}{{"parent", 0}, {"child", 0}, {"deep", 0}, {"parent", ui.Shift}} {
		for _, blocks := range []bool{false, true} {
			e := newBlockEditor(t, nested)
			e.caretAt(c.at)
			if blocks {
				e.key(0, ui.KeyEscape)
			}
			e.key(c.mods, ui.KeyTab)
			e.want("tab at "+c.at, nested)
			if e.doc.CanUndo() || !e.tt.Focused("Markdown document") {
				t.Errorf("Tab at %q: a step of undo %v, focus %v", c.at, e.doc.CanUndo(), e.tt.Focused("Markdown document"))
			}
		}
	}
}

// Tab with the caret in an item takes what the item holds along, and leaves the
// caret.
func TestTabTakesChildren(t *testing.T) {
	e := newBlockEditor(t, "* a\n* b\n  * c\n* d")
	e.caretAt("b")
	_, caret := e.doc.Selection()
	e.key(0, ui.KeyTab)
	e.want("nested", "* a\n  * b\n    * c\n* d")
	if a, z := e.doc.Selection(); a != caret || z != caret {
		t.Fatalf("the caret went from %d to %d, %d", caret, a, z)
	}
	e.undone("nested")
}

func TestSelectingWithinItems(t *testing.T) {
	e := newBlockEditor(t, nested+"\n* last")
	steps := func(want string, mods ui.Modifiers, k ui.Key) {
		t.Helper()
		e.key(mods, k)
		if got := e.selected(); got != want {
			t.Fatalf("selected %q, not %q", got, want)
		}
	}
	e.caretAt("parent")
	whole := "parent\nchild\ndeep"
	steps(whole, 0, ui.KeyEscape)
	steps("child\ndeep", 0, ui.KeyDown)
	steps("deep", 0, ui.KeyDown)
	steps("next", 0, ui.KeyDown)
	steps("deep", 0, ui.KeyUp)
	steps("child\ndeep", 0, ui.KeyUp)
	steps(whole, 0, ui.KeyUp)
	steps(whole+"\nnext", ui.Shift, ui.KeyDown)
	steps(whole+"\nnext\nlast", ui.Shift, ui.KeyDown)
	steps(whole+"\nnext", ui.Shift, ui.KeyUp)
	steps(whole, ui.Shift, ui.KeyUp)
	e.key(0, ui.KeyEscape)
	if a, z := e.doc.Selection(); a != z || a != len("parent") {
		t.Fatalf("Escape left %d, %d selected", a, z)
	}
}

func TestCutCopyPasteBlocks(t *testing.T) {
	const source = "# Title\n\nbody\n\n* a\n  * b\n* c"
	e := newBlockEditor(t, source)
	e.selectAt("Title")
	e.key(ui.Cmd, ui.KeyX)
	e.want("cut", "body\n\n* a\n  * b\n* c")
	e.undone("cut")

	e = newBlockEditor(t, source)
	e.selectAt("Title")
	e.key(ui.Cmd, ui.KeyC)
	e.want("copied", source)
	e.caretAt("c")
	e.doc.SetSelection(e.doc.Text().Len(), e.doc.Text().Len())
	e.frame()
	e.key(ui.Cmd, ui.KeyV)
	e.want("pasted", source+"\n\n# Title")
	if got := e.selected(); got != "Title" {
		t.Fatalf("selected %q", got)
	}
	e.undone("paste")

	// An item goes with its children, and at the level it is put at.
	e = newBlockEditor(t, "* a\n  * b\n    * c\n* d\n\nend")
	e.selectAt("b")
	e.key(ui.Cmd, ui.KeyC)
	if got := e.tt.Clipboard(); got != "b\nc" {
		t.Fatalf("the clipboard's text is %q", got)
	}
	e.selectAt("d")
	e.key(ui.Cmd, ui.KeyV)
	e.want("pasted over", "* a\n  * b\n    * c\n* b\n  * c\n\nend")
	e.undone("paste over")
}

// The menus' commands do the same, and Paste and Match Style pastes text.
func TestPasteAsText(t *testing.T) {
	e := newBlockEditor(t, "# Title\n\n## Other\n\nend")
	e.selectAt("Title")
	e.key(ui.Cmd, ui.KeyC)
	e.selectAt("Other")
	e.key(ui.Cmd|ui.Shift, ui.KeyV)
	e.want("pasted as text", "# Title\n\nTitle\n\nend")
	e.undone("paste as text")
}

// What is typed in place of selected blocks is plain text where they were.
func TestTypingReplacesBlocks(t *testing.T) {
	for _, c := range []struct{ source, at, want string }{
		{"# Title\n\nend", "Title", "x\n\nend"},
		{"| a | b |\n| - | - |\n| c | d |\n\nend", "a", "x\n\nend"},
		{"* a\n  * **b**\n    * c\n  * d", "b", "* a\n\n  x\n\n  * d"},
		{"> [!NOTE]\n> one\n\nend", "one", "x\n\nend"},
	} {
		e := newBlockEditor(t, c.source)
		e.selectAt(c.at)
		e.tt.Type("x")
		e.frame()
		e.want("typed over "+c.at, c.want)
		e.undone("typing")
	}
}

func menuItem(e *blockEditor, word string, items ...string) {
	e.t.Helper()
	box, ok := e.tt.Find("Markdown document")
	if !ok {
		e.t.Fatal("no document")
	}
	p := e.paragraph(word)
	for _, b := range e.doc.VisibleParagraphs() {
		if b.Index == p {
			e.tt.MoveTo(ui.Point{X: box.X + 200, Y: box.Y + b.Top + b.Height/2})
		}
	}
	e.frame()
	for _, item := range append([]string{DefaultMessages().BlockMenu}, items...) {
		if err := e.tt.Click(item); err != nil {
			e.t.Fatal(err)
		}
		e.frame()
	}
}

func TestTurnInto(t *testing.T) {
	m := DefaultMessages()
	for _, c := range []struct{ name, source, at, item, want string }{
		{"a child", nested, "child", "Numbered list", "* parent\n  1. child\n     * deep\n* next"},
		{"a parent", nested, "parent", "Task", "- [ ] parent\n  * child\n    * deep\n* next"},
		{"a child to text", "* a\n  * b\n  * c", "b", "Text", "* a\n\n  b\n\n  * c"},
		{"a child to a heading", "* a\n  * b\n  * c", "b", "Heading 2", "* a\n\n  ## b\n\n  * c"},
		{"a child to code", "* a\n  * b\n  * c", "b", "Code", "* a\n\n  ```\n  b\n  ```\n\n  * c"},
		{"a child to a quotation", "* a\n  * b\n  * c", "b", "Quote", "* a\n\n  > b\n\n  * c"},
		// Text holds no items: they go as deep as they can be.
		{"a child with children to text", nested, "child", "Text", "* parent\n\n  child\n\n  * deep\n* next"},
		{"a quoted item", "> * a\n> * b", "a", "Text", "> a\n>\n> * b"},
		{"a quotation", "> a\n\nb", "a", "Bulleted list", "* a\n\nb"},
		{"a table to text", "| a | b | c |\n| - | - | - |\n| d |  | f |\n\nend", "a", "Text", "a | b | c\n\nd | f\n\nend"},
		{"a table to items", "| a | b |\n| - | - |\n| c | d |\n\nend", "a", "Bulleted list", "* a | b\n* c | d\n\nend"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newBlockEditor(t, c.source)
			menuItem(e, c.at, m.BlockTurnInto, c.item)
			e.want(c.name, c.want)
			e.undone(c.name)
		})
	}
}

// The menu acts on what an item holds.
func TestMenuTakesChildren(t *testing.T) {
	m := DefaultMessages()
	e := newBlockEditor(t, nested)
	menuItem(e, "child", m.DuplicateNode)
	e.want("duplicated", "* parent\n  * child\n    * deep\n  * child\n    * deep\n* next")
	e.undone("duplicate")
	menuItem(e, "child", m.CopyToClipboard)
	if got := e.tt.Clipboard(); got != "- child\n    - deep" {
		t.Fatalf("copied %q", got)
	}
	menuItem(e, "child", m.Delete)
	e.want("deleted", "* parent\n* next")
	e.undone("delete")
}

// A slash command keeps the item its paragraph is in.
func TestSlashKeepsTheLevel(t *testing.T) {
	e := newBlockEditor(t, "* a\n  * b\n  * c")
	e.caretAt("\nc")
	e.tt.Type(" /numb")
	e.frame()
	e.key(0, ui.KeyEnter)
	if got, want := outlineOf(e.doc.Text()), "* a\n  1. b \n  * c\n"; got != want {
		t.Fatalf("%q, not %q", got, want)
	}
}

func (e *blockEditor) drag(word string, dx float32, y func(at ui.Rect) float32, check func()) {
	e.t.Helper()
	box, _ := e.tt.Find("Markdown document")
	p := e.paragraph(word)
	for _, b := range e.doc.VisibleParagraphs() {
		if b.Index == p {
			e.tt.MoveTo(ui.Point{X: box.X + 200, Y: box.Y + b.Top + b.Height/2})
		}
	}
	e.tt.Advance(2 * handleSlide)
	grip, ok := e.tt.Find(DefaultMessages().BlockMenu)
	if !ok {
		e.t.Fatal("no grip")
	}
	from := ui.Point{X: grip.X + 3, Y: grip.Y + grip.H/2}
	to := ui.Point{X: from.X + dx, Y: y(box)}
	e.tt.Press(from, 0)
	e.tt.MoveTo(ui.Point{X: from.X + 10, Y: from.Y + 10})
	e.tt.MoveTo(to)
	if check != nil {
		check()
	}
	e.tt.Release(to)
	e.frame()
}

// Going sideways, a drag takes the block to another level, between that of the
// block after it and one below the item above.
func TestDragChoosesTheLevel(t *testing.T) {
	const list = "* a\n  * b\n* c\n  * d\n* e\n\ntext"
	for _, c := range []struct {
		name, at, after string
		levels          int
		want            string
	}{
		{"as it is", "e", "b", 0, "* a\n  * b\n* e\n* c\n  * d\n\ntext"},
		{"a level", "e", "b", 1, "* a\n  * b\n  * e\n* c\n  * d\n\ntext"},
		{"two levels", "e", "b", 2, "* a\n  * b\n    * e\n* c\n  * d\n\ntext"},
		{"as deep as it can be", "e", "b", 9, "* a\n  * b\n    * e\n* c\n  * d\n\ntext"},
		{"before a child", "e", "a", 0, "* a\n  * e\n  * b\n* c\n  * d\n\ntext"},
		{"with children", "c", "b", 1, "* a\n  * b\n  * c\n    * d\n* e\n\ntext"},
		{"less deep", "d", "d", -1, "* a\n  * b\n* c\n* d\n* e\n\ntext"},
		{"within itself", "c", "c", 0, list},
		{"text before a child", "text", "a", 0, "* a\n\n  text\n\n  * b\n* c\n  * d\n* e"},
		{"text under an item", "text", "e", 1, "* a\n  * b\n* c\n  * d\n* e\n\n  text"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newBlockEditor(t, list)
			width := e.view.state.levelWidth()
			bottom := func(box ui.Rect) float32 {
				p := e.paragraph(c.after)
				for _, b := range e.doc.VisibleParagraphs() {
					if b.Index == p {
						return box.Y + b.Top + b.Height - 1
					}
				}
				t.Fatal("out of view")
				return 0
			}
			e.drag(c.at, width*float32(c.levels), bottom, func() {
				// The line shows where the block goes, its left end the level.
				h := e.view.state.handles
				line, left := h.dropAt.Peek(), h.dropLeft.Peek()
				if c.want == list {
					if line >= 0 {
						t.Errorf("a line at %v for a block dropped in itself", line)
					}
					return
				}
				p := e.paragraph(c.at)
				level := NewDocument(c.want).Text().ParagraphStyleAt(strings.Index(NewDocument(c.want).Text().String(), e.doc.Text().SliceParagraphs(p, p+1).String())).Indent
				if line < 0 || left != width*float32(level) {
					t.Errorf("the line is at %v, %v, not at level %d", left, line, level)
				}
			})
			e.want(c.name, c.want)
			if c.want != list {
				e.undone(c.name)
			} else if e.doc.CanUndo() {
				t.Fatal("a step of undo")
			}
		})
	}
}

// Several blocks are dragged as one, and stay selected.
func TestDragSelectedBlocksNests(t *testing.T) {
	e := newBlockEditor(t, "* a\n* b\n  * c\n* d\n\nend")
	e.selectAt("b")
	e.key(ui.Shift, ui.KeyDown)
	e.drag("d", e.view.state.levelWidth(), func(box ui.Rect) float32 {
		return box.Y + e.doc.VisibleParagraphs()[0].Top + e.doc.VisibleParagraphs()[0].Height - 1
	}, nil)
	e.want("dragged", "* a\n  * b\n    * c\n  * d\n\nend")
	if got := e.selected(); got != "b\nc\nd" || !e.view.state.blocksSelected() {
		t.Fatalf("selected %q", got)
	}
	e.undone("drag")
}

func TestFoldedSectionKeepsItsTextWhenTurned(t *testing.T) {
	e := newBlockEditor(t, "# A\n\ninside\n\n# B")
	e.caretAt("A")
	e.key(ui.Cmd, ui.KeyEnter)
	menuItem(e, "A", DefaultMessages().BlockTurnInto, "Heading 2")
	e.want("turned", "## A\n\ninside\n\n# B")
}

// randomBlocks is a document of blocks as an editor may have them.
func randomBlocks(r *rand.Rand, n int) string {
	var b strings.Builder
	level := -1
	for i := range n {
		word := fmt.Sprintf("w%d", i)
		if level >= 0 && r.IntN(5) > 0 {
			level = r.IntN(min(level+2, 4))
			b.WriteString(strings.Repeat("    ", level) + "- " + word + "\n")
			if r.IntN(5) == 0 {
				pad := strings.Repeat("    ", level) + "  "
				switch r.IntN(3) {
				case 0:
					b.WriteString("\n" + pad + "under " + word + "\n\n")
				case 1:
					b.WriteString("\n" + pad + "```go\n" + pad + word + "\n" + pad + "```\n\n")
				default:
					b.WriteString("\n" + pad + "> quoted " + word + "\n\n")
				}
			}
			continue
		}
		b.WriteString("\n")
		level = -1
		switch r.IntN(9) {
		case 0, 1:
			b.WriteString(strings.Repeat("#", 1+r.IntN(3)) + " same\n\n")
		case 2:
			b.WriteString("```mermaid\ngraph LR\n  " + word + " --> B\n```\n\n")
		case 3:
			b.WriteString("| " + word + " | b |\n| - | - |\n| c | d |\n\n")
		case 4:
			b.WriteString("<details>\n<summary>" + word + "</summary>\n\nbody\n\n</details>\n\n")
		case 5:
			b.WriteString("![](" + word + ".mp4)\n\n")
		case 6, 7:
			b.WriteString("- " + word + "\n")
			level = 0
		default:
			b.WriteString("text " + word + "\n\n")
		}
	}
	return b.String()
}

func filled(text richtext.Text) string {
	var lines []string
	for line := range strings.Lines(outlineOf(text)) {
		if strings.Trim(line, " >\n") != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "")
}

func indexOf(s *standsState) string {
	var b strings.Builder
	for i := range s.count() {
		if g := s.group(i); g != nil {
			fmt.Fprintf(&b, "%d: %+v\n", i, *g)
		}
		if h, ok := s.heading(i); ok {
			fmt.Fprintf(&b, "%d: %+v %d %v\n", i, h, s.sectionEnd(i), s.foldable(i))
		}
	}
	return b.String()
}

// However blocks are moved, nested, copied and deleted, every one keeps to the
// levels Markdown has, an undo takes it back, and what was read of the
// paragraphs changed alone is what reading the document again gives.
func TestBlockOperationsStayMarkdown(t *testing.T) {
	for seed := range uint64(150) {
		r := rand.New(rand.NewPCG(seed, 1))
		source := randomBlocks(r, 6+r.IntN(20))
		doc := NewDocument(source)
		binding, err := NewBindingWithSource(doc, ui.NewTextBuffer(source))
		if err != nil {
			t.Fatal(err)
		}
		state := &editorState{doc: doc}
		for step := range 12 {
			s := state.indexStands()
			for _, h := range s.headings {
				if r.IntN(6) == 0 && s.foldable(h.index) {
					s.folded = append(s.folded[:0], h)
					state.hideFolded()
				}
			}
			before := doc.Text()
			i := r.IntN(s.count())
			state.selectBlocks(i, min(s.count()-1, i+r.IntN(3)))
			b := state.selectedSpan()
			op := r.IntN(8)
			switch op {
			case 0, 1:
				state.moveSelected(2*op - 1)
			case 2:
				state.duplicateSelected()
			case 3:
				state.deleteSelected()
			case 4, 5:
				state.nestSelected(2*(op-4) - 1)
			case 6:
				blocks := state.allBlocks()
				state.moveSpan(b, blocks[r.IntN(len(blocks))].Index, r.IntN(4))
			case 7:
				state.turnBlocks(b, DefaultSlashItems()[r.IntN(9)])
			}
			after := doc.Text()
			name := fmt.Sprintf("seed %d step %d operation %d on %d to %d of\n%s", seed, step, op, b.Index, b.End, outlineOf(before))
			// Markdown to publish leaves empty paragraphs out.
			if got := NewDocument(after.Markdown()).Text(); filled(got) != filled(after) {
				t.Fatalf("%s\n gave\n%s\nwhich reads as\n%s", name, outlineOf(after), outlineOf(got))
			}
			saved, err := binding.Snapshot()
			if err != nil {
				t.Fatal(err)
			}
			if got := NewDocument(saved.String()).Text(); filled(got) != filled(after) {
				t.Errorf("SAVE seed %d step %d op %d", seed, step, op)
				t.Logf("%s\n gave\n%s\nsaved as\n%s", name, outlineOf(after), saved.String())
				break
			}
			fresh := &editorState{doc: doc}
			if got, want := indexOf(state.indexStands()), indexOf(fresh.indexStands()); got != want {
				t.Fatalf("%s\nindex\n%s\nnot\n%s", name, got, want)
			}
			if !after.Same(before) {
				doc.Undo()
				if !doc.Text().Equal(before) {
					t.Fatalf("%s\nundone to\n%s", name, outlineOf(doc.Text()))
				}
				if got, want := indexOf(state.indexStands()), indexOf(fresh.indexStands()); got != want {
					t.Fatalf("%s\nindex after undo\n%s\nnot\n%s", name, got, want)
				}
				doc.Redo()
			}
		}
	}
}

// longDocument is n paragraphs, headings, lists with children and a diagram
// among them.
func longDocument(n int) richtext.Text {
	paragraphs := make([]richtext.Paragraph, n)
	for i := range paragraphs {
		p := richtext.Paragraph{Runs: []richtext.Run{{Text: fmt.Sprintf("paragraph %d", i)}}}
		switch i % 10 {
		case 0:
			p.Style.Heading = 1 + i%3
		case 4, 5, 6:
			p.Style.List, p.Style.Indent = richtext.Bullets, i%10-4
		case 8:
			p.Style.CodeBlock, p.Style.CodeInfo = true, "mermaid"
		}
		paragraphs[i] = p
	}
	return richtext.TextOf(paragraphs...)
}

// An edit and an operation on blocks read the paragraphs near it, however long
// the document is.
func TestBlockWorkIsLocal(t *testing.T) {
	const n, most = 50_000, 200
	doc := NewRichDocument(longDocument(n))
	state := &editorState{doc: doc}
	state.indexStands()
	middle := n/2 + 4 // an item with children
	s := &state.stands
	at := s.end(middle)
	did := func(name string, fn func()) {
		t.Helper()
		before := paragraphsRead
		fn()
		state.indexStands()
		if got := paragraphsRead - before; got > most {
			t.Errorf("%s read %d paragraphs", name, got)
		}
	}
	insert := func(text string) func() {
		return func() {
			doc.Edit(func(e *richtext.Edit) { e.ReplaceString(at, at, text, richtext.Attributes{}) })
		}
	}
	did("typing", insert("x"))
	did("a paragraph", insert("\n"))
	did("undo", doc.Undo)
	doc.SetSelection(at, at)
	did("Escape", func() { state.blockKeys(ui.KeyEscape, 0) })
	did("Down", func() { state.blockKeys(ui.KeyDown, 0) })
	did("Up", func() { state.blockKeys(ui.KeyUp, 0) })
	did("Shift+Down", func() { state.blockKeys(ui.KeyDown, ui.Shift) })
	did("moving", func() { state.moveSelected(1) })
	did("moving back", func() { state.moveSelected(-1) })
	did("nesting", func() { state.nestSelected(1) })
	did("duplicating", state.duplicateSelected)
	did("deleting", state.deleteSelected)
	did("undoing it", doc.Undo)
}

// Deleting and duplicating leave the other paragraphs theirs: with their IDs,
// and laid out as they are.
func TestBlockEditsAreLocal(t *testing.T) {
	doc := NewRichDocument(longDocument(100))
	n := 0
	doc.IdentifyParagraphs(func() string { n++; return fmt.Sprint(n) })
	ids := func() (out []string) {
		for _, p := range doc.Text().Paragraphs() {
			out = append(out, p.Style.ID)
		}
		return out
	}
	before, version := ids(), doc.Version()
	deleteBlock(doc, block{Index: 40, End: 43})
	if got, want := ids(), append(append([]string(nil), before[:40]...), before[43:]...); !reflect.DeepEqual(got, want) {
		t.Fatalf("IDs %v, not %v", got, want)
	}
	start, oldEnd, newEnd, ok := doc.ChangedSince(version)
	if text := doc.Text(); !ok || text.ParagraphAt(start) != 40 || text.ParagraphAt(newEnd) != 40 || oldEnd-start > 60 {
		t.Fatalf("the change is %d to %d, %d (%v)", start, oldEnd, newEnd, ok)
	}
	doc.Undo()
	duplicateBlock(doc, block{Index: 40, End: 43})
	got := ids()
	if want := append(append([]string(nil), before[:43]...), before[43:]...); !reflect.DeepEqual(append(append([]string(nil), got[:43]...), got[46:]...), want) {
		t.Fatalf("IDs %v, not %v", got, want)
	}
	for _, id := range got[43:46] {
		if id == "" || strings.Contains(" "+strings.Join(before, " ")+" ", " "+id+" ") {
			t.Fatalf("the copy has the ID %q", id)
		}
	}
	// The last goes too, and an empty document is left of all.
	deleteBlock(doc, block{Index: 100, End: 103})
	if got := doc.Text(); got.ParagraphCount() != 100 || got.ParagraphStyleAt(got.Len()).ID != got.ParagraphStyleAt(got.ParagraphStart(99)).ID {
		t.Fatalf("%d paragraphs", got.ParagraphCount())
	}
	deleteBlock(doc, block{Index: 0, End: 100})
	if got := doc.Text(); got.Len() != 0 || got.ParagraphCount() != 1 || got.ParagraphStyleAt(0).Heading != 0 {
		t.Fatalf("left %q", got.String())
	}
}

// A block written with spaces before it does not go under the item that comes
// right above it once what was between them is deleted, nor does a table lose
// the item it is put under.
func TestLevelsAreSaved(t *testing.T) {
	e := newBlockEditor(t, "- a\n\n# Between\n\n  ```go\n  x\n  ```\n\n  > said")
	e.caretAt("Between")
	e.key(0, ui.KeyEscape)
	e.key(0, ui.KeyBackspace)
	e.want("deleted", "- a\n\n```go\nx\n```\n\n> said")
}
