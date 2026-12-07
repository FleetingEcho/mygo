package mdeditor

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/legacy/ui"
	"github.com/egoist/mygo/legacy/ui/richtext"
)

func TestRawEditorStartsAtTopAndKeepsUserScroll(t *testing.T) {
	doc := NewDocument("# Start\n\n" + strings.Repeat("A paragraph.\n\n", 100))
	binding, err := NewBinding(doc)
	if err != nil {
		t.Fatal(err)
	}
	var scroll ui.ScrollState
	var anchor, caret int
	tt := ui.NewTester(func(c *ui.Context) {
		raw := binding.RawEditor(c)
		raw.Fill().TrackScroll(&scroll)
		anchor, caret = raw.TextAnchorCaret()
	}, 600, 400)
	if scroll.MaxY <= 0 || scroll.Y != 0 || anchor != 0 || caret != 0 {
		t.Fatalf("initial scroll = %v of %v, selection = (%d, %d), want document start", scroll.Y, scroll.MaxY, anchor, caret)
	}
	tt.ClickAt(20, 12)
	if caret == 0 {
		t.Fatal("click did not move the caret")
	}
	clickedCaret := caret
	tt.Scroll(20, 120, 0, 300)
	if scroll.Y <= 0 {
		t.Fatalf("scroll offset = %v after scrolling down", scroll.Y)
	}
	scrolledY := scroll.Y
	tt.Frame()
	if caret != clickedCaret || scroll.Y != scrolledY {
		t.Fatalf("after rebuilding, scroll = %v, caret = %d, want %v and %d", scroll.Y, caret, scrolledY, clickedCaret)
	}
}

