package richtext

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestScriptAndHighlightCodecs(t *testing.T) {
	custom := ui.RGB(18, 52, 86)
	in := TextOf(
		Paragraph{Runs: []Run{{Text: "E=mc"}, {Text: "2", Attributes: Attributes{Script: ScriptSuper}}}},
		Paragraph{Runs: []Run{{Text: "H"}, {Text: "2", Attributes: Attributes{Script: ScriptSub}}, {Text: "O"}}},
		Paragraph{Runs: []Run{{Text: "yellow", Attributes: Attributes{Background: highlightColor}}}},
		Paragraph{Runs: []Run{{Text: "custom", Attributes: Attributes{Background: custom}}}},
	)
	wantMarkdown := strings.Join([]string{
		"E=mc<sup>2</sup>",
		"",
		"H<sub>2</sub>O",
		"",
		"<mark>yellow</mark>",
		"",
		`<mark style="background-color:#123456">custom</mark>`,
	}, "\n")
	if got := in.Markdown(); got != wantMarkdown {
		t.Fatalf("Markdown:\n%s\nwant:\n%s", got, wantMarkdown)
	}
	for name, out := range map[string]Text{
		"Markdown": ParseMarkdown(wantMarkdown),
		"HTML":     ParseHTML(in.HTML()),
	} {
		if !out.Equal(in) {
			t.Errorf("%s round trip:\n%s\nwant:\n%s", name, runsOf(out), runsOf(in))
			for i, p := range out.Paragraphs() {
				t.Logf("%s paragraph %d: %#v", name, i, p)
			}
		}
	}
	data, err := in.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var out Text
	if err := out.UnmarshalJSON(data); err != nil {
		t.Fatal(err)
	}
	if !out.Equal(in) {
		t.Fatalf("JSON round trip: %s, want %s", runsOf(out), runsOf(in))
	}
}

func TestScriptAndHighlightCommands(t *testing.T) {
	doc := NewDocument(NewText("word"))
	doc.SetSelection(0, 4)
	doc.ToggleSuperscript()
	if got := doc.Text().AttributesAt(1).Script; got != ScriptSuper || doc.Formatting().Superscript != FormatOn {
		t.Fatalf("superscript = %v, state %v", got, doc.Formatting().Superscript)
	}
	doc.ToggleSubscript()
	if got := doc.Text().AttributesAt(1).Script; got != ScriptSub || doc.Formatting().Subscript != FormatOn {
		t.Fatalf("subscript = %v, state %v", got, doc.Formatting().Subscript)
	}
	doc.ToggleSubscript()
	if got := doc.Text().AttributesAt(1).Script; got != ScriptNone {
		t.Fatalf("script after toggling off = %v", got)
	}
	doc.ToggleHighlight()
	if got := doc.Text().AttributesAt(1).Background; got != highlightColor || doc.Formatting().Highlight != FormatOn {
		t.Fatalf("highlight = %#v, state %v", got, doc.Formatting().Highlight)
	}
	doc.ToggleHighlight()
	if got := doc.Text().AttributesAt(1).Background; got.A != 0 {
		t.Fatalf("highlight after toggling off = %#v", got)
	}
	doc.Undo()
	if got := doc.Text().AttributesAt(1).Background; got != highlightColor {
		t.Fatalf("undo did not restore highlight: %#v", got)
	}

	mixed := NewDocument(TextOf(Paragraph{Runs: []Run{
		{Text: "a", Attributes: Attributes{Script: ScriptSuper, Background: highlightColor}},
		{Text: "b"},
	}}))
	mixed.SetSelection(0, 2)
	f := mixed.Formatting()
	if f.Superscript != FormatMixed || f.Highlight != FormatMixed {
		t.Fatalf("mixed states = script %v, highlight %v", f.Superscript, f.Highlight)
	}
}

func TestScriptFontAndBaseline(t *testing.T) {
	v := view{base: ui.Font{Size: 20}}
	v.look = look{Theme: Theme{CodeSize: 0.8}, size: 20}
	v.look.Headings[0] = HeadingStyle{Size: 2}
	for _, test := range []struct {
		name      string
		attrs     Attributes
		style     ParagraphStyle
		wantSize  float32
		wantShift float32
	}{
		{"super", Attributes{Script: ScriptSuper}, ParagraphStyle{}, 15, 7},
		{"sub", Attributes{Script: ScriptSub}, ParagraphStyle{}, 15, -7},
		{"heading", Attributes{Script: ScriptSuper}, ParagraphStyle{Heading: 1}, 30, 14},
		{"own size", Attributes{Script: ScriptSuper, Size: 30}, ParagraphStyle{}, 22.5, 10.5},
		{"code block", Attributes{Script: ScriptSub}, ParagraphStyle{CodeBlock: true}, 12, -5.6},
	} {
		t.Run(test.name, func(t *testing.T) {
			span := v.look.span("x", test.attrs, test.style)
			if span.Size != test.wantSize || span.BaselineShift != test.wantShift {
				t.Fatalf("size/shift = %v/%v, want %v/%v", span.Size, span.BaselineShift, test.wantSize, test.wantShift)
			}
		})
	}
}

