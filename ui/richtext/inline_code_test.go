package richtext

import (
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
	"testing"

	"github.com/egoist/mygo/ui"
)

func codeTester(t *testing.T, markdown string) (*Document, *ui.Tester) {
	t.Helper()
	doc := NewDocument(ParseMarkdown(markdown))
	tt := ui.NewTester(func() {
		EditorBase(doc, EditorOptions{Label: "text", AutoPair: true}).Style(style.Grow(1))
	}, 400, 200)
	tt.Frame()
	if err := tt.Click("text"); err != nil {
		t.Fatal(err)
	}
	return doc, tt
}

// codeKey presses the shortcut of code within a line, which is Ctrl+Shift+E
// where Ctrl+E centers.
func codeKey(tt *ui.Tester) {
	mods := ui.Cmd
	if !platform.MacKeys {
		mods |= ui.Shift
	}
	tt.Key(mods, ui.KeyE)
}

func TestTypingInlineCode(t *testing.T) {
	keys := func(tt *ui.Tester, s string) {
		for _, r := range s {
			tt.Type(string(r))
		}
	}
	for _, test := range []struct {
		name, in, want string
		at             int // the caret, from the end when negative
		do             func(tt *ui.Tester)
	}{
		{"turned on, typed on", "say x", "say x`abc`", -1, func(tt *ui.Tester) { codeKey(tt); keys(tt, "abc") }},
		{"turned off again", "x", "x`ab`cd", -1, func(tt *ui.Tester) {
			codeKey(tt)
			keys(tt, "ab")
			codeKey(tt)
			keys(tt, "cd")
		}},
		{"deleted and typed on", "x", "x`ac`", -1, func(tt *ui.Tester) {
			codeKey(tt)
			keys(tt, "ab")
			tt.Key(0, ui.KeyBackspace)
			keys(tt, "c")
		}},
		{"after code", "`ab`", "`ab` cd", -1, func(tt *ui.Tester) { keys(tt, " cd") }},
		{"left goes back in", "`ab`", "`abcd`", -1, func(tt *ui.Tester) { tt.Key(0, ui.KeyLeft); keys(tt, "cd") }},
		{"right to the end stays in", "`ab` z", "`abc` z", 1, func(tt *ui.Tester) { tt.Key(0, ui.KeyRight); keys(tt, "c") }},
		{"right again leaves", "`ab` z", "`ab`c z", 1, func(tt *ui.Tester) {
			tt.Key(0, ui.KeyRight)
			tt.Key(0, ui.KeyRight)
			keys(tt, "c")
		}},
		{"then right moves on", "`ab` z", "`ab` cz", 1, func(tt *ui.Tester) {
			for range 3 {
				tt.Key(0, ui.KeyRight)
			}
			keys(tt, "c")
		}},
		{"marks within backticks are text", "", "`a*b*c **d** [e](f)`", -1, func(tt *ui.Tester) { keys(tt, "`a*b*c **d** [e](f)`") }},
		{"marks within code are text", "`ab`", "`a*x*b`", 1, func(tt *ui.Tester) { keys(tt, "*x*") }},
		{"three backticks fence a block", "", "```js\nconst a =1111\n```", -1, func(tt *ui.Tester) {
			keys(tt, "```js")
			tt.Key(0, ui.KeyEnter)
			keys(tt, "const a =1111")
		}},
		{"three backticks alone", "", "```\nx\n```", -1, func(tt *ui.Tester) {
			keys(tt, "```")
			tt.Key(0, ui.KeyEnter)
			keys(tt, "x")
		}},
		{"typed in order", "", "`const a =1111`", -1, func(tt *ui.Tester) { keys(tt, "`const a =1111`") }},
		{"opening backtick last", "const a =1111`", "`const a =1111`", 0, func(tt *ui.Tester) { keys(tt, "`") }},
		{"marks after code still format", "`ab` ", "`ab` *x*", -1, func(tt *ui.Tester) { keys(tt, " *x*") }},
	} {
		t.Run(test.name, func(t *testing.T) {
			doc, tt := codeTester(t, test.in)
			at := test.at
			if at < 0 {
				at = doc.Text().Len()
			}
			doc.SetSelection(at, at)
			tt.Frame()
			test.do(tt)
			if got := doc.Text().Markdown(); got != test.want {
				t.Errorf("Markdown = %q, want %q", got, test.want)
			}
		})
	}
}

// TestClickingBesideCodeTypesThere clicks the two places at the end of
// padded code.
func TestClickingBesideCodeTypesThere(t *testing.T) {
	for _, test := range []struct {
		dx   float32
		want string
	}{{1, "say `okX` now"}, {5, "say `ok`X now"}} {
		doc := NewDocument(ParseMarkdown("say `ok` now"))
		tt := ui.NewTester(func() {
			EditorBase(doc, EditorOptions{Label: "text", Theme: &Theme{CodePadding: 6}}).Style(style.Grow(1))
		}, 400, 200)
		tt.Frame()
		code, ok := doc.RangeRects(4, 6)
		if !ok || len(code) == 0 {
			t.Fatal("the code is not shown")
		}
		box, _ := tt.Find("text")
		// The code's padding follows its glyphs.
		tt.ClickAt(ui.Point{X: box.X + code[0].X + code[0].W + test.dx, Y: box.Y + code[0].Y + code[0].H/2})
		tt.Type("X")
		if got := doc.Text().Markdown(); got != test.want {
			t.Errorf("clicked %v from the edge: %q, want %q", test.dx, got, test.want)
		}
	}
}

func TestBacktickOverASelectionMakesItCode(t *testing.T) {
	doc, tt := codeTester(t, "run go test now")
	doc.SetSelection(4, 11)
	tt.Frame()
	for _, want := range []string{"run `go test` now", "run go test now"} {
		tt.Type("`")
		if got := doc.Text().Markdown(); got != want {
			t.Fatalf("Markdown = %q, want %q", got, want)
		}
		if a, z := doc.Selection(); a != 4 || z != 11 {
			t.Fatalf("selection = %d to %d", a, z)
		}
	}
	doc.Undo()
	if got := doc.Text().Markdown(); got != "run `go test` now" {
		t.Errorf("after undo: %q", got)
	}
}

func TestInlineCodeInAHeadingIsItsSize(t *testing.T) {
	lk := look{Theme: defaultTheme(), size: 10}
	_, body := lk.runLookOf(Attributes{Code: true}, ParagraphStyle{})
	_, heading := lk.runLookOf(Attributes{Code: true}, ParagraphStyle{Heading: 1})
	if heading.Size <= body.Size*1.5 {
		t.Errorf("code is %v in a heading and %v in text", heading.Size, body.Size)
	}
}