func TestBindingShowsSourceLineBreaks(t *testing.T) {
	doc := NewDocument("Tail")
	binding, err := NewBinding(doc)
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Fill().Children(func() {
			raw := binding.RawEditor(c)
			raw.Fill()
			visual := Editor(c.Key("visual"), doc)
			if _, err := binding.Synchronize(raw, visual); err != nil {
				t.Error(err)
			}
		})
	}, 1000, 600)
	rawBox, ok := tt.Find("Raw Markdown")
	if !ok {
		t.Fatal("raw Markdown editor is not visible")
	}
	tt.ClickAt(rawBox.X+1, rawBox.Y+1)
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
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Fill().Children(func() {
			raw := binding.RawEditor(c)
			raw.Fill()
			visual := Editor(c.Key("visual"), doc, Options{Preset: Notion})
			if _, err := binding.Synchronize(raw, visual); err != nil {
				t.Error(err)
			}
		})
	}, 1000, 600)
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
	focus, moveCaret := false, false
	var painted []int
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Fill().Children(func() {
			raw := binding.RawEditor(c)
			raw.Width(350).HeightPercent(100)
			if moveCaret {
				at := strings.Index(binding.Buffer().String(), target) + len(target)
				raw.SetTextSelection(at, at)
				moveCaret = false
			}
			visual := Editor(c.Key("visual"), doc)
			visual.Root.DrawOver(func(*ui.Painter, ui.Rect) {
				if viewport, ok := doc.ScrollViewport(); ok {
					painted = append(painted, viewport.Anchor.Start)
				}
			})
			if _, err := binding.Synchronize(raw, visual); err != nil {
				t.Error(err)
			}
			focus = raw.Focused()
		})
	}, 1000, 500)
	rawBox, ok := tt.Find("Raw Markdown")
	if !ok {
		t.Fatal("raw Markdown editor is not visible")
	}
	tt.ClickAt(rawBox.X+5, rawBox.Y+5)
	moveCaret = true
	tt.Frame()
	boxes := doc.VisibleParagraphs()
	if len(boxes) == 0 || boxes[0].Index == 0 {
		t.Fatalf("the visual viewport did not follow the source caret scroll: %v", boxes)
	}
	tt.Type("!")
	if !focus {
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
	setCaret := false
	var rawViewport ui.TextScrollViewport
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Fill().Children(func() {
			raw := binding.RawEditor(c)
			raw.Width(350).HeightPercent(100).FontSize(12)
			if setCaret {
				raw.SetTextSelection(at, at)
				setCaret = false
			}
			visual := Editor(c.Key("visual"), doc, Options{Preset: Notion})
			if _, err := binding.Synchronize(raw, visual); err != nil {
				t.Error(err)
			}
			rawViewport, _ = raw.TextScrollViewport()
		})
	}, 1000, 610)
	doc.ScrollToParagraph(0, ui.ScrollStart)
	tt.Frame()
	raw, ok := tt.Find("Raw Markdown")
	if !ok {
		t.Fatal("source is not visible")
	}
	tt.ClickAt(raw.X+1, raw.Y+1)
	setCaret = true
	tt.Frame()
	if rawViewport.Anchor.Start != 0 {
		t.Fatalf("source caret should be visible without scrolling: %+v", rawViewport.Anchor)
	}
	for range 35 {
		tt.TypeKey(0, ui.Key2, "2")
		if rawViewport.Anchor.Start != 0 {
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
	moveCaret := false
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Fill().Children(func() {
			raw := binding.RawEditor(c)
			raw.Width(420).HeightPercent(100).NoWrap()
			if moveCaret {
				raw.SetTextSelection(len(line), len(line))
				moveCaret = false
			}
			visual := Editor(c.Key("visual"), doc, Options{Preset: Notion})
			if _, err := binding.Synchronize(raw, visual); err != nil {
				t.Error(err)
			}
		})
	}, 780, 360)
	if _, ok := doc.RangeRects(len(line)-3, len(line)); ok {
		t.Fatal("the end of the wrapped paragraph should initially be below the viewport")
	}
	raw, rawOK := tt.Find("Raw Markdown")
	visual, visualOK := tt.Find("Markdown document")
	if !rawOK || !visualOK {
		t.Fatal("both editors must be visible")
	}
	tt.ClickAt(raw.X+1, raw.Y+1)
	moveCaret = true
	tt.Frame()
	tt.Type(" " + typed)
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
	var sourceAnchor ui.TextScrollAnchor
	var sourceCaret int
	var expected string
	var paintError string
	var paints int
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Fill().Children(func() {
			raw := binding.RawEditor(c)
			raw.Width(460).HeightPercent(100).FontSize(13)
			visual := Editor(c.Key("visual"), doc, Options{Preset: Notion})
			visual.Root.DrawOver(func(*ui.Painter, ui.Rect) {
				if expected == "" {
					return
				}
				paints++
				text := doc.Text().String()
				at := strings.Index(text, expected+marker)
				if at < 0 {
					paintError = "the frame painted before the visual text was updated"
					return
				}
				at = utf8.RuneCountInString(text[:at]) + len(expected) - 1
				rects, visible := doc.RangeRects(at, at+1)
				if !visible {
					paintError = "the frame painted the edit outside the visual viewport"
					return
				}
				viewport, _ := raw.TextScrollViewport()
				visualFraction := float64(rects[0].Y / (visual.Bounds().H - rects[0].H))
				if delta := visualFraction - viewport.CaretFraction; !viewport.CaretVisible || delta < -0.06 || delta > 0.06 {
					paintError = "the edited line did not track the source caret's vertical position"
				}
			})
			if _, err := binding.Synchronize(raw, visual); err != nil {
				t.Error(err)
			}
			viewport, _ := raw.TextScrollViewport()
			sourceAnchor = viewport.Anchor
			_, sourceCaret = raw.TextAnchorCaret()
		})
	}, 1000, 540)
	doc.ScrollToParagraph(0, ui.ScrollStart)
	tt.Frame()
	raw, ok := tt.Find("Raw Markdown")
	if !ok {
		t.Fatal("source is not visible")
	}
	targetLine := strings.Count(source[:strings.Index(source, marker)], "\n")
	lineTop := func() int { return strings.Count(source[:sourceAnchor.Start], "\n") }
	for i := 0; i < 20 && targetLine-lineTop() > 25; i++ {
		tt.Scroll(raw.X+5, raw.Y+20, 0, 180)
	}
	inView := targetLine - lineTop()
	if inView < 12 || inView > 25 {
		t.Fatalf("the source target is not far enough down the viewport: line %d", inView)
	}
	lineStart := strings.Index(source, marker)
	x := raw.X + 2
	for y := raw.Y + float32(inView)*13; y < raw.Y+raw.H; y += 8 {
		tt.ClickAt(x, y)
		if sourceCaret >= lineStart {
			break
		}
	}
	if sourceCaret != lineStart {
		t.Fatalf("clicked source caret at %d, want %d", sourceCaret, lineStart)
	}
	for _, ch := range "updated" {
		expected += string(ch)
		paints, paintError = 0, ""
		tt.Type(string(ch))
		if paints == 0 || paintError != "" {
			t.Fatalf("typing %q produced %d painted frames: %s", ch, paints, paintError)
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
	var rawViewport ui.TextScrollViewport
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Fill().Children(func() {
			raw := binding.RawEditor(c)
			raw.Width(350).HeightPercent(100)
			visual := Editor(c.Key("visual"), doc)
			if _, err := binding.Synchronize(raw, visual); err != nil {
				t.Error(err)
			}
			rawViewport, _ = raw.TextScrollViewport()
		})
	}, 1000, 500)
	raw, rawOK := tt.Find("Raw Markdown")
	visual, visualOK := tt.Find("Markdown document")
	if !rawOK || !visualOK {
		t.Fatal("both editors must be visible")
	}
	tt.Scroll(visual.X+30, visual.Y+50, 0, 350)
	right, _ := doc.ScrollViewport()
	if right.Anchor.Start != len("Intro\n") || right.Anchor.Fraction <= 0 {
		t.Fatalf("visual viewport should be inside the tall image, got %+v", right.Anchor)
	}
	afterImage := strings.Index(binding.Buffer().String(), "Paragraph after")
	if rawViewport.Anchor.Start == 0 || rawViewport.Anchor.Start >= afterImage {
		t.Fatalf("source viewport should be around the image markup, got %+v", rawViewport.Anchor)
	}
	tt.Scroll(raw.X+30, raw.Y+50, 0, 320)
	right, _ = doc.ScrollViewport()
	if rawViewport.Anchor.Start < afterImage || right.Anchor.Start <= len("Intro\n")+1 {
		t.Fatalf("scrolling source did not move both panes past the image: raw %+v, visual %+v", rawViewport.Anchor, right.Anchor)
	}
	start := rawViewport.Anchor
	tt.Frame()
	stable, _ := doc.ScrollViewport()
	if stable.Anchor != right.Anchor || rawViewport.Anchor != start {
		t.Fatal("the follower moved its leader on an idle frame")
	}
	if tt.FramePending() {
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
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Fill().Children(func() {
			raw := binding.RawEditor(c)
			raw.Fill()
			rich := Editor(c.Key("rich"), doc)
			if _, err := binding.Synchronize(raw, rich); err != nil {
				t.Error(err)
			}
			if rich.Changed() {
				notified++
			}
		})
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
	ui.NewTester(func(c *ui.Context) {
		raw := first.RawEditor(c)
		rich := Editor(c.Key("second"), secondDoc)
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
	tt := ui.NewTester(func(c *ui.Context) {
		raw := binding.RawEditor(c)
		rich := Editor(c.Key("rich"), doc)
		if _, err := binding.Synchronize(raw, rich); err != nil {
			t.Error(err)
		}
	}, 1000, 600)
	binding.Buffer().Set(rawText)
	tt.Frame()
	doc.Edit(func(edit *richtext.Edit) {
		edit.FormatParagraphs(0, 0, func(style *richtext.ParagraphStyle) { style.ID = "title" })
	})
	tt.Frame()
	if got := binding.Buffer().String(); got != rawText {
		t.Fatalf("rich-only format normalized source: %q, want %q", got, rawText)
	}
	// Alignment has no Markdown: the source says it in HTML.
	doc.Edit(func(edit *richtext.Edit) {
		edit.FormatParagraphs(0, 0, func(style *richtext.ParagraphStyle) { style.Align = ui.Center })
	})
	tt.Frame()
	if got, want := binding.Buffer().String(), `<h1 align="center">Heading</h1>`; got != want {
		t.Fatalf("aligned source: %q, want %q", got, want)
	}
}