func TestJustifyAndRuleCodecs(t *testing.T) {
	in := TextOf(
		para("before"),
		Paragraph{Style: ParagraphStyle{Rule: true}},
		Paragraph{Style: ParagraphStyle{Justify: true, Align: ui.Center}, Runs: []Run{{Text: "after"}}},
	)
	if got, want := in.Markdown(), "before\n\n---\n\n<p style=\"text-align:justify;text-align-last:center\">after</p>"; got != want {
		t.Fatalf("Markdown = %q, want %q", got, want)
	}
	parsed := ParseMarkdown("before\n\n---\n\nafter")
	if style := parsed.ParagraphStyleAt(7); !style.Rule {
		t.Fatalf("rule was not parsed: %+v", style)
	}
	html := in.HTML()
	if !strings.Contains(html, `<hr>`) || !strings.Contains(html, `text-align:justify;text-align-last:center`) {
		t.Fatalf("HTML = %s", html)
	}
	out := ParseHTML(html)
	if !out.Equal(in) {
		t.Fatalf("HTML round trip: %q\n%s", runsOf(out), html)
	}
	if style := out.ParagraphStyleAt(out.Len()); !style.Justify || style.Align != ui.Center {
		t.Fatalf("justified style = %+v", style)
	}
	out = ParseRTF([]byte(`{\rtf1\qj justified\par E=mc{\super 2}, H{\sub 2}O}`))
	if style := out.ParagraphStyleAt(0); !style.Justify {
		t.Fatalf("RTF justification = %+v", style)
	}
	if !strings.Contains(out.String(), "justified") {
		t.Fatalf("RTF text = %q", out.String())
	}
}

func TestRuleInsertionAndInput(t *testing.T) {
	doc := NewDocument(NewText("ab"))
	doc.SetSelection(1, 1)
	before := doc.CanUndo()
	if before {
		t.Fatal("new document unexpectedly has undo")
	}
	doc.InsertRule()
	if got, want := doc.Text().Markdown(), "a\n\n---\n\nb"; got != want {
		t.Fatalf("after InsertRule: %q, want %q", got, want)
	}
	doc.Undo()
	if got := doc.Text().String(); got != "ab" || doc.CanRedo() == false {
		t.Fatalf("undo = %q, redo %v", got, doc.CanRedo())
	}
	doc.Redo()
	if got := doc.Text().Markdown(); got != "a\n\n---\n\nb" {
		t.Fatalf("redo = %q", got)
	}

	doc = NewDocument(Text{})
	tt, _ := richTester(t, doc)
	typeRunes(tt, "---")
	if style := doc.Text().ParagraphStyleAt(0); !style.Rule || doc.Text().String() != "" {
		t.Fatalf("typed rule: style %+v, text %q", style, doc.Text().String())
	}
	tt.Key(0, ui.KeyBackspace)
	if style := doc.Text().ParagraphStyleAt(0); style.Rule {
		t.Fatal("Backspace did not leave the rule")
	}

	doc.SetText(Text{})
	doc.SetSelection(0, 0)
	typeRunes(tt, "==x==")
	if got := doc.Text().AttributesAt(0).Background; got != highlightColor {
		t.Fatalf("typed highlight = %#v", got)
	}
}

func TestCalloutAndCodeLanguageCodecs(t *testing.T) {
	in := TextOf(
		Paragraph{Style: ParagraphStyle{Quote: true, Callout: "NOTE"}, Runs: []Run{{Text: "First"}}},
		Paragraph{Style: ParagraphStyle{Quote: true, Callout: "NOTE"}, Runs: []Run{{Text: "Second"}}},
		Paragraph{Style: ParagraphStyle{CodeBlock: true, CodeLanguage: "go"}, Runs: []Run{{Text: "package main"}}},
		Paragraph{Style: ParagraphStyle{CodeBlock: true, CodeLanguage: "go"}, Runs: []Run{{Text: "func main() {}"}}},
	)
	wantMarkdown := "> [!NOTE]\n> First\n>\n> Second\n\n```go\npackage main\nfunc main() {}\n```"
	if got := in.Markdown(); got != wantMarkdown {
		t.Fatalf("Markdown:\n%s\nwant:\n%s", got, wantMarkdown)
	}
	for name, out := range map[string]Text{
		"Markdown": ParseMarkdown(wantMarkdown),
		"HTML":     ParseHTML(in.HTML()),
	} {
		if !out.Equal(in) {
			t.Errorf("%s round trip:\n%s\nwant:\n%s\nHTML: %s", name, dump(out), dump(in), in.HTML())
		}
	}
	if parsed := ParseMarkdown(wantMarkdown); parsed.ParagraphCount() != 4 {
		t.Fatalf("alert marker made a spurious paragraph: %s", dump(parsed))
	}

	doc := NewDocument(NewText("note"))
	doc.SetSelection(0, 4)
	doc.SetCallout("note")
	if style := doc.Text().ParagraphStyleAt(0); style.Callout != "NOTE" || !style.Quote {
		t.Fatalf("SetCallout: %+v", style)
	}
	doc.SetCodeLanguage("go extra words")
	if style := doc.Text().ParagraphStyleAt(0); !style.CodeBlock || style.CodeLanguage != "go" {
		t.Fatalf("SetCodeLanguage: %+v", style)
	}
}

