package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
	"github.com/egoist/mygo/ui/richtext"
)

func TestPresets(t *testing.T) {
	a := newApp()
	for preset := range a.docs {
		a.preset = preset
		ui.NewTester(a.view, 1000, 720)
	}
}

func TestNotionExampleParagraphDrag(t *testing.T) {
	a := newApp()
	doc := a.docs[mdeditor.Notion]
	tt := ui.NewTester(a.view, 1000, 720)
	target := "Drag this paragraph below the next one."
	index := 0
	for _, paragraph := range doc.Text().Paragraphs() {
		var text strings.Builder
		for _, run := range paragraph.Runs {
			text.WriteString(run.Text)
		}
		if text.String() == target {
			doc.ScrollToParagraph(index, ui.ScrollCenter)
			tt.Frame()
			break
		}
		index++
	}
	if index == doc.Text().ParagraphCount() {
		t.Fatalf("target paragraph %q not found in the document", target)
	}
	editorBox, ok := tt.Find("Markdown document")
	if !ok {
		t.Fatal("rich editor is not visible")
	}
	var x, y float32
	for _, box := range doc.VisibleParagraphs() {
		if box.Index == index {
			x, y = editorBox.X+20, editorBox.Y+box.Top+box.Height/4
			break
		}
	}
	if x == 0 {
		t.Fatal("source paragraph has no visible box")
	}
	tt.Move(x, y)
	tt.Frame()
	grip, ok := tt.Find("Block menu and drag")
	if !ok {
		t.Fatal("source paragraph has no drag handle")
	}
	var targetX, targetY float32
	for _, box := range doc.VisibleParagraphs() {
		if box.Index == index+1 {
			targetX, targetY = editorBox.X+editorBox.W/2, editorBox.Y+box.Top+box.Height+2
		}
	}
	gx, gy := grip.X+grip.W/2, grip.Y+grip.H/2
	tt.Press(gx, gy)
	tt.Move(gx+20, gy)
	for i := 1; i <= 8; i++ {
		fraction := float32(i) / 8
		tt.Move(gx+20+(targetX-gx-20)*fraction, gy+(targetY-gy)*fraction)
	}
	tt.Release(targetX, targetY)
	newIndex := -1
	i := 0
	for _, paragraph := range doc.Text().Paragraphs() {
		var text strings.Builder
		for _, run := range paragraph.Runs {
			text.WriteString(run.Text)
		}
		if text.String() == target {
			newIndex = i
			break
		}
		i++
	}
	if newIndex != index+1 {
		t.Fatalf("source paragraph moved to %d, want %d (drop after the next paragraph)", newIndex, index+1)
	}
}

func TestSourceToggleOpensPairedPane(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 1200, 760)
	if err := tt.Click("Side by side"); err != nil {
		t.Fatal(err)
	}
	if !a.split {
		t.Fatal("Source did not enable the split view")
	}
	if _, ok := tt.Find("Raw Markdown"); !ok {
		t.Fatal("raw Markdown editor is not visible")
	}
	if _, ok := tt.Find("Markdown document"); !ok {
		t.Fatal("visual Markdown editor is not visible")
	}
}

func TestSourceToggleSyncsEditsMadeWhileHidden(t *testing.T) {
	a := newApp()
	doc := a.docs[mdeditor.Notion]
	binding := a.bindings[mdeditor.Notion]
	tt := ui.NewTester(a.view, 1100, 720)
	doc.InsertText("edited before opening Source")
	tt.Frame()
	if err := tt.Click("Side by side"); err != nil {
		t.Fatal(err)
	}
	if got := binding.Buffer().String(); !strings.Contains(got, "edited before opening Source") {
		t.Fatalf("opening Source missed an earlier visual edit: %q", got)
	}
}

