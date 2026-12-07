package mdeditor

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// pairViews builds a raw and a visual view of binding in a row, kept
// synchronized as either changes.
func pairViews(t *testing.T, binding *Binding, opts Options, rawStyle ...style.Attr) (raw RawView, visual View) {
	ui.Row().Style(style.Grow(1), style.Align(style.Stretch), style.MinHeight(0)).Children(func() {
		raw = binding.RawEditor()
		raw.Style(rawStyle...)
		sync := func() {
			if _, err := binding.Synchronize(raw, visual); err != nil {
				t.Error(err)
			}
		}
		changed := opts.OnChange
		opts.OnChange = func() {
			sync()
			if changed != nil {
				changed()
			}
		}
		visual = Editor(binding.doc, opts)
		raw.area.OnChange(sync)
		sync()
	})
	return raw, visual
}

// settle runs the frames in which one view follows the other.
func settle(tt *ui.Tester) {
	for range 3 {
		tt.Frame()
	}
}

func TestRawEditorStartsAtTopAndKeepsUserScroll(t *testing.T) {
	doc := NewDocument("# Start\n\n" + strings.Repeat("A paragraph.\n\n", 100))
	binding, err := NewBinding(doc)
	if err != nil {
		t.Fatal(err)
	}
	var raw RawView
	var viewport ui.Reader[ui.TextScrollViewport]
	tt := ui.NewTester(func() {
		raw = binding.RawEditor()
		raw.Style(style.Grow(1))
		viewport = raw.area.TrackScrollViewport()
	}, 600, 400)
	settle(tt)
	top := func() int { return ui.Untrack(viewport.Get).Anchor.Start }
	caret := func() int { _, z := raw.area.TextSelection(); return z }
	if top() != 0 || caret() != 0 {
		t.Fatalf("the editor starts at rune %d, the caret at %d", top(), caret())
	}
	tt.ClickAt(ui.Point{X: 20, Y: 12})
	tt.Frame()
	clicked := caret()
	if clicked == 0 {
		t.Fatal("click did not move the caret")
	}
	tt.Scroll(ui.Point{X: 20, Y: 120}, 0, 300)
	settle(tt)
	scrolled := top()
	if scrolled <= 0 {
		t.Fatal("the editor did not scroll")
	}
	settle(tt)
	if caret() != clicked || top() != scrolled {
		t.Fatalf("the view moved to rune %d, the caret to %d", top(), caret())
	}
}

func TestBindingShowsSourceLineBreaks(t *testing.T) {
	doc := NewDocument("Tail")
	binding, err := NewBinding(doc)
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(func() { pairViews(t, binding, Options{}, style.Grow(1)) }, 1000, 600)
	rawBox, ok := tt.Find("Raw Markdown")
	if !ok {
		t.Fatal("raw Markdown editor is not visible")
	}
	tt.ClickAt(ui.Point{X: rawBox.X + 1, Y: rawBox.Y + 1})
	tt.Type("first\n")
	tt.Type("**second**\n\n")
	if got, want := doc.Text().String(), "first\u2028second\nTail"; got != want {
		t.Fatalf("visual text = %q, want %q", got, want)
	}
	if got, want := binding.Buffer().String(), "first\n**second**\n\nTail"; got != want {
		t.Fatalf("source = %q, want %q", got, want)
	}
	if !doc.Text().AttributesAt(len("first\n")).Bold() {
		t.Fatal("formatting was lost across the source line break")
	}
	doc.Edit(func(edit *richtext.Edit) {
		edit.Format(len("first\n"), len("first\nsecond"), func(a *richtext.Attributes) { a.Italic = true })
	})
	tt.Frame()
	if got := binding.Buffer().String(); !strings.Contains(got, "***second***") {
		t.Fatalf("visual formatting did not synchronize: source = %q", got)
	}
	if got := doc.Text().String(); got != "first\u2028second\nTail" {
		t.Fatalf("visual formatting changed the line breaks: %q", got)
	}
}

