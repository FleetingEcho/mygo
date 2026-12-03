package main

import (
	"context"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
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
	if err := tt.Click("Source"); err != nil {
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
	if err := tt.Click("Source"); err != nil {
		t.Fatal(err)
	}
	if got := binding.Buffer().String(); !strings.Contains(got, "edited before opening Source") {
		t.Fatalf("opening Source missed an earlier visual edit: %q", got)
	}
}

func TestSplitViewSynchronizesBothDirections(t *testing.T) {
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
		t.Fatalf("raw input did not update the visual document: %q", got)
	}
	start := strings.Index(doc.Text().String(), "start")
	if start < 0 {
		t.Fatal("formatting target missing")
	}
	if err := tt.Click("Markdown document"); err != nil {
		t.Fatal(err)
	}
	doc.SetSelection(start, start+len("start"))
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyI)
	if got := binding.Buffer().String(); !strings.Contains(got, "***start***") {
		t.Fatalf("visual formatting did not update raw Markdown: %q", got)
	}
	// Returning to raw input must retain the document and caret context.
	if err := tt.Click("Raw Markdown"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyEnd)
	tt.Type("!")
	if got := doc.Text().String(); !strings.HasSuffix(got, "Typed in source!") {
		t.Fatalf("continued raw input landed incorrectly: %q", got)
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
	if !strings.Contains(text.String(), "[sample] This note is editable text.") {
		t.Error("footnote did not import as an editable note")
	}
	for _, sample := range []string{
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

func TestDemoAgent(t *testing.T) {
	out := make(chan mdeditor.Proposal, 4)
	err := demoAgent{}.Edit(context.Background(), mdeditor.Request{
		Instruction: "polish",
		Scope:       []string{"one"},
		Paragraphs:  []mdeditor.ParagraphRequest{{ID: "one", Markdown: "Fix teh typo"}},
	}, out)
	if err != nil {
		t.Fatal(err)
	}
	close(out)
	var proposals []mdeditor.Proposal
	for proposal := range out {
		proposals = append(proposals, proposal)
	}
	if len(proposals) != 2 || proposals[0].NewMarkdown != "Fix the typo" || !proposals[1].Done {
		t.Fatalf("proposals = %#v", proposals)
	}
}
