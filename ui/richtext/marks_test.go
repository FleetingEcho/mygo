package richtext

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestRuneAtFindsTheRuneUnderThePointer(t *testing.T) {
	doc := NewDocument(ParseMarkdown("A 👩‍🚀 [link](https://a.b) wïth e\u0301 end\n\n| one | two |\n| --- | --- |\n| three | four |"))
	tt := ui.NewTester(func() { EditorBase(doc) }, 400, 300)
	defer tt.Close()
	tt.Frame()
	runes := []rune(doc.Text().String())
	for i, r := range runes {
		if r == '\n' || r == '\t' {
			continue
		}
		rects, ok := doc.RangeRects(i, i+1)
		if !ok || rects[0].W < 2 {
			continue // part of a character drawn with the rune before
		}
		c := rects[0]
		at, ok := doc.RuneAt(ui.Point{X: c.X + c.W/2, Y: c.Y + c.H/2})
		if !ok {
			t.Errorf("no rune at %d %q", i, r)
			continue
		}
		if again, _ := doc.RangeRects(at, at+1); at != i && (len(again) == 0 || again[0] != c) {
			t.Errorf("the rune at %d %q is %d", i, r, at)
		}
	}
	if at, ok := doc.RuneAt(ui.Point{X: 390, Y: 8}); ok {
		t.Errorf("rune %d beside the text", at)
	}
	if _, ok := NewDocument(Text{}).RuneAt(ui.Point{}); ok {
		t.Error("a rune without an editor")
	}
	i := 0
	for runes[i] != 'l' {
		i++
	}
	if a, z := doc.Text().LinkRange(i + 1); string(runes[a:z]) != "link" {
		t.Errorf("the link is %q", string(runes[a:z]))
	}
}

func TestMarksPaintWithoutLayingOut(t *testing.T) {
	doc := NewDocument(NewText("first line\nsecond line"))
	version := ui.NewSignal(0)
	var marked []Mark
	var asked [][2]int
	var ed *editor
	madeEditor = func(e *editor) { ed = e }
	defer func() { madeEditor = nil }()
	red := style.RGB(255, 0, 0)
	tt := ui.NewTester(func() {
		EditorBase(doc, EditorOptions{MarksVersion: version.Get, Marks: func(start, end int) []Mark {
			asked = append(asked, [2]int{start, end})
			if start == 11 {
				return marked
			}
			return nil
		}})
	}, 400, 200)
	defer tt.Close()
	tt.Frame()
	count := func() (n int, box ui.Rect) {
		img := tt.Image()
		b := img.Bounds()
		x0, y0, x1, y1 := b.Max.X, b.Max.Y, 0, 0
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				if c := img.RGBAAt(x, y); c.R > 200 && c.G < 120 && c.B < 120 {
					n++
					x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
				}
			}
		}
		return n, ui.Rect{X: float32(x0), Y: float32(y0), W: float32(x1 - x0), H: float32(y1 - y0)}
	}
	if n, _ := count(); n != 0 {
		t.Fatalf("%d red pixels before", n)
	}
	laid := ed.stats.laid
	marked = []Mark{{Start: 0, End: 6, Color: red}, {Start: 9, End: 90, Color: style.Transparent}}
	version.Set(1)
	tt.Frame()
	n, box := count()
	rects, _ := doc.RangeRects(11, 17)
	b := ed.el.Bounds()
	word := ui.Rect{X: rects[0].X + b.X, Y: rects[0].Y + b.Y, W: rects[0].W, H: rects[0].H}
	if n == 0 || box.X < word.X-2 || box.X+box.W > word.X+word.W+2 || box.Y < word.Y || box.Y+box.H > word.Y+word.H+2 {
		t.Errorf("%d red pixels at %v, the word is at %v", n, box, word)
	}
	if ed.stats.laid != laid {
		t.Errorf("marking laid out %d paragraphs", ed.stats.laid-laid)
	}
	for _, a := range asked {
		if a != [2]int{0, 10} && a != [2]int{11, 22} {
			t.Errorf("asked for %v", a)
		}
	}
}

func TestMenuItemsComeFirst(t *testing.T) {
	doc := NewDocument(NewText("words"))
	caret := -1
	tt := ui.NewTester(func() {
		EditorBase(doc, EditorOptions{MenuItems: func(m *ui.Menu) {
			_, caret = doc.Selection()
			m.Item("Ours")
			m.Separator()
		}})
	}, 400, 200)
	defer tt.Close()
	tt.Frame()
	rects, _ := doc.RangeRects(3, 4)
	tt.RightClickAt(ui.Point{X: rects[0].X + 1, Y: rects[0].Y + rects[0].H/2})
	if m := tt.Menu(); len(m) < 3 || m[0] != "Ours" {
		t.Errorf("the menu is %q", m)
	}
	if caret != 3 {
		t.Errorf("the caret was at %d as the items were asked for", caret)
	}
}