// Beside the source, the source is the only editor: what is typed there
// reaches the preview, and the preview is read-only.
func TestSplitViewEditsTheSourceAndPreviews(t *testing.T) {
	a := newApp()
	doc := mdeditor.NewDocument("# Intro\n\nRaw **start**.")
	a.docs[mdeditor.Notion] = doc
	binding, err := mdeditor.NewBinding(doc)
	if err != nil {
		t.Fatal(err)
	}
	a.bindings[mdeditor.Notion] = binding
	a.split = true
	tt := ui.NewTester(a.view, 1200, 760)
	if err := tt.Click("Raw Markdown"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyEnd)
	tt.Type("\n\nTyped in source")
	if got := doc.Text().String(); !strings.Contains(got, "Typed in source") {
		t.Fatalf("raw input did not update the preview: %q", got)
	}
	// Nothing done in the preview changes either pane.
	text, raw := doc.Text().String(), binding.Buffer().String()
	if err := tt.Click("Markdown document"); err != nil {
		t.Fatal(err)
	}
	start := strings.Index(text, "start")
	doc.SetSelection(start, start+len("start"))
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyI)
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Type("typed in the preview")
	tt.Key(0, ui.KeyEnter)
	tt.Key(0, ui.KeyBackspace)
	tt.SetClipboard("pasted")
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Key(ui.Cmd, ui.KeyX)
	tt.Key(ui.Cmd, ui.KeyZ)
	if got := doc.Text().String(); got != text {
		t.Fatalf("the preview was edited: %q, was %q", got, text)
	}
	if got := binding.Buffer().String(); got != raw {
		t.Fatalf("the preview changed the source: %q, was %q", got, raw)
	}
	// The source keeps editing, from where it was.
	if err := tt.Click("Raw Markdown"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyEnd)
	tt.Type("!")
	if got := doc.Text().String(); !strings.HasSuffix(got, "Typed in source!") {
		t.Fatalf("continued raw input landed incorrectly: %q", got)
	}
}

func TestNotionSourceFollowsRepeatedNumberAndEnter(t *testing.T) {
	a := newApp()
	a.split = true
	doc := a.docs[mdeditor.Notion]
	binding := a.bindings[mdeditor.Notion]
	tt := ui.NewTester(a.view, 1000, 620)
	raw, ok := tt.Find("Raw Markdown")
	if !ok {
		t.Fatal("raw Markdown editor is not visible")
	}
	tt.ClickAt(raw.X+1, raw.Y+1)
	for range 2 {
		tt.Key(0, ui.KeyDown)
	}
	tt.Key(0, ui.KeyEnter)
	assertLastLineVisible := func(prefix string) {
		t.Helper()
		// A line of the source is a line of its paragraph.
		text := strings.ReplaceAll(doc.Text().String(), "\u2028", "\n")
		at := strings.Index(text, prefix)
		if at < 0 {
			t.Fatalf("the typed lines are missing from the visual document")
		}
		lastRune := len([]rune(text[:at+len(prefix)-1]))
		visual, _ := tt.Find("Markdown document")
		rects, ok := doc.RangeRects(lastRune, lastRune+1)
		if !ok || len(rects) == 0 || rects[0].Y < 0 || rects[0].Y+rects[0].H > visual.H+0.1 {
			t.Fatalf("last typed number at rune %d is out of view: %v in %v", lastRune, rects, visual.H)
		}
	}
	const repetitions = 60
	for i := range repetitions {
		tt.TypeKey(0, ui.Key1, "1")
		prefix := strings.Repeat("\n1", i+1)
		assertLastLineVisible(prefix)
		tt.Key(0, ui.KeyEnter)
		assertLastLineVisible(prefix)
	}
	tt.TypeKey(0, ui.Key2, "2")
	prefix := strings.Repeat("\n1", repetitions) + "\n2"
	if !strings.Contains(binding.Buffer().String(), prefix) {
		t.Fatal("source is missing the full repeated input")
	}
	assertLastLineVisible(prefix)
}

func TestNotionCanScrollToLastParagraph(t *testing.T) {
	const ending = "Scroll back up and watch the outline follow."
	for _, tc := range []struct {
		name, label string
		split       bool
	}{
		{"source pane", "Raw Markdown", true},
		{"visual pane", "Markdown document", true},
		{"visual only", "Markdown document", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newApp()
			a.split = tc.split
			doc := a.docs[mdeditor.Notion]
			const height = 620
			tt := ui.NewTester(a.view, 1000, height)
			pane, ok := tt.Find(tc.label)
			if !ok {
				t.Fatalf("%s pane is not visible", tc.label)
			}
			move := func(dy float32) { tt.Scroll(pane.X+80, pane.Y+100, 0, dy) }
			for range 90 {
				move(100)
			}
			viewport, ok := doc.ScrollViewport()
			if !ok || !viewport.Anchor.AtEnd {
				t.Fatalf("visual pane did not reach bottom: %+v", viewport)
			}
			text := doc.Text()
			if !strings.HasSuffix(text.String(), ending) {
				t.Fatal("the final paragraph is missing")
			}
			rects, visible := doc.RangeRects(text.Len()-len(ending), text.Len())
			visual, _ := tt.Find("Markdown document")
			if !visible || len(rects) == 0 || rects[len(rects)-1].Y+visual.Y+rects[len(rects)-1].H > height+0.5 {
				t.Fatalf("the final visual paragraph is clipped: %+v (editor %+v)", rects, visual)
			}
			move(-140)
			after, _ := doc.ScrollViewport()
			if after.Anchor == viewport.Anchor {
				t.Fatal("scrolling up from the bottom did not move the visual pane")
			}
			if tc.label == "Raw Markdown" {
				tt.ClickAt(pane.X+20, pane.Y+40)
				tt.Key(ui.Cmd, ui.KeyEnd)
				caret, ok := tt.TextCaret()
				if !ok || caret.H <= 0 || caret.Y+caret.H > height+0.5 {
					t.Fatalf("the raw caret at the end is clipped: %+v", caret)
				}
			}
		})
	}
}

