package mdeditor

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

type outlineItem struct {
	index, level int
	title        string
	top          float32
	current      bool
}

func visibleOutline(boxes []richtext.ParagraphBox, text richtext.Text, msg *Messages) []outlineItem {
	var items []outlineItem
	first := -1
	if len(boxes) > 0 {
		first = boxes[0].Index
	}
	for _, box := range boxes {
		style := text.ParagraphStyleAt(box.Start)
		if style.Heading == 0 {
			continue
		}
		title := blockTitle(text, box.Start)
		if title == "" {
			title = fmt.Sprintf(msg.Heading, style.Heading)
		}
		items = append(items, outlineItem{index: box.Index, level: style.Heading, title: title, top: box.Top, current: box.Index == first})
	}
	// The heading at or immediately above the viewport is current, including
	// when a long section begins above the first fully visible heading.
	for i := range items {
		items[i].current = false
	}
	for i := range items {
		if i+1 == len(items) || items[i+1].top > 0 {
			items[i].current = true
			break
		}
	}
	return items
}

// Outline builds a heading navigation list for the currently visible
// paragraphs. It reads no hidden paragraphs. Expanded document outlines can
// be app-owned and fed from a saved snapshot off the frame path.
func Outline(doc *Document) ui.Element {
	if doc == nil {
		panic("mdeditor: Outline requires a non-nil Document")
	}
	column := ui.Column().Role(ui.RoleNavigation).Label(englishMessages.TableOfContents).Style(style.Gap(4), style.Align(style.Stretch))
	column.Children(func() {
		items := ui.NewSignalFunc([]outlineItem(nil), slices.Equal[[]outlineItem]).OwnedWrite()
		ui.AfterFrame(func() { items.Set(visibleOutline(doc.VisibleParagraphs(), doc.Text(), &englishMessages)) })
		ui.Dynamic(func() { outlineItems(doc, items.Get(), true) })
	})
	return column
}

func outlineItems(doc *Document, items []outlineItem, titles bool) {
	for _, item := range items {
		label := "—"
		if titles {
			label = item.title
		}
		button := ui.Button(label).KeepFocus().Label(item.title).Style(style.Padding(2, 5+float32(item.level-1)*4)).Role(ui.RoleLink).
			OnClick(func() { doc.GlideToParagraph(item.index, style.Start) })
		if item.current {
			button.Style(style.Background(style.Palette.Accent.Alpha(0.14)), style.FontWeight(style.Bold))
		}
	}
}

// outlineMost is the height of the rail with many headings.
const outlineMost = 210