func TestBindingBackspaceFromHeadingAfterTable(t *testing.T) {
	const markdown = "| Key | Value |\n| --- | --- |\n| A | B |\n\n## 表达式"
	doc := NewDocument(markdown)
	binding, err := NewBinding(doc)
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(func() { pairViews(t, binding, Options{Preset: Notion}, style.Grow(1)) }, 1000, 600)
	if err := tt.Click("Markdown document"); err != nil {
		t.Fatal(err)
	}
	heading, _ := doc.Text().ParagraphRange(doc.Text().Len())
	doc.SetSelection(heading, heading)
	tt.Frame()

	tt.Key(0, ui.KeyBackspace)
	if a, z := doc.Selection(); a != heading-1 || z != a {
		t.Errorf("selection after Backspace = (%d, %d), want caret at the end of the table (%d)", a, z, heading-1)
	}
	if got := binding.Buffer().String(); got != markdown {
		t.Errorf("Backspace at the table boundary changed the source to %q", got)
	}
	if doc.CanUndo() {
		t.Error("moving to the table created an undo step")
	}
}

func TestBindingRevealsVisualParagraphDuringSourceInput(t *testing.T) {
	const target = "target line"
	doc := NewDocument(strings.Repeat("Paragraph above.\n\n", 40) +
		target + "\n\n" + strings.Repeat("Paragraph below.\n\n", 40))
	doc.SetSelection(0, 0)
	binding, err := NewBinding(doc)
	if err != nil {
		t.Fatal(err)
	}
	var raw RawView
	var painted []int
	tt := ui.NewTester(func() {
		raw, _ = pairViews(t, binding, Options{}, style.Width(350))
		ui.AfterFrame(func() {
			if viewport, ok := doc.ScrollViewport(); ok {
				painted = append(painted, viewport.Anchor.Start)
			}
		})
	}, 1000, 500)
	rawBox, ok := tt.Find("Raw Markdown")
	if !ok {
		t.Fatal("raw Markdown editor is not visible")
	}
	tt.ClickAt(ui.Point{X: rawBox.X + 5, Y: rawBox.Y + 5})
	at := strings.Index(binding.Buffer().String(), target) + len(target)
	raw.area.SetTextSelection(at, at)
	settle(tt)
	boxes := doc.VisibleParagraphs()
	if len(boxes) == 0 || boxes[0].Index == 0 {
		t.Fatalf("the visual viewport did not follow the source caret scroll: %v", boxes)
	}
	tt.Type("!")
	settle(tt)
	if !raw.Focused() {
		t.Fatal("following the source edit took focus from the raw editor")
	}
	if anchor, caret := doc.Selection(); anchor != 0 || caret != 0 {
		t.Fatalf("following the source edit changed the visual selection to (%d, %d)", anchor, caret)
	}
	found := false
	for _, box := range doc.VisibleParagraphs() {
		if doc.Text().Slice(box.Start, min(box.Start+len(target)+1, doc.Text().Len())).String() == target+"!" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("edited paragraph is not visible")
	}
	if len(painted) == 0 {
		t.Fatal("the visual editor did not paint")
	}
	painted = painted[len(painted)-1:]
	for range 12 {
		tt.Key(0, ui.KeyEnter)
		tt.Type("new line")
		settle(tt)
	}
	for i := 1; i < len(painted); i++ {
		if painted[i] < painted[i-1] {
			t.Fatalf("the painted visual viewport jumped back from rune %d to %d", painted[i-1], painted[i])
		}
	}
}

