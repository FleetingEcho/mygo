package mdeditor

import (
	"testing"
	"time"

	"github.com/egoist/mygo/legacy/ui"
	"github.com/egoist/mygo/legacy/ui/richtext"
)

func TestTableMenuFreezesBlockHandles(t *testing.T) {
	doc := NewDocument("| Header |\n| --- |\n| Value |\n\nAfter the table\n\nNext block")
	doc.SetSelection(0, 0)
	var editor ui.Rect
	tt := ui.NewTester(func(c *ui.Context) {
		editor = Editor(c, doc, Options{Preset: Notion}).Bounds()
	}, 900, 600)
	moveTo := func(index int) {
		for _, box := range doc.VisibleParagraphs() {
			if box.Index == index {
				tt.Move(editor.X+80, editor.Y+box.Top+box.Height/2)
				return
			}
		}
		t.Fatalf("paragraph %d is outside the viewport", index)
	}
	moveTo(0)
	before, ok := tt.Find("Block menu and drag")
	if !ok {
		t.Fatal("block controls are missing at the table")
	}
	if err := tt.Click("Table actions"); err != nil {
		t.Fatal(err)
	}
	moveTo(3)
	tt.Advance(200 * time.Millisecond)
	if got, ok := tt.Find("Block menu and drag"); !ok || got != before {
		t.Fatalf("open table menu let the grip move from %+v to %+v", before, got)
	}
	tt.CloseMenu()
	moveTo(2)
	tt.Advance(200 * time.Millisecond)
	if got, ok := tt.Find("Block menu and drag"); !ok || got.Y <= before.Y {
		t.Fatalf("after closing the menu the grip stayed at %+v", got)
	}
}

func TestBlockHandlesShareSizeAndFirstLinePosition(t *testing.T) {
	doc := NewDocument("First line\n\nSecond line")
	var boxes []richtext.ParagraphBox
	var editorBox ui.Rect
	var lineHeight float32
	tt := ui.NewTester(func(c *ui.Context) {
		editorBox = Editor(c, doc, Options{Preset: Notion}).Element.Bounds()
		boxes = doc.VisibleParagraphs()
		for _, box := range boxes {
			if box.Index == 0 {
				lineHeight = blockLineHeight(doc.Text().ParagraphStyleAt(box.Start), c.Theme().FontSize+1, 1.5)
				break
			}
		}
	}, 900, 600)
	for _, box := range boxes {
		if box.Index == 0 {
			tt.Move(editorBox.X+80, editorBox.Y+box.Top+box.Height/2)
			break
		}
	}
	tt.Advance(150 * time.Millisecond)
	plus, plusOK := tt.Find("Insert block below")
	grip, gripOK := tt.Find("Block menu and drag")
	if !plusOK || !gripOK {
		t.Fatalf("handles missing: plus %v, grip %v", plusOK, gripOK)
	}
	if plus.W != 24 || plus.H != 24 || grip.W != 24 || grip.H != 24 {
		t.Fatalf("handle sizes = %+v and %+v, want 24x24", plus, grip)
	}
	if plus.Y != grip.Y {
		t.Fatalf("handle tops differ: plus %v, grip %v", plus.Y, grip.Y)
	}
	if plusX, gripEnd := plus.X, grip.X+grip.W; plusX >= gripEnd || gripEnd >= editorBox.X {
		t.Fatalf("handles are not wholly in the left gutter: plus %v, grip end %v, editor %v", plusX, gripEnd, editorBox.X)
	}
	for _, box := range boxes {
		if box.Index == 0 {
			wantY := editorBox.Y + box.Top + (lineHeight-24)/2
			if plus.Y != wantY {
				t.Fatalf("handle center = %v, want %v", plus.Y, wantY)
			}
		}
	}
}

func TestBlockHandlesSlideTogetherBetweenLines(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		name := "animated"
		if reduced {
			name = "reduced motion"
		}
		t.Run(name, func(t *testing.T) {
			doc := NewDocument("First line\n\nSecond line")
			doc.SetSelection(0, 0)
			var editor ui.Rect
			tt := ui.NewTesterWith(func(c *ui.Context) {
				editor = Editor(c, doc, Options{Preset: Notion}).Bounds()
			}, 900, 600, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: reduced}})
			first, ok := tt.Find("Insert block below")
			if !ok {
				t.Fatal("block controls did not show")
			}
			boxes := doc.VisibleParagraphs()
			distance := boxes[1].Top - boxes[0].Top
			tt.Move(editor.X+80, editor.Y+boxes[1].Top+boxes[1].Height/2)
			tt.Advance(50 * time.Millisecond)
			plus, plusOK := tt.Find("Insert block below")
			grip, gripOK := tt.Find("Block menu and drag")
			if !plusOK || !gripOK || plus.Y != grip.Y {
				t.Fatalf("controls did not move together: plus %+v, grip %+v", plus, grip)
			}
			if reduced && plus.Y != first.Y+distance {
				t.Fatalf("reduced motion left the controls between lines at %v", plus.Y)
			}
			if !reduced && (plus.Y <= first.Y || plus.Y >= first.Y+distance) {
				t.Fatalf("controls did not animate between lines: %v -> %v (want a stop before %v)", first.Y, plus.Y, first.Y+distance)
			}
			tt.Advance(120 * time.Millisecond)
			if final, _ := tt.Find("Insert block below"); final.Y != first.Y+distance {
				t.Fatalf("controls stopped at %v, want %v", final.Y, first.Y+distance)
			}
		})
	}
}

func TestOpenBlockMenuStaysOnOriginalBlock(t *testing.T) {
	doc := NewDocument("First\n\nSecond\n\nThird")
	var boxes []richtext.ParagraphBox
	var editorBox ui.Rect
	var view View
	tt := ui.NewTester(func(c *ui.Context) {
		view = Editor(c, doc, Options{Preset: Notion})
		editorBox = view.Element.Bounds()
		boxes = doc.VisibleParagraphs()
	}, 900, 600)
	moveTo := func(index int) {
		for _, box := range boxes {
			if box.Index == index {
				tt.Move(editorBox.X+80, editorBox.Y+box.Top+box.Height/2)
				tt.Frame()
				return
			}
		}
		t.Fatalf("no box for paragraph %d", index)
	}
	moveTo(0)
	if err := tt.Click("Block menu and drag"); err != nil {
		t.Fatal(err)
	}
	if !view.state.blockMenuOpen || !view.state.menuBlockSet || view.state.menuBlock.Index != 0 {
		t.Fatalf("menu ownership = open %v, block %+v", view.state.blockMenuOpen, view.state.menuBlock)
	}
	moveTo(2)
	if !view.state.blockMenuOpen || view.state.menuBlock.Index != 0 {
		t.Fatalf("menu retargeted on hover: open %v, block %+v", view.state.blockMenuOpen, view.state.menuBlock)
	}
	if err := tt.ChooseMenuItem("Turn Into", "Heading 1"); err != nil {
		t.Fatal(err)
	}
	if first, third := doc.Text().ParagraphStyleAt(0).Heading, doc.Text().ParagraphStyleAt(15).Heading; first != 1 || third != 0 {
		t.Fatalf("menu applied to wrong blocks: first %d, third %d", first, third)
	}
}
