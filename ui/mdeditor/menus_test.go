package mdeditor

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func TestDocumentMenuExportsAllMarkdown(t *testing.T) {
	doc := NewDocument("# Title\n\n**Bold** with a [link](https://example.com/)\n\n- [x] Done")
	selectionStart := len("Title\n")
	doc.SetSelection(selectionStart, selectionStart+4)
	want, before := doc.Markdown(), doc.Text()
	var downloaded string
	tt := ui.NewTester(func(c *ui.Context) {
		Editor(c, doc, Options{Preset: Notion, ReadOnly: true,
			DownloadMarkdown: func(markdown string) { downloaded = markdown },
		})
	}, 520, 450)
	choose := func(label string) {
		t.Helper()
		if err := tt.Click("More document actions"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(label); err != nil {
			t.Fatal(err)
		}
	}
	choose("Copy Markdown")
	if got := tt.Clipboard(); got != want {
		t.Fatalf("clipboard got %q, want %q", got, want)
	}
	choose("Download Markdown")
	if downloaded != want {
		t.Fatalf("download callback got %q, want %q", downloaded, want)
	}
	if a, z := doc.Selection(); a != selectionStart || z != selectionStart+4 || !doc.Text().Same(before) || doc.CanUndo() {
		t.Fatal("export changed the document or selection")
	}
}

func TestBlockNestedColorAndTurnIntoMenus(t *testing.T) {
	doc := NewRichDocument(richtextDocumentWithAttrs("Body"))
	tt := ui.NewTester(func(c *ui.Context) {
		Editor(c, doc, Options{Preset: Notion})
	}, 900, 600)
	if err := tt.Click("Block menu and drag"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Color", "Yellow background"); err != nil {
		t.Fatal(err)
	}
	if got := doc.Text().AttributesAt(1).Background; got.A == 0 {
		t.Fatal("Color submenu did not apply a background")
	}
	if err := tt.Click("Block menu and drag"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Turn Into", "Heading 1"); err != nil {
		t.Fatal(err)
	}
	if got := doc.Text().ParagraphStyleAt(0).Heading; got != 1 {
		t.Fatalf("Turn Into made heading %d", got)
	}
	if err := tt.Click("Block menu and drag"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Reset formatting"); err != nil {
		t.Fatal(err)
	}
	if got := doc.Text().AttributesAt(1); got.Background.A != 0 || got.Weight != 0 {
		t.Fatalf("Reset formatting left attributes: %+v", got)
	}
}

func TestBubbleColorPalette(t *testing.T) {
	doc := NewDocument("Color me")
	doc.SetSelection(0, 8)
	tt := ui.NewTester(func(c *ui.Context) {
		Editor(c, doc, Options{Bubble: true, Toolbar: &ToolbarOptions{}})
	}, 800, 500)
	if err := tt.Click("Text and highlight color"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Green background"); err != nil {
		t.Fatal(err)
	}
	if got := doc.Text().AttributesAt(1).Background; got.A == 0 || got.G == 0 {
		t.Fatalf("bubble background = %#v", got)
	}
}

func TestHighlightColorPreferenceAppliesToNewHighlights(t *testing.T) {
	doc := NewDocument("Color me\n\n<mark>Existing</mark>")
	before := doc.Text()
	existing := len("Color me\n")
	tt := ui.NewTester(func(c *ui.Context) { Editor(c, doc) }, 1400, 600)
	tt.ClickAt(500, 115)
	doc.SetSelection(0, 0)
	tt.Frame()
	if err := tt.Click("Highlight color"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Blue"); err != nil {
		t.Fatal(err)
	}
	blue := ui.RGBA(11, 107, 203, 0.24)
	if doc.HighlightColor() != blue || !doc.Text().Same(before) || doc.CanUndo() {
		t.Fatal("choosing a color did not update the default independently of the document text")
	}
	doc.SetSelection(0, len("Color me"))
	tt.Frame()
	if err := tt.Click("Highlight"); err != nil {
		t.Fatal(err)
	}
	if doc.Text().AttributesAt(0).Background != blue || doc.Text().AttributesAt(existing).Background != before.AttributesAt(existing).Background {
		t.Fatal("the toolbar used the wrong color or recolored an existing highlight")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyH)
	if doc.Text().AttributesAt(0).Background.A != 0 {
		t.Fatal("the keyboard shortcut did not remove the highlight")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyH)
	if doc.Text().AttributesAt(0).Background != blue {
		t.Fatal("the keyboard shortcut did not use the default color")
	}
	doc.SetMarkdown("")
	tt.Frame()
	tt.Type("==blue=")
	tt.Type("=")
	if doc.Text().String() != "blue" || doc.Text().AttributesAt(0).Background != blue {
		t.Fatal("the Markdown highlight shortcut did not use the default color")
	}
}

func TestHighlightColorRecolorsImmediately(t *testing.T) {
	doc := NewDocument("<mark>First **highlight**</mark> and <mark>Second highlight</mark>")
	before := doc.Text()
	tt := ui.NewTester(func(c *ui.Context) { Editor(c, doc) }, 1400, 600)
	choose := func(color string) {
		t.Helper()
		if err := tt.Click("Highlight color"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(color); err != nil {
			t.Fatal(err)
		}
	}
	doc.SetSelection(3, 3)
	tt.Frame()
	choose("Blue")
	blue := ui.RGBA(11, 107, 203, 0.24)
	second := len("First highlight and ")
	if text := doc.Text(); text.AttributesAt(0).Background != blue || text.AttributesAt(8).Background != blue || text.AttributesAt(8).Weight != 700 || text.AttributesAt(second).Background != before.AttributesAt(second).Background {
		t.Fatal("choosing Blue did not immediately recolor the highlight at the caret")
	}
	doc.Undo()
	if !doc.Text().Equal(before) {
		t.Fatal("one Undo did not restore the original highlight")
	}
	doc.SetSelection(second, doc.Text().Len())
	tt.Frame()
	choose("Green")
	if text := doc.Text(); text.AttributesAt(second).Background != ui.RGBA(15, 123, 15, 0.25) || text.AttributesAt(0).Background != before.AttributesAt(0).Background {
		t.Fatal("choosing Green did not immediately recolor the selection")
	}
}

func TestHighlightIsLegibleInDarkTheme(t *testing.T) {
	doc := NewDocument("<mark>MMMM</mark>")
	tt := ui.NewTesterWith(func(c *ui.Context) { Editor(c, doc) }, 900, 600, ui.TesterOptions{Dark: true})
	bounds, ok := tt.Find("Markdown document")
	if !ok {
		t.Fatal("editor is missing")
	}
	rects, ok := doc.RangeRects(0, doc.Text().Len())
	if !ok || len(rects) != 1 {
		t.Fatalf("highlight geometry = %+v", rects)
	}
	area := rects[0]
	shot := tt.Image()
	var yellow, dark bool
	for y := int(bounds.Y+area.Y) + 2; y < int(bounds.Y+area.Y+area.H)-2; y++ {
		for x := int(bounds.X+area.X) + 2; x < int(bounds.X+area.X+area.W)-2; x++ {
			r, g, b, _ := shot.At(x, y).RGBA()
			yellow = yellow || r>>8 == 254 && g>>8 == 231 && b>>8 == 117
			dark = dark || r>>8 < 16 && g>>8 < 16 && b>>8 < 16
		}
	}
	if !yellow || !dark {
		t.Fatalf("expected dark text on yellow, found yellow pixels %v and dark pixels %v, editor %+v, rect %+v", yellow, dark, bounds, area)
	}
	if doc.Text().AttributesAt(0).Color.A != 0 || doc.CanUndo() {
		t.Fatal("readability changed the document formatting")
	}
}

func TestBlockAskAIFocusesPrompt(t *testing.T) {
	doc := NewDocument("Body")
	agent := newScriptedAgent()
	var view View
	tt := ui.NewTester(func(c *ui.Context) {
		view = Editor(c, doc, Options{Preset: Notion, Agent: agent})
	}, 900, 600)
	if err := tt.Click("Block menu and drag"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Ask AI"); err != nil {
		t.Fatal(err)
	}
	if view.state.agentPrompt != "Improve this block" || view.AgentSession() == nil {
		t.Fatalf("Ask AI state = prompt %q, session %v", view.state.agentPrompt, view.AgentSession())
	}
	select {
	case call := <-agent.calls:
		t.Fatalf("Ask AI sent before the user confirmed: %#v", call.request)
	default:
	}
}

// richtextDocumentWithAttrs keeps test setup focused on menu behavior.
func richtextDocumentWithAttrs(text string) richtext.Text {
	return richtext.TextOf(richtext.Paragraph{Runs: []richtext.Run{
		{Text: text, Attributes: richtext.Attributes{Weight: 700}},
	}})
}