func TestSplitViewRestoresOfflineImageRenderer(t *testing.T) {
	a := newApp()
	a.split = true
	doc := a.docs[mdeditor.Notion]
	binding := a.bindings[mdeditor.Notion]
	ui.NewTester(a.view, 1200, 760)
	at := strings.Index(binding.Buffer().String(), "editor-preview.png")
	if at < 0 {
		t.Fatal("offline image source is missing")
	}
	binding.Buffer().Replace(binding.Buffer().RuneOffsetOfByte(at), binding.Buffer().RuneOffsetOfByte(at), "preview ")
	ui.NewTester(a.view, 1200, 760)
	for _, run := range doc.Text().Runs(0, doc.Text().Len()) {
		attachment := run.Attributes.Attachment
		if attachment != nil && attachment.URL == "editor-preview.png" && attachment.Draw == nil {
			t.Fatal("raw import discarded the offline image painter")
		}
	}
}

func TestNotionPlaygroundParsesItsExamples(t *testing.T) {
	text := newApp().docs[mdeditor.Notion].Text()
	markdown := text.Markdown()
	objects := map[richtext.ObjectKind]bool{}
	for _, run := range text.Runs(0, text.Len()) {
		if a := run.Attributes.Attachment; a != nil {
			objects[a.Kind] = true
		}
	}
	for _, kind := range []richtext.ObjectKind{richtext.ContentsObject, richtext.MathObject, richtext.DisplayMathObject, richtext.FootnoteReference, richtext.FootnoteDefinition} {
		if !objects[kind] {
			t.Errorf("the playground has no object of kind %d", kind)
		}
	}
	for _, sample := range []string{
		"[TOC]", "$E = mc^2$", "\\begin{pmatrix}", "[^sample]: This note", "```mermaid\n",
		"<u>underline</u>", "<sup>2</sup>", "<sub>2</sub>", "<mark>highlight</mark>",
		"[!NOTE]", "[!TIP]", "[!IMPORTANT]", "[!WARNING]", "[!CAUTION]",
		"```jsx\n", "```tsx\n", "```go\n", "```\nA fenced block with no language.",
		"| :--- | :---: | ---: |", "<br>", "###### One last heading", "- [x] Open the notebook",
	} {
		if !strings.Contains(markdown, sample) {
			t.Errorf("parsed playground is missing %q", sample)
		}
	}
	var centered, rightAligned, justified, offlineImage bool
	for _, paragraph := range text.Paragraphs() {
		centered = centered || paragraph.Style.Align == ui.Center
		rightAligned = rightAligned || paragraph.Style.Align == ui.End
		justified = justified || paragraph.Style.Justify
		for _, run := range paragraph.Runs {
			if attachment := run.Attributes.Attachment; attachment != nil && attachment.URL == "editor-preview.png" {
				offlineImage = attachment.Draw != nil
			}
		}
	}
	if !centered || !rightAligned || !justified || !offlineImage {
		t.Fatalf("centered %v, right-aligned %v, justified %v, offline image %v", centered, rightAligned, justified, offlineImage)
	}
}

