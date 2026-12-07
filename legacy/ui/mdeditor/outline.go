package mdeditor

import (
	"fmt"
	"math"
	"sort"

	"github.com/egoist/mygo/legacy/ui"
	"github.com/egoist/mygo/legacy/ui/richtext"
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
			doc.GlideToParagraph(item.index, ui.ScrollStart)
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
	wheel := newOutlineWheel(len(headings), max(14, min(height-8, 210)))
	railHeight := wheel.height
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
	// The titles open beside the rail, which stays in sight and under the
	// pointer: the wheel over it scrolls the document, and the titles follow.
	panelHeight := listHeight + 18 // padding and border
	rail.Children(func() {
		ink := c.Theme().Text
		trigger := ui.ButtonBase(c).Absolute().Right(0).TopPercent(50).Translate(0, -railHeight/2).Size(28, railHeight).KeepFocus().Label(state.m().TableOfContents).Expanded(expanded).
			HandleInput(documentScroll(doc))
		// The drum turns to the current heading. It starts a long jump near its
		// end, so that no more than a few headings roll past.
		turn := trigger.Spring("wheel", float32(current))
		if far := float32(current) - turn; far > outlineTurn || far < -outlineTurn {
			trigger.Jump("wheel", float32(current)-max(-outlineTurn, min(far, outlineTurn)))
			turn = trigger.Spring("wheel", float32(current))
		}
		// A pointer that hovers has the titles already: its click goes to the
		// heading of the tick under it. A tap or a key opens the titles to stay.
		pointed := -1
		if _, y, over := trigger.PointerPosition(); over && c.Preferences().Hover() {
			pointed = wheel.at(len(headings), turn, y-railHeight/2)
		}
		trigger.Draw(func(p *ui.Painter, r ui.Rect) { drawOutlineWheel(p, r, wheel, headings, turn, pointed, ink) })
		if trigger.Clicked() {
			if pointed >= 0 {
				doc.GlideToParagraph(headings[pointed].Paragraph, ui.ScrollStart)
				state.outlinePinned = false
				expanded = hovered
			} else {
				state.outlinePinned = !state.outlinePinned
				expanded = hovered && c.Preferences().Hover() || state.outlinePinned
			}
		}
		if expanded {
			if !state.outlineExpanded || state.outlineCurrent != current {
				state.outlineList.ScrollIntoView(current)
			}
			buildOutlinePanel(c, doc, state, headings, current, listHeight).
				TopPercent(50).Translate(0, -panelHeight/2)
		}
	})
	boxHeight := railHeight
	if expanded {
		boxHeight = max(panelHeight, railHeight)
		rail.Size(outlinePanelWidth+outlinePanelGap+28, boxHeight)
	}
	rail.Translate(0, -boxHeight/2)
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

func drawOutlineWheel(p *ui.Painter, r ui.Rect, w outlineWheel, headings []richtext.Heading, turn float32, pointed int, ink ui.Color) {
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

func buildOutlinePanel(c *ui.Context, doc *Document, state *editorState, headings []richtext.Heading, current int, height float32) ui.Element {
	theme := c.Theme()
	panel := ui.Column(c).Absolute().Right(28+outlinePanelGap).Width(outlinePanelWidth).Padding(8).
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
				doc.GlideToParagraph(heading.Paragraph, ui.ScrollStart)
				state.outlinePinned = false
			}
		}).Height(height)
	})
	return panel
}