func buildOutlineRail(doc *Document, state *editorState) {
	g := &state.geometry
	pinned := state.outlinePinned
	headings := ui.NewMemoFunc(func() []richtext.Heading {
		doc.Rich().Version()
		return slices.Clone(state.outlineHeadings.Update(doc.Rich()))
	}, slices.Equal[[]richtext.Heading])
	current := ui.NewMemo(func() int {
		boxes := g.boxes.Get()
		h := headings.Get()
		if len(h) == 0 {
			return 0
		}
		return currentHeading(h, boxes, ui.Untrack(doc.Text).ParagraphCount(), g.view.Get().Height)
	})
	state.outlineCurrent = current
	height := func() float32 {
		if h := g.view.Get().Height; h > 0 {
			return h
		}
		return outlineMost
	}
	wheel := func() outlineWheel {
		return newOutlineWheel(len(headings.Get()), max(14, min(height()-8, outlineMost)))
	}
	listHeight := func() float32 {
		return min(float32(len(headings.Get()))*outlineRowHeight, max(outlineRowHeight, min(height()-16, 336)))
	}
	expanded := ui.NewMemo(pinned.Get)
	ui.Show(func() bool { return len(headings.Get()) > 0 }, func() {
		bar := (ui.ScrollbarStyle{}).Resolve(ui.Untrack(state.c.Theme)).TrackWidth
		// A column down the right edge, which the pointer goes through, holds
		// the rail at its middle.
		ui.Column().PassThrough(true).Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Right(bar+4),
			style.Justify(style.Center), style.Align(style.End), style.ZIndex(2)).Children(func() {
			rail := ui.Row().Style(style.Align(style.Center), style.Gap(outlinePanelGap))
			// Where the pointer is from the middle of the rail, while over it.
			over := ui.NewSignal(false).OwnedWrite()
			from := ui.NewSignal(float32(0)).OwnedWrite()
			rail.OnShortcut(0, ui.KeyEscape, func() {
				pinned.Set(false)
				over.Set(false)
				state.focusText()
			})
			rail.Children(func() {
				// A tap or a key opens all the titles beside the rail, which
				// stays in sight: the wheel over it scrolls the document, and
				// the titles follow.
				ui.Show(expanded, func() { buildOutlinePanel(doc, state, headings, current, listHeight) })
				// The drum turns to the current heading.
				turn := ui.Spring(func() float32 { return float32(current.Get()) })
				// The tick under the pointer, which changes as the drum turns
				// under a pointer that rests.
				pointed := ui.NewMemo(func() int {
					if !over.Get() || !state.c.Preferences().Hover() {
						return -1
					}
					return wheel().at(len(headings.Get()), turn.Get(), from.Get())
				})
				var trigger ui.Element
				trigger = ui.ButtonBase().KeepFocus().Label(state.m().TableOfContents).Expanded(expanded.Get).
					Style(style.Width(28), style.Height(func() float32 { return wheel().height }), style.NoShrink(true)).
					OnScroll(documentScroll(doc))
				// A pointer that hovers is told the heading of the tick under
				// it, and its click goes there.
				trigger.OnPointerMove(func(_, y float32) {
					from.Set(y - ui.Untrack(wheel).height/2)
					over.Set(true)
				})
				trigger.OnHover(func(in bool) {
					if !in {
						over.Set(false)
					}
				})
				trigger.OnClick(func() {
					if h, i := headings.Peek(), pointed.Peek(); i >= 0 && i < len(h) {
						state.rememberJump()
						doc.GlideToParagraph(h[i].Paragraph, style.Start)
						pinned.Set(false)
					} else {
						pinned.Set(!pinned.Peek())
					}
				})
				trigger.Draw(func(p *ui.Painter, r ui.Rect) {
					h := headings.Peek()
					drawOutlineWheel(p, r, ui.Untrack(wheel), h, turn.Peek(), pointed.Peek(), p.Theme().Text)
				})
				ui.Effect(func() {
					turn.Get()
					headings.Get()
					pointed.Get()
					trigger.Repaint()
				})
				ui.Show(func() bool {
					i := pointed.Get()
					return !expanded.Get() && i >= 0 && i < len(headings.Get())
				}, func() {
					buildOutlineTip(doc, state, headings, pointed, func() float32 {
						w := wheel()
						y, _ := w.tick(pointed.Get(), turn.Get())
						return w.height/2 + y
					})
				})
			})
		})
	})
}

func currentHeading(headings []richtext.Heading, boxes []richtext.ParagraphBox, paragraphs int, height float32) int {
	if len(boxes) > 0 {
		first, last := boxes[0], boxes[len(boxes)-1]
		// A short final section may reach the viewport before its heading can
		// scroll to the top. Mark it once the end of the document is in view.
		if (first.Index > 0 || first.Top < 0) && last.Index == paragraphs-1 && last.Top+last.Height <= height {
			return len(headings) - 1
		}
	}
	paragraph := 0
	for i, box := range boxes {
		if i > 0 && box.Top > 0 {
			break
		}
		paragraph = box.Index
	}
	return max(0, sort.Search(len(headings), func(i int) bool { return headings[i].Paragraph > paragraph })-1)
}

// outlineWheel is the rail seen as a drum turning about a level axis, a tick
// for each heading around it and the current one facing the reader: ticks
// grow closer, shorter and fainter toward the top and the bottom, where the
// drum turns away.
type outlineWheel struct {
	radius float32
	angle  float32 // between two ticks, in radians
	height float32 // of the rail, enough for every tick the drum can show
}

