package mdeditor

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const foldButtonSize = 16

type foldButton struct {
	index  int
	top    float32
	folded bool
}

// buildFoldButtons puts a triangle left of each folded heading, and of the
// one under the pointer or with the caret, which folds its section.
func buildFoldButtons(doc *Document, state *editorState, host ui.Element) func(y float32) {
	g := &state.geometry
	pointer := ui.NewSignal(float32(-1)).OwnedWrite()
	host.OnHover(func(in bool) {
		if !in {
			pointer.Set(-1)
		}
	})
	shown := ui.NewMemoFunc(func() []foldButton {
		g.follow()
		state.follow()
		y, boxes := pointer.Get(), g.boxes.Get()
		doc.Text()
		_, caret := doc.Selection()
		s := state.indexStands()
		var out []foldButton
		for _, box := range boxes {
			i := box.Index
			if _, heading := s.headings[i]; !heading || box.Height <= 0 || !s.foldable(i) {
				continue
			}
			folded := s.isFolded(i)
			if folded || y >= box.Top && y <= box.Top+box.Height || caret >= s.starts[i] && caret <= s.ends[i] {
				out = append(out, foldButton{i, box.Top + (box.Height-foldButtonSize)/2, folded})
			}
		}
		return out
	}, func(a, b []foldButton) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i] != b[i] {
				return false
			}
		}
		return true
	})
	ui.For(shown.Get, func(b foldButton) foldButton { return b }, func(b foldButton) {
		label := state.m().FoldSection
		if b.folded {
			label = state.m().UnfoldSection
		}
		button := ui.ButtonBase().KeepFocus().Label(label).Tooltip(label).
			Style(style.Position(style.Absolute), style.Left(-foldButtonSize+2), style.Top(b.top), style.Width(foldButtonSize), style.Height(foldButtonSize),
				style.Radius(3), style.Hover(style.Background(style.Palette.SurfaceHover))).
			OnClick(func() { state.toggleFold(b.index) })
		button.Draw(func(p *ui.Painter, r ui.Rect) {
			drawTriangle(p, r.X+r.W/2, r.Y+r.H/2, !b.folded, p.Theme().TextMuted)
		})
	})
	return pointer.Set
}