// Typing in the source places the visual pane by the caret's line. Moving to
// the visual pane must leave it there, not move it to the source's own top.
func TestSwitchingFromSourceToVisualKeepsVisualPosition(t *testing.T) {
	for _, preset := range []mdeditor.Preset{mdeditor.Notion, mdeditor.Simple} {
		a := newApp()
		a.preset, a.split = int(preset), true
		doc := a.docs[preset]
		tt := ui.NewTester(a.view, 1000, 620)
		raw, _ := tt.Find("Raw Markdown")
		visual, _ := tt.Find("Markdown document")
		for range 12 {
			tt.Scroll(raw.X+80, raw.Y+100, 0, 40)
		}
		tt.ClickAt(raw.X+60, raw.Y+200)
		for i := range 40 {
			tt.TypeKey(0, ui.KeyA, "a")
			if i%7 == 6 {
				tt.Key(0, ui.KeyEnter)
			}
		}
		before, _ := doc.ScrollViewport()
		tt.ClickAt(visual.X+visual.W/2, visual.Y+visual.H/2)
		after, _ := doc.ScrollViewport()
		if after.Anchor.Start != before.Anchor.Start {
			t.Fatalf("preset %d: the visual pane moved from paragraph %d to %d when it took the focus", preset, before.Anchor.Start, after.Anchor.Start)
		}
	}
}

// A Markdown image loads off the UI thread into its attachment. One that cannot
// load stays a labeled placeholder of the size the document gave it.
func TestImagesLoadIntoTheDocument(t *testing.T) {
	const badge = "https://img.shields.io/badge/license-MIT-3fb950"
	a := newApp()
	a.preset = int(mdeditor.Notion)
	doc := a.docs[mdeditor.Notion]
	a.images.fetch = func(_, url string) ([]byte, error) {
		if url != badge {
			return nil, errors.New("not found")
		}
		return []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="80" height="20"><rect width="80" height="20" fill="#3fb950"/></svg>`), nil
	}
	tt := ui.NewTester(a.view, 1000, 620)
	attachment := func(url string) *richtext.Attachment {
		text := doc.Text()
		for _, run := range text.Runs(0, text.Len()) {
			if at := run.Attributes.Attachment; at != nil && at.URL == url {
				return at
			}
		}
		return nil
	}
	wait.Until(t, "the badge's picture", func() bool {
		tt.Frame()
		at := attachment(badge)
		return at != nil && at.Image != nil && at.Draw == nil
	})
	if at := attachment("docs/icon.png"); at == nil || at.Image != nil || at.Draw == nil || at.Width != 96 || at.Height != 0 {
		t.Fatalf("an image that failed to load keeps its labeled placeholder: %+v", at)
	}
	// The placeholder gives the document no size of its own.
	if got := doc.Markdown(); !strings.Contains(got, `<img src="docs/icon.png" alt="lazygitGo icon" width="96">`) {
		t.Fatalf("the sizes of the document's pictures changed: %s", got)
	}
}

// The editor follows the language the app shows, and back, without a restart.
func TestEditorFollowsTheAppsLanguage(t *testing.T) {
	a := newApp()
	a.preset = int(mdeditor.Simple)
	tt := ui.NewTester(a.view, 1000, 620)
	tt.Frame()
	if _, ok := tt.Find("Undo"); !ok {
		t.Fatalf("English is not the default: %q", tt.Texts())
	}
	tt.SetLocale("zh-Hans")
	tt.Frame()
	if _, ok := tt.Find("撤销"); !ok {
		t.Fatalf("the toolbar is not in Chinese: %q", tt.Texts())
	}
	if _, ok := tt.Find("Undo"); ok {
		t.Fatal("English is left in a Chinese editor")
	}
	tt.SetLocale("en")
	tt.Frame()
	if _, ok := tt.Find("Undo"); !ok {
		t.Fatal("the editor did not return to English")
	}
}

// The editor's own Source button shows the Markdown in its place, with the
// example's side-by-side comparison off, and Editor returns.
func TestEditorSourceButtonShowsTheMarkdown(t *testing.T) {
	a := newApp()
	a.preset = int(mdeditor.Notion)
	tt := ui.NewTester(a.view, 1000, 620)
	tt.Frame()
	if err := tt.Click("Source"); err != nil {
		t.Fatal(err)
	}
	wait.Until(t, "the source", func() bool {
		tt.Frame()
		_, ok := tt.Find("Raw Markdown")
		return ok
	})
	if _, ok := tt.Find("Raw Markdown"); !ok {
		t.Fatalf("no source after the button: %q", tt.Texts())
	}
	if err := tt.Click("Editor"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("Markdown document"); !ok {
		t.Fatalf("the editor did not return: %q", tt.Texts())
	}
}
