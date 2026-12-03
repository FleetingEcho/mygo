package mdeditor

import (
	"fmt"
	"sort"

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
func Outline(c *ui.Context, doc *Document) ui.Element {
	if doc == nil {
		panic("mdeditor: Outline requires a non-nil Document")
	}
	items := visibleOutline(doc.VisibleParagraphs(), doc.Text(), &englishMessages)
	column := ui.Column(c).Role(ui.RoleNavigation).Label(englishMessages.TableOfContents).Gap(4)
	column.Children(func() { outlineItems(c, doc, items, true) })
	return column
}

func outlineItems(c *ui.Context, doc *Document, items []outlineItem, titles bool) {
	for _, item := range items {
		item := item
		label := "—"
		if titles {
			label = item.title
		}
		button := ui.Button(c, label).KeepFocus().Label(item.title).Padding(2, 5+float32(item.level-1)*4).Role(ui.RoleLink)
		if item.current {
			button = button.Background(c.Theme().Accent.Alpha(0.14)).Bold()
		}
		if button.Clicked() {
			doc.ScrollToParagraph(item.index, ui.ScrollStart)
		}
	}
}

func buildOutlineRail(c *ui.Context, doc *Document, state *editorState, editor ui.Element, boxes []richtext.ParagraphBox) {
	headings := state.outlineHeadings.Update(doc.Rich())
	if len(headings) == 0 {
		state.outlineExpanded, state.outlinePinned = false, false
		return
	}
	height := editor.Bounds().H
	current := currentHeading(headings, boxes, doc.Text().ParagraphCount(), height)
	railHeight := min(float32(len(headings))*14, max(14, min(height-8, 210)))
	listHeight := min(float32(len(headings))*outlineRowHeight, max(outlineRowHeight, min(height-16, 336)))
	barWidth := (ui.ScrollbarStyle{}).Resolve(c.Theme()).TrackWidth
	rail := ui.Box(c).Absolute().Right(barWidth+4).TopPercent(50).Size(28, railHeight).ZIndex(2)
	hovered := rail.Hovered()
	expanded := (hovered && c.Preferences().Hover()) || state.outlinePinned
	if state.outlinePinned && rail.Shortcut(0, ui.KeyEscape) {
		state.outlinePinned = false
		expanded = false
		editor.Focus(ui.FocusOptions{PreventScroll: true})
	}
	rail.Children(func() {
		ink := c.Theme().Text
		trigger := ui.ButtonBase(c).Absolute().Right(0).Top(0).Size(28, railHeight).KeepFocus().Label(state.m().TableOfContents).Expanded(expanded).
			HandleInput(documentScroll(doc)).
			Draw(func(p *ui.Painter, r ui.Rect) { drawOutlineTicks(p, r, headings, current, ink) })
		if trigger.Clicked() {
			state.outlinePinned = !state.outlinePinned
			expanded = hovered && c.Preferences().Hover() || state.outlinePinned
		}
		if expanded {
			if !state.outlineExpanded || state.outlineCurrent != current {
				state.outlineList.ScrollIntoView(current)
			}
			buildOutlinePanel(c, doc, state, headings, current, listHeight)
		}
	})
	if expanded {
		panelHeight := listHeight + 18 // padding and border
		rail.Size(242, panelHeight).Translate(0, -panelHeight/2)
	} else {
		rail.Translate(0, -railHeight/2)
	}
	state.outlineExpanded, state.outlineCurrent = expanded, current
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

func drawOutlineTicks(p *ui.Painter, r ui.Rect, headings []richtext.Heading, current int, ink ui.Color) {
	step := r.H / float32(len(headings))
	stride := max(1, int(2/step+0.5))
	x := r.X + r.W - 6
	for i := 0; i < len(headings); i += stride {
		width := float32(16 - 2*min(headings[i].Level-1, 3))
		y := r.Y + (float32(i)+0.5)*step
		p.Fill(ui.Rect{X: x - width, Y: y - 0.75, W: width, H: 1.5}, ink.Alpha(0.22), 0.75)
	}
	y := r.Y + (float32(current)+0.5)*step
	p.Fill(ui.Rect{X: x - 16, Y: y - 1, W: 16, H: 2}, ink, 1)
}

const outlineRowHeight = 24

func buildOutlinePanel(c *ui.Context, doc *Document, state *editorState, headings []richtext.Heading, current int, height float32) {
	theme := c.Theme()
	panel := ui.Column(c).Absolute().Right(0).Top(0).Width(242).Padding(8).
		Background(theme.Surface).Border(1, theme.Border).Radius(16).Role(ui.RoleNavigation).Label(state.m().DocumentOutline)
	panel.Children(func() {
		ui.List(c, &state.outlineList, len(headings), func(i int) {
			heading := headings[i]
			title := heading.Title
			if title == "" {
				title = fmt.Sprintf(state.m().Heading, heading.Level)
			}
			link := ui.ButtonBase(c).Height(outlineRowHeight).Grow(1).Radius(4).
				Padding(0, 6, 0, 6+float32(heading.Level-1)*11).KeepFocus().Role(ui.RoleLink).Label(title)
			color := theme.TextMuted
			if i == current {
				link.Current(ui.CurrentLocation)
				color = theme.Accent
			}
			link.Children(func() { ui.Text(c, title).FontSize(13).TextColor(color).SingleLine().Grow(1) })
			if link.Clicked() {
				doc.ScrollToParagraph(heading.Paragraph, ui.ScrollStart)
				state.outlinePinned = false
			}
		}).Height(height)
	})
}