func TestSelectionRects(t *testing.T) {
	paragraphs := make([]Paragraph, 40)
	for i := range paragraphs {
		paragraphs[i] = para("A selection whose words wrap across several lines in a narrow editor, with more text below.")
	}
	doc := NewDocument(TextOf(paragraphs...))
	doc.SetSelection(3, 60)
	if rects, ok := doc.SelectionRects(); ok || len(rects) != 0 {
		t.Fatalf("selection before an editor = %v %v", rects, ok)
	}
	var rects []ui.Rect
	var ok bool
	builds := 0
	tt := ui.NewTester(func(c *ui.Context) {
		builds++
		rects, ok = doc.SelectionRects()
		EditorBase(c, doc, EditorOptions{Font: ui.Font{Size: 10}}).Fill()
	}, 150, 100)
	if !ok || len(rects) < 2 || builds < 2 {
		t.Fatalf("initial selection = %v %v after %d frames", rects, ok, builds)
	}
	for _, r := range rects {
		if r.W <= 0 || r.H <= 0 || r.Y+r.H <= 0 || r.Y >= 100 {
			t.Fatalf("invalid visible rectangle %v", r)
		}
	}
	forward := slices.Clone(rects)
	doc.SetSelection(60, 3)
	tt.Frame()
	if !ok || !slices.Equal(rects, forward) {
		t.Fatalf("backward selection = %v %v, want %v", rects, ok, forward)
	}
	other, otherOK := doc.RangeRects(60, 3)
	if otherOK != ok || !slices.Equal(other, rects) {
		t.Fatalf("RangeRects = %v %v, want %v", other, otherOK, rects)
	}
	doc.SetSelection(5, 5)
	tt.Frame()
	if ok || len(rects) != 0 {
		t.Fatalf("caret selection = %v %v", rects, ok)
	}
	doc.SetSelection(3, 60)
	tt.Frame()
	n := builds
	tt.Frame()
	if builds != n+1 || tt.FramePending() {
		t.Fatalf("settled selection requested frames: %d for one, pending %v", builds-n, tt.FramePending())
	}
	tt.SetFocused(false)
	doc.ScrollBy(100000)
	tt.Frame()
	if ok || len(rects) != 0 {
		t.Fatalf("scrolled-out selection = %v %v", rects, ok)
	}
}

func TestSelectionRectsNewlineAndTable(t *testing.T) {
	doc := NewDocument(NewText("one\ntwo"))
	doc.SetSelection(0, 4)
	var rects []ui.Rect
	var ok bool
	tt := ui.NewTester(func(c *ui.Context) {
		rects, ok = doc.SelectionRects()
		EditorBase(c, doc).Fill()
	}, 300, 200)
	if !ok || len(rects) != 2 {
		t.Fatalf("newline selection = %v %v, want text and newline rectangles", rects, ok)
	}

	doc = NewDocument(TextOf(
		Paragraph{Style: ParagraphStyle{Row: HeaderRow, Columns: "l|r"}, Runs: []Run{{Text: "left\tright"}}},
		Paragraph{Style: ParagraphStyle{Row: BodyRow, Columns: "l|r"}, Runs: []Run{{Text: "a\tb"}}},
	))
	doc.SetSelection(0, doc.Text().Len())
	tt.SetZoom(1)
	tt.Frame()
	if !ok || len(rects) < 4 {
		t.Fatalf("table selection = %v %v, want cells and newlines", rects, ok)
	}
}

func TestRulePaints(t *testing.T) {
	doc := NewDocument(TextOf(Paragraph{Style: ParagraphStyle{Rule: true}}))
	red := ui.RGB(255, 0, 0)
	var box ParagraphBox
	tt := openTester(t, func(c *ui.Context) {
		boxes := doc.VisibleParagraphs()
		if len(boxes) > 0 {
			box = boxes[0]
		}
		EditorBase(c, doc, EditorOptions{Font: ui.Font{Size: 10}, Theme: &Theme{RuleColor: red, RuleWidth: 4}}).Fill()
	}, 300, 100)
	tt.Frame()
	img := tt.Image()
	x, y := img.Bounds().Dx()/2, int(float32(img.Bounds().Dy())*(box.Top+box.Height/2)/100)
	if y < 0 || y >= img.Bounds().Dy() {
		t.Fatalf("rule row %d outside image %v (box %+v)", y, img.Bounds(), box)
	}
	pixel := img.RGBAAt(x, y)
	if pixel.R < 200 || pixel.G > 60 || pixel.B > 60 {
		t.Fatalf("rule pixel = %v at %d,%d, box %+v", pixel, x, y, box)
	}
}
