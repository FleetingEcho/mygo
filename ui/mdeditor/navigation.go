package mdeditor

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

type jumpPosition struct {
	anchor, caret int
	viewport      ui.TextScrollViewport
}

func (state *editorState) position() jumpPosition {
	a, c := state.doc.Selection()
	v, _ := state.doc.ScrollViewport()
	return jumpPosition{a, c, v}
}

func (state *editorState) rememberJump() {
	state.back = append(state.back, state.position())
	if len(state.back) > 64 {
		state.back = state.back[1:]
	}
	state.forward = nil
	state.invalidate()
}

func (state *editorState) jumpTo(paragraph int) {
	state.rememberJump()
	goToParagraph(state.doc, paragraph)
}

func (state *editorState) navigate(forward bool) bool {
	from, to := &state.back, &state.forward
	if forward {
		from, to = to, from
	}
	if len(*from) == 0 {
		return false
	}
	*to = append(*to, state.position())
	n := len(*from) - 1
	dst := (*from)[n]
	*from = (*from)[:n]
	state.doc.SetSelection(dst.anchor, dst.caret)
	if dst.viewport.Ready {
		state.doc.SetScrollAnchor(dst.viewport.Anchor)
	}
	state.invalidate()
	state.focusText()
	return true
}

func buildHeadingSearch(state *editorState) {
	ui.Dialog(state.jumpOpen, func(panel ui.Element) {
		m := state.m()
		query := ui.NewSignal("")
		results := ui.NewMemoFunc(func() []richtext.Heading {
			state.doc.Version()
			q := strings.ToLower(strings.TrimSpace(query.Get()))
			var out []richtext.Heading
			for _, h := range state.objects.headings.Update(state.doc.Rich()) {
				if strings.Contains(strings.ToLower(contentsTitle(h, m)), q) {
					out = append(out, h)
				}
			}
			return out
		}, slices.Equal[[]richtext.Heading])
		choose := func(h richtext.Heading) {
			state.jumpOpen.Set(false)
			state.jumpTo(h.Paragraph)
			state.focusText()
		}
		ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Text(m.GoToHeading).Style(style.Grow(1), style.FontWeight(style.Bold), style.FontSize(18))
			iconButton(toolbarIcons().close, m.Cancel).OnClick(func() { state.jumpOpen.Set(false) })
		})
		ui.TextInput(query).Placeholder(m.SearchHeadings).OnSubmit(func() {
			if items := results.Peek(); len(items) != 0 {
				choose(items[0])
			}
		}).Label(m.SearchHeadings).AutoFocus()
		ui.ScrollView().Style(style.Width(390), style.Height(280), style.Shrink(1), style.Align(style.Stretch)).Children(func() {
			ui.Dynamic(func() {
				items := results.Get()
				if len(items) == 0 {
					ui.Text(m.NoMatchingHeadings)
					return
				}
				for _, h := range items {
					ui.ButtonBase().Label(contentsTitle(h, m)).Style(style.Padding(7, 10), style.PaddingLeft(10+float32(max(h.Level-1, 0))*14),
						style.Direction(style.Horizontal), style.Justify(style.Start), style.Align(style.Center), style.Radius(6), style.Hover(style.Background(style.Palette.Accent.Alpha(0.12)))).OnClick(func() { choose(h) }).Children(func() {
						ui.Text(contentsTitle(h, m)).Style(style.SingleLine(true))
					})
				}
			})
		})
	})
}