const (
	outlineSpacing = 12 // between the ticks facing the reader
	outlineTurn    = 8  // the most headings a jump rolls past
)

func newOutlineWheel(headings int, most float32) outlineWheel {
	w := outlineWheel{radius: most / 2}
	w.angle = outlineSpacing / w.radius
	// With the first heading facing the reader, the last is the furthest
	// below it, and the other way around.
	reach := min(float64(headings-1)*float64(w.angle), math.Pi/2)
	w.height = max(14, min(most, 2*w.radius*float32(math.Sin(reach))+14))
	return w
}

// visible returns the range of the headings on the side of the drum facing the
// reader when it is turned to turn.
func (w outlineWheel) visible(headings int, turn float32) (from, to int) {
	side := float32(math.Pi/2) / w.angle
	from = max(0, int(math.Floor(float64(turn-side)))+1)
	to = min(headings, int(math.Ceil(float64(turn+side))))
	return from, to
}

// tick returns where the tick of heading i is from the middle of the drum
// turned to turn, and how directly it faces the reader, from 1 to 0.
func (w outlineWheel) tick(i int, turn float32) (y, facing float32) {
	sin, cos := math.Sincos(float64((float32(i) - turn) * w.angle))
	return w.radius * float32(sin), max(0, float32(cos))
}

// at returns the heading whose tick is nearest y, from the middle of the drum
// turned to turn.
func (w outlineWheel) at(headings int, turn, y float32) int {
	nearest, best := -1, float32(math.MaxFloat32)
	from, to := w.visible(headings, turn)
	for i := from; i < to; i++ {
		at, _ := w.tick(i, turn)
		if far := max(at-y, y-at); far < best {
			nearest, best = i, far
		}
	}
	return nearest
}

func drawOutlineWheel(p *ui.Painter, r ui.Rect, w outlineWheel, headings []richtext.Heading, turn float32, pointed int, ink style.Color) {
	right, middle := r.X+r.W-6, r.Y+r.H/2
	from, to := w.visible(len(headings), turn)
	for i := from; i < to; i++ {
		y, facing := w.tick(i, turn)
		// The heading facing the reader is lit; one giving way to the next
		// shares the light while the drum turns.
		lit := max(0, 1-float32(math.Abs(float64(float32(i)-turn))))
		width := float32(16-2*min(headings[i].Level-1, 3)) * (0.25 + 0.75*facing*facing)
		width += (18 - width) * lit
		thick := 0.9 + 0.6*facing + 0.7*lit
		alpha := 0.06 + 0.3*facing*facing
		alpha += (1 - alpha) * lit
		if i == pointed { // where a click goes
			width, thick, alpha = max(width, 16), max(thick, 2), max(alpha, 0.7)
		}
		p.Fill(ui.Rect{X: right - width, Y: middle + y - thick/2, W: width, H: thick}, ink.Alpha(alpha), thick/2)
	}
}

const (
	outlineRowHeight  = 24
	outlinePanelWidth = 242
	outlinePanelGap   = 8 // between the titles and the rail
)

// outlineTipRoom is the height a tick's card is centered in: more than the
// tallest card, a title over three lines.
const outlineTipRoom = 140

// outlinePreviewRunes is about as much of a section as three lines of its
// card can show.
const outlinePreviewRunes = 200

// sectionPreview is the start of the text under the heading at paragraph, as
// one line: up to the next heading, without code, rules and pictures.
func sectionPreview(text richtext.Text, paragraph int) string {
	var b strings.Builder
	i, runes := -1, 0
	for _, p := range text.Paragraphs() {
		if i++; i <= paragraph {
			continue
		}
		if p.Style.Heading != 0 || runes >= outlinePreviewRunes {
			break
		}
		if p.Style.CodeBlock || p.Style.Rule {
			continue
		}
		var line strings.Builder
		for _, r := range p.Runs {
			line.WriteString(r.Text)
		}
		// U+FFFC stands where a picture or another attachment is.
		for word := range strings.FieldsSeq(strings.ReplaceAll(line.String(), "\ufffc", " ")) {
			if b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(word)
			if runes += utf8.RuneCountInString(word) + 1; runes >= outlinePreviewRunes {
				break
			}
		}
	}
	return b.String()
}

