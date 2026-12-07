package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

func TestTextAreaScrollViewport(t *testing.T) {
	b := NewTextBuffer(strings.Repeat("line\n", 200) + "end")
	var area *TextAreaElement
	var view Reader[TextScrollViewport]
	var seen []TextScrollViewport
	tt := NewTester(func() {
		area = TextAreaBuffer(b)
		view = area.TrackScrollViewport()
		area.Label("area").Style(style.Width(300), style.Height(100), style.Padding(0), style.BorderWidth(0))
		Watch(view.Get, func(v, _ TextScrollViewport) { seen = append(seen, v) })
	}, 400, 300)
	v := view.Peek()
	if !v.Ready || v.Anchor != (TextScrollAnchor{}) || v.ScrollVersion != 0 {
		t.Fatalf("at first: %+v", v)
	}
	ed := editOf(t, tt, "area")
	line := ed.paras[0].h
	r := ed.e.absRect(ed.id)
	at := Point{X: r.X + 5, Y: r.Y + 5}

	// The user scrolling leads.
	tt.Scroll(at, 0, 10*line+line/2)
	v = view.Peek()
	if v.Anchor.Start != 50 || v.Anchor.Fraction < 0.45 || v.Anchor.Fraction > 0.55 || v.ScrollVersion != 1 || v.CaretReveal || v.Anchor.AtEnd {
		t.Fatalf("scrolled ten lines and a half: %+v", v)
	}

	// An anchor the app gives does not count as a scroll.
	area.SetTextScrollAnchor(TextScrollAnchor{Start: 500, Fraction: 0.5})
	tt.Frame()
	v = view.Peek()
	if v.Anchor.Start != 500 || v.Anchor.Fraction < 0.45 || v.Anchor.Fraction > 0.55 || v.ScrollVersion != 1 {
		t.Fatalf("anchored: %+v", v)
	}
	if a, z := area.TextSelection(); a != b.Len() || z != b.Len() {
		t.Fatalf("anchoring moved the caret to %d, %d", a, z)
	}
	area.SetTextScrollAnchor(TextScrollAnchor{AtEnd: true})
	tt.Frame()
	if v = view.Peek(); !v.Anchor.AtEnd || v.ScrollVersion != 1 {
		t.Fatalf("at the end: %+v", v)
	}

	// The caret coming into view counts, and says so.
	area.Focus()
	area.SetTextSelection(0, 0)
	tt.Frame()
	v = view.Peek()
	if v.ScrollVersion != 2 || !v.CaretReveal || !v.CaretVisible || v.CaretFraction > 0.1 || v.Anchor.Start != 0 {
		t.Fatalf("revealed the caret: %+v", v)
	}

	b.Replace(b.Len(), b.Len(), "!")
	tt.Frame()
	if v = view.Peek(); v.TextVersion != b.Version() {
		t.Fatalf("the text's version %d, the buffer's %d", v.TextVersion, b.Version())
	}
	if len(seen) < 4 {
		t.Fatalf("watched %d changes", len(seen))
	}
}