func TestBindingRevealsEditBelowShorterVisualViewport(t *testing.T) {
	doc := NewDocument("# Markdown editor playground\n\nddd\n\n" +
		strings.Repeat("dad\n\naw\n\ndwa\n\nd\n\nwad\n\nwa\n\nda\n\nw\n\n", 3) +
		"d\n\nmarker\n\n" + strings.Repeat("other line\n\n", 40))
	doc.SetSelection(0, 0)
	binding, err := NewBinding(doc)
	if err != nil {
		t.Fatal(err)
	}
	// The source fits more lines than the visual editor because it has
	// single line breaks and a smaller font.
	source := "# Markdown editor playground\n\nddd\n\n" +
		strings.Repeat("dad\naw\ndwa\nd\nwad\nwa\nda\nw\n", 3) +
		"d\nmarker\n" + strings.Repeat("other line\n\n", 40)
	binding.Buffer().Set(source)
	at := strings.Index(source, "marker") + len("marker")
	var view RawView
	var viewport ui.Reader[ui.TextScrollViewport]
	tt := ui.NewTester(func() {
		view, _ = pairViews(t, binding, Options{Preset: Notion}, style.Width(350), style.FontSize(12), style.LineHeight(1.1))
		viewport = view.area.TrackScrollViewport()
	}, 1000, 610)
	rawTop := func() int { return ui.Untrack(viewport.Get).Anchor.Start }
	doc.ScrollToParagraph(0, style.Start)
	tt.Frame()
	raw, ok := tt.Find("Raw Markdown")
	if !ok {
		t.Fatal("source is not visible")
	}
	tt.ClickAt(ui.Point{X: raw.X + 1, Y: raw.Y + 1})
	view.area.SetTextSelection(at, at)
	settle(tt)
	if rawTop() != 0 {
		t.Fatalf("source caret should be visible without scrolling: %d", rawTop())
	}
	for range 35 {
		tt.Type("2")
		settle(tt)
		if rawTop() != 0 {
			t.Fatal("typing scrolled the source viewport")
		}
		visual, _ := tt.Find("Markdown document")
		// The line is one of its paragraph's: find where it is drawn.
		text := doc.Text().String()
		line := utf8.RuneCountInString(text[:strings.Index(text, "marker")])
		rects, visible := doc.RangeRects(line, line+len("marker"))
		if !visible || len(rects) == 0 || rects[0].Y < 0 || rects[0].Y+rects[0].H > visual.H+0.1 {
			t.Fatalf("typing did not fully reveal the visual line: %v in %v", rects, visual.H)
		}
	}
}

func TestBindingRevealsEditedWrappedLine(t *testing.T) {
	const typed = "visible"
	line := strings.Repeat("long wrapped line ", 95) + "at the end"
	doc := NewDocument(line + "\n\nAfter")
	doc.SetSelection(0, 0)
	binding, err := NewBinding(doc)
	if err != nil {
		t.Fatal(err)
	}
	var view RawView
	tt := ui.NewTester(func() {
		view, _ = pairViews(t, binding, Options{Preset: Notion}, style.Width(420), style.NoWrap(true))
	}, 780, 360)
	tt.Frame()
	if _, ok := doc.RangeRects(len(line)-3, len(line)); ok {
		t.Fatal("the end of the wrapped paragraph should initially be below the viewport")
	}
	raw, rawOK := tt.Find("Raw Markdown")
	visual, visualOK := tt.Find("Markdown document")
	if !rawOK || !visualOK {
		t.Fatal("both editors must be visible")
	}
	tt.ClickAt(ui.Point{X: raw.X + 1, Y: raw.Y + 1})
	view.area.SetTextSelection(len(line), len(line))
	settle(tt)
	tt.Type(" " + typed)
	settle(tt)
	start := len(line) + 1
	rects, ok := doc.RangeRects(start, start+len(typed))
	if !ok || len(rects) == 0 {
		t.Fatal("the line containing the new text is out of view")
	}
	for _, rect := range rects {
		if rect.Y < 0 || rect.Y+rect.H > visual.H+0.1 {
			t.Fatalf("the line containing the new text is clipped: %+v in %v DIPs", rect, visual.H)
		}
	}
}