// buildOutlineTip names the heading of the tick under the pointer and shows
// how its section starts, level with the tick, which is y from the top of the
// rail.
func buildOutlineTip(doc *Document, state *editorState, headings *ui.Memo[[]richtext.Heading], pointed *ui.Memo[int], y func() float32) {
	title := func() string {
		h, i := headings.Get(), pointed.Get()
		if i < 0 || i >= len(h) {
			return ""
		}
		if h[i].Title == "" {
			return fmt.Sprintf(state.m().Heading, h[i].Level)
		}
		return h[i].Title
	}
	preview := ui.NewMemo(func() string {
		h, i := headings.Get(), pointed.Get()
		if i < 0 || i >= len(h) {
			return ""
		}
		doc.Rich().Version()
		return sectionPreview(ui.Untrack(doc.Text), h[i].Paragraph)
	})
	// The rail is too narrow to lay the card out in, so a row to its left
	// holds it.
	ui.Row().PassThrough(true).Style(style.Position(style.Absolute), style.Right(28+outlinePanelGap),
		style.Top(func() float32 { return y() - outlineTipRoom/2 }), style.Height(outlineTipRoom), style.Width(outlinePanelWidth),
		style.Justify(style.End), style.Align(style.Center)).Children(func() {
		ui.Column().Role(ui.RoleTooltip).Label(title).Style(style.MaxWidth(outlinePanelWidth), style.Padding(8, 12), style.Gap(4),
			style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(12)).Children(func() {
			ui.Text(title).Style(style.FontSize(13), style.FontWeight(600), style.SingleLine(true), style.TextColor(style.Palette.Text))
			ui.Show(func() bool { return preview.Get() != "" }, func() {
				ui.Text(preview.Get).Style(style.FontSize(12), style.MaxLines(3), style.TextColor(style.Palette.TextMuted))
			})
		})
	})
}

func buildOutlinePanel(doc *Document, state *editorState, headings *ui.Memo[[]richtext.Heading], current *ui.Memo[int], height func() float32) {
	panel := ui.Column().Role(ui.RoleNavigation).Label(state.m().DocumentOutline).Style(style.Width(outlinePanelWidth), style.Padding(8),
		style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(16), style.Align(style.Stretch))
	panel.Children(func() {
		rows := ui.NewMemoFunc(func() []int {
			out := make([]int, len(headings.Get()))
			for i := range out {
				out[i] = i
			}
			return out
		}, slices.Equal[[]int])
		list := ui.List(rows, func(i int) int { return i }, func(i int, _ ui.ListRow) {
			heading := func() richtext.Heading {
				if h := headings.Get(); i < len(h) {
					return h[i]
				}
				return richtext.Heading{}
			}
			title := func() string {
				h := heading()
				if h.Title == "" {
					return fmt.Sprintf(state.m().Heading, h.Level)
				}
				return h.Title
			}
			link := ui.ButtonBase().KeepFocus().Role(ui.RoleLink).Label(title).
				Style(style.Height(outlineRowHeight), style.Grow(1), style.Radius(4), style.Align(style.Center), style.Direction(style.Horizontal),
					style.Padding(0, 6), style.PaddingLeft(func() float32 { return 6 + float32(max(heading().Level-1, 0))*11 })).
				OnClick(func() {
					state.rememberJump()
					doc.GlideToParagraph(heading().Paragraph, style.Start)
					state.outlinePinned.Set(false)
				})
			link.Children(func() {
				ui.Text(title).Style(style.FontSize(13), style.SingleLine(true), style.Grow(1),
					style.TextColor(func() style.Color {
						if i == current.Get() {
							return style.Palette.Accent
						}
						return style.Palette.TextMuted
					}))
			})
		}).RowHeight(outlineRowHeight)
		list.Style(style.Height(height))
		ui.Watch(current.Get, func(i, _ int) { list.ScrollTo(i, 0) })
	})
}
