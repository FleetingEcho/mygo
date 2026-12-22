package mdeditor

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

const (
	codeCopyWidth = 22
	// codeControlInset is how far the controls in a code block's top corner
	// are from its right edge.
	codeControlInset = 6
	// codeCopiedFor is how long the button says the code was copied.
	codeCopiedFor = 1500 * time.Millisecond
)

// codeCopy is the button that copies the code block starting at the rune
// start, top DIPs from the top of the text.
type codeCopy struct {
	shown bool
	top   float32
	start int
}

// codeBlockTop returns where the controls of the code block of boxes[i] go: in
// its top corner, or at the top of the view once that has scrolled away.
func codeBlockTop(text richtext.Text, boxes []richtext.ParagraphBox, i int) float32 {
	st := text.ParagraphStyleAt(boxes[i].Start)
	for i > 0 && sameCodeBlock(st, text.ParagraphStyleAt(boxes[i-1].Start)) {
		i--
	}
	// A block's background starts a little above its first line.
	return max(0, boxes[i].Top-5)
}

// codeCopyAt returns the button of the code block of the paragraph boxes[i].
func codeCopyAt(text richtext.Text, boxes []richtext.ParagraphBox, i int) codeCopy {
	st := text.ParagraphStyleAt(boxes[i].Start)
	if !st.CodeBlock || st.Verbatim != richtext.NoVerbatim {
		return codeCopy{}
	}
	first, _ := codeBlockRange(text, boxes[i].Start, st)
	return codeCopy{shown: true, top: codeBlockTop(text, boxes, i), start: first}
}

// codeText returns the code of the block starting at the rune start, without
// the fences of its Markdown.
func codeText(text richtext.Text, start int) string {
	_, last := codeBlockRange(text, start, text.ParagraphStyleAt(start))
	_, end := text.ParagraphRange(last)
	return text.Slice(start, end).String()
}

// buildCodeCopy puts a copy button on the code block under the pointer and on
// the one the caret is in, which the keyboard and touch reach. It returns what
// follows the pointer over host, with its height in it.
func buildCodeCopy(doc *Document, state *editorState, host ui.Element) func(y float32) {
	g := &state.geometry
	// pointer is the height of the pointer in the text, less than zero when
	// it is elsewhere.
	pointer := ui.NewSignal(float32(-1)).OwnedWrite()
	host.OnHover(func(in bool) {
		if !in {
			pointer.Set(-1)
		}
	})
	hovered := ui.NewMemo(func() codeCopy {
		g.follow()
		state.follow()
		y, boxes, text := pointer.Get(), g.boxes.Get(), doc.Text()
		for i, box := range boxes {
			if y >= 0 && y >= box.Top-5 && y <= box.Top+box.Height+5 {
				if at := codeCopyAt(text, boxes, i); at.shown && !state.showsDiagram(box.Index) {
					return at
				}
			}
		}
		return codeCopy{}
	})
	focused := ui.NewMemo(func() codeCopy {
		g.follow()
		state.follow()
		_, caret := doc.Selection()
		boxes, text := g.boxes.Get(), doc.Text()
		start, _ := text.ParagraphRange(caret)
		for i, box := range boxes {
			if box.Start != start {
				continue
			}
			// The pointer's button is enough for a block with both.
			if at := codeCopyAt(text, boxes, i); !state.showsDiagram(box.Index) && (at.start != hovered.Get().start || !hovered.Get().shown) {
				return at
			}
		}
		return codeCopy{}
	})

	// copied is the start of the block just copied.
	copied := ui.NewSignal(-1).OwnedWrite()
	var reset func()
	stop := func() {
		if reset != nil {
			reset()
			reset = nil
		}
	}
	ui.OnCleanup(stop)
	button := func(at *ui.Memo[codeCopy]) {
		ui.Show(func() bool { return at.Get().shown }, func() {
			done := ui.NewMemo(func() bool { return copied.Get() == at.Get().start })
			label := func() string {
				if done.Get() {
					return state.m().CodeCopied
				}
				return state.m().CopyCode
			}
			b := ui.ButtonBase().KeepFocus().Label(label).Tooltip(label).
				Style(style.Position(style.Absolute), style.Right(codeControlInset), style.Top(func() float32 { return at.Get().top }),
					style.Width(codeCopyWidth), style.Height(18), style.Radius(4), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
					// Over a long first line, the icon still reads.
					style.Background(style.Palette.Surface),
					style.Hover(style.Background(style.Palette.SurfaceHover))).
				OnClick(func() {
					start := at.Peek().start
					state.c.WriteClipboard(codeText(ui.Untrack(doc.Text), start))
					stop()
					copied.Set(start)
					reset = state.c.After(codeCopiedFor, func() { copied.Set(-1) })
				})
			b.Children(func() {
				icon := func() {
					shown := toolbarIcons().copy
					if done.Get() {
						shown = toolbarIcons().check
					}
					ui.Icon(shown).Style(style.Width(13), style.Height(13))
				}
				ui.Dynamic(icon)
			})
		})
	}
	button(hovered)
	button(focused)

	// Each diagram whose source shows has the button that renders it.
	type renders struct {
		n  int
		at [8]codeCopy
	}
	open := ui.NewMemo(func() renders {
		g.follow()
		state.follow()
		var out renders
		boxes, _ := g.boxes.Get(), doc.Text()
		s := state.indexStands()
		for i, box := range boxes {
			group := s.groups[box.Index]
			if group != nil && group.kind == standDiagram && group.first == box.Index && hasFold(s.opened, box.Index) && out.n < len(out.at) {
				out.at[out.n] = codeCopy{shown: true, top: codeBlockTop(doc.Text(), boxes, i), start: box.Index}
				out.n++
			}
		}
		return out
	})
	for i := range len(renders{}.at) {
		ui.Show(func() bool { return i < open.Get().n }, func() {
			diagramButton(state.m().RenderDiagram, func() { state.renderDiagram(open.Peek().at[i].start) }).
				// Left of the language's control, shown with the caret in the block.
				Style(style.Position(style.Absolute), style.Right(codeControlInset+codeCopyWidth+76),
					style.Top(func() float32 { return open.Get().at[i].top }))
		})
	}
	return pointer.Set
}