func TestBindingFollowsEditingInScrolledSource(t *testing.T) {
	const marker = "dwadwadwmkdwamkd"
	source := "# Markdown editor playground\n\n" +
		strings.Repeat("d\nsad\nsa\nd\nasdsa\nd\nad\nwa\n", 10) +
		"dwa\ndwadwad\nd\nwad\nwa\ndw\nad\nwa\n" + marker + "\n" +
		strings.Repeat("d\nwad\nwa\ndw\nad\nwa\ndwa\n", 20)
	doc := NewDocument("# Markdown editor playground")
	doc.SetSelection(0, 0)
	binding, err := NewBinding(doc)
	if err != nil {
		t.Fatal(err)
	}
	binding.Buffer().Set(source)
	var view RawView
	var visual View
	var viewport ui.Reader[ui.TextScrollViewport]
	tt := ui.NewTester(func() {
		view, visual = pairViews(t, binding, Options{Preset: Notion}, style.Width(460), style.FontSize(13))
		viewport = view.area.TrackScrollViewport()
	}, 1000, 540)
	doc.ScrollToParagraph(0, style.Start)
	settle(tt)
	raw, ok := tt.Find("Raw Markdown")
	if !ok {
		t.Fatal("source is not visible")
	}
	targetLine := strings.Count(source[:strings.Index(source, marker)], "\n")
	lineTop := func() int { return strings.Count(source[:ui.Untrack(viewport.Get).Anchor.Start], "\n") }
	for i := 0; i < 20 && targetLine-lineTop() > 25; i++ {
		tt.Scroll(ui.Point{X: raw.X + 5, Y: raw.Y + 20}, 0, 180)
		settle(tt)
	}
	inView := targetLine - lineTop()
	if inView < 12 || inView > 25 {
		t.Fatalf("the source target is not far enough down the viewport: line %d", inView)
	}
	lineStart := strings.Index(source, marker)
	var sourceCaret int
	x := raw.X + 2
	for y := raw.Y + float32(inView)*10; y < raw.Y+raw.H; y += 8 {
		tt.ClickAt(ui.Point{X: x, Y: y})
		tt.Frame()
		if _, sourceCaret = view.area.TextSelection(); sourceCaret >= lineStart {
			break
		}
	}
	if sourceCaret != lineStart {
		t.Fatalf("clicked source caret at %d, want %d", sourceCaret, lineStart)
	}
	expected := ""
	for _, ch := range "updated" {
		expected += string(ch)
		tt.Type(string(ch))
		settle(tt)
		text := doc.Text().String()
		at := strings.Index(text, expected+marker)
		if at < 0 {
			t.Fatalf("the visual text was not updated for %q", expected)
		}
		at = utf8.RuneCountInString(text[:at]) + len(expected) - 1
		rects, visible := doc.RangeRects(at, at+1)
		if !visible {
			t.Fatalf("typing %q left the edit outside the visual viewport", expected)
		}
		source := ui.Untrack(viewport.Get)
		fraction := float64(rects[0].Y / (visual.Text().Bounds().H - rects[0].H))
		if delta := fraction - source.CaretFraction; !source.CaretVisible || delta < -0.06 || delta > 0.06 {
			t.Fatalf("typing %q: the edited line is %.2f down, the source caret %.2f", expected, fraction, source.CaretFraction)
		}
	}
}

func TestBindingFollowsScrollInEitherPaneAcrossAnImage(t *testing.T) {
	doc := NewDocument("Intro\n\n![Tall image](tall.png)\n\n" + strings.Repeat("Paragraph after the image.\n\n", 80))
	doc.Edit(func(edit *richtext.Edit) {
		at := len("Intro\n")
		attrs := edit.Text().AttributesAt(at)
		image := *attrs.Attachment
		image.Width, image.Height = 100, 900
		attrs.Attachment = &image
		edit.ReplaceString(at, at+1, string(richtext.ObjectReplacement), attrs)
	})
	doc.SetSelection(0, 0)
	binding, err := NewBinding(doc)
	if err != nil {
		t.Fatal(err)
	}
	var viewport ui.Reader[ui.TextScrollViewport]
	tt := ui.NewTester(func() {
		raw, _ := pairViews(t, binding, Options{}, style.Width(350))
		viewport = raw.area.TrackScrollViewport()
	}, 1000, 500)
	settle(tt)
	anchorOfRaw := func() ui.TextScrollAnchor { return ui.Untrack(viewport.Get).Anchor }
	raw, rawOK := tt.Find("Raw Markdown")
	visual, visualOK := tt.Find("Markdown document")
	if !rawOK || !visualOK {
		t.Fatal("both editors must be visible")
	}
	tt.Scroll(ui.Point{X: visual.X + 30, Y: visual.Y + 50}, 0, 350)
	settle(tt)
	right, _ := doc.ScrollViewport()
	if right.Anchor.Start != len("Intro\n") || right.Anchor.Fraction <= 0 {
		t.Fatalf("visual viewport should be inside the tall image, got %+v", right.Anchor)
	}
	afterImage := strings.Index(binding.Buffer().String(), "Paragraph after")
	if anchorOfRaw().Start == 0 || anchorOfRaw().Start >= afterImage {
		t.Fatalf("source viewport should be around the image markup, got %+v", anchorOfRaw())
	}
	tt.Scroll(ui.Point{X: raw.X + 30, Y: raw.Y + 50}, 0, 320)
	settle(tt)
	right, _ = doc.ScrollViewport()
	if anchorOfRaw().Start < afterImage || right.Anchor.Start <= len("Intro\n")+1 {
		t.Fatalf("scrolling source did not move both panes past the image: raw %+v, visual %+v", anchorOfRaw(), right.Anchor)
	}
	start := anchorOfRaw()
	tt.Frame()
	stable, _ := doc.ScrollViewport()
	if stable.Anchor != right.Anchor || anchorOfRaw() != start {
		t.Fatal("the follower moved its leader on an idle frame")
	}
	if tt.FrameRequested() {
		t.Fatal("linked viewports continued requesting frames after settling")
	}
}

func TestBindingViewChangedTerminatesAfterSync(t *testing.T) {
	doc := NewDocument("Start")
	binding, err := NewBinding(doc)
	if err != nil {
		t.Fatal(err)
	}
	notified := 0
	tt := ui.NewTester(func() {
		pairViews(t, binding, Options{OnChange: func() { notified++ }}, style.Grow(1))
	}, 1000, 600)
	if notified != 0 {
		t.Fatalf("initial build reported %d changes", notified)
	}
	if err := tt.Click("Raw Markdown"); err != nil {
		t.Fatal(err)
	}
	tt.Type("!")
	if notified != 1 {
		t.Fatalf("raw edit reported %d changes, want 1", notified)
	}
	for range 3 {
		tt.Frame()
	}
	if notified != 1 {
		t.Fatalf("idle builds reported %d redundant changes", notified-1)
	}
	if got := doc.Text().String(); got != "Start!" {
		t.Fatalf("document = %q, want Start!", got)
	}
}

func TestBindingRejectsMismatchedViews(t *testing.T) {
	firstDoc, secondDoc := NewDocument("first"), NewDocument("second")
	first, err := NewBinding(firstDoc)
	if err != nil {
		t.Fatal(err)
	}
	var syncErr error
	ui.NewTester(func() {
		raw := first.RawEditor()
		rich := Editor(secondDoc)
		_, syncErr = first.Synchronize(raw, rich)
	}, 900, 500)
	if syncErr == nil || !strings.Contains(syncErr.Error(), "different Document") {
		t.Fatalf("mismatched synchronization error = %v", syncErr)
	}
}

func TestBindingPreservesExactNoncanonicalSource(t *testing.T) {
	doc := NewDocument("Heading\n======")
	binding, err := NewBinding(doc)
	if err != nil {
		t.Fatal(err)
	}
	const rawText = "Heading\n======"
	var view RawView
	var rich View
	tt := ui.NewTester(func() { view, rich = pairViews(t, binding, Options{}, style.Grow(1)) }, 1000, 600)
	sync := func() {
		t.Helper()
		if _, err := binding.Synchronize(view, rich); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	binding.Buffer().Set(rawText)
	sync()
	doc.Edit(func(edit *richtext.Edit) {
		edit.FormatParagraphs(0, 0, func(style *richtext.ParagraphStyle) { style.ID = "title" })
	})
	tt.Frame()
	if got := binding.Buffer().String(); got != rawText {
		t.Fatalf("rich-only format normalized source: %q, want %q", got, rawText)
	}
	// Alignment has no Markdown: the source says it in HTML.
	doc.Edit(func(edit *richtext.Edit) {
		edit.FormatParagraphs(0, 0, func(style *richtext.ParagraphStyle) { style.Align = richtext.AlignCenter })
	})
	tt.Frame()
	if got, want := binding.Buffer().String(), `<h1 align="center">Heading</h1>`; got != want {
		t.Fatalf("aligned source: %q, want %q", got, want)
	}
}
