package mdeditor

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// Handles builds block insert/menu/drag controls for editor, the element
// returned by richtext.EditorBase. Position its box beside that editor.
func Handles(doc *Document, editor ui.Element) ui.Element {
	if doc == nil {
		panic("mdeditor: Handles requires a non-nil Document")
	}
	box := ui.Box()
	box.Children(func() {
		state := newState(doc, Options{Handles: true})
		state.text = editor
		buildHandles(doc, state, Options{Handles: true}, editor)
		buildTableDialog(doc, state)
		ui.AfterFrame(state.measure)
	})
	return box
}

// handleState is the block the controls are beside.
type handleState struct {
	// hovered is the index of the block under the pointer.
	hovered *ui.Signal[int]
	// blockMenu and insertMenu open the menus, which hold the controls
	// where they are.
	blockMenu, insertMenu *ui.Signal[bool]
	menuBlock             block
	// controls is the row of the two buttons.
	controls ui.Element
	// dropAt is where a block dragged would go, as the top of a line, or
	// less than zero.
	dropAt *ui.Signal[float32]
	// dropLeft is where the line starts, which shows the level the block would
	// take, and pressX where in the window the press of the drag was: the
	// pointer going sideways from there nests the block.
	dropLeft *ui.Signal[float32]
	pressX   float32
	// dragY is where a drag is in the editor, and scrolling stops the timer
	// of its scroll past the top or the bottom.
	dragY     float32
	scrolling func()
}

// handleAt is the controls shown: beside a block, their top.
type handleAt struct {
	block block
	top   float32
	ok    bool
}

const (
	gutterWidth  = 70
	handleHeight = 24
	handleSlide  = 120 * time.Millisecond
)

func buildHandles(doc *Document, state *editorState, opts Options, host ui.Element) (move func(x, y float32)) {
	if opts.ReadOnly {
		return nil
	}
	g := &state.geometry
	h := &handleState{
		hovered:    ui.NewSignal(-1).OwnedWrite(),
		blockMenu:  ui.NewSignal(false).OwnedWrite(),
		insertMenu: ui.NewSignal(false).OwnedWrite(),
		dropAt:     ui.NewSignal(float32(-1)).OwnedWrite(),
		dropLeft:   ui.NewSignal(float32(0)).OwnedWrite(),
	}
	state.handles = h
	blocks := func() []block { return state.shownBlocks(g.boxes.Peek()) }
	// An open menu, a table's too, leaves the controls where they are.
	frozen := func() bool { return h.blockMenu.Peek() || h.insertMenu.Peek() || ui.Untrack(state.c.PopoverMenuOpen) }
	hover := func(y float32) {
		if frozen() {
			return
		}
		for _, b := range blocks() {
			if y >= b.Top-4 && y <= b.Top+b.Height+4 {
				h.hovered.Set(b.Index)
				return
			}
		}
	}
	// onControls reports whether a point of the window is on the controls, which
	// the pointer leaves beside their block: they may be on the way to it.
	onControls := func(x, y float32) bool {
		if !h.controls.Valid() {
			return false
		}
		r := h.controls.Bounds()
		return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
	}
	move = func(x, y float32) {
		if at := host.Bounds(); !onControls(at.X+x, at.Y+y) {
			hover(y)
		}
	}

	selected := ui.NewMemo(func() handleAt {
		state.follow()
		boxes := g.boxes.Get()
		view := g.view.Get()
		menu := h.blockMenu.Get() || h.insertMenu.Get()
		hovered := h.hovered.Get()
		doc.Text()
		shown := state.shownBlocks(boxes)
		target, ok := blockAt(shown, hovered)
		if menu {
			target, ok = h.menuBlock, true
		} else if !ok {
			// Beside the caret's block when the pointer's is out of view.
			anchor, _ := doc.Selection()
			start, _ := doc.Text().ParagraphRange(anchor)
			for _, b := range shown {
				if b.Start == start {
					target, ok = b, true
					break
				}
			}
		}
		if !ok || target.Top+target.Height <= 0 || target.Top >= view.Height || state.dialogOpen() {
			return handleAt{}
		}
		// A block cut by the top or the foot of the view keeps its controls
		// within it, rather than over what is above the editor.
		top := target.Top + (blockLineHeight(target.Style, state.fontSize(doc), state.lineHeight(doc))-handleHeight)/2
		if target.Top < 0 {
			top = max(top, 0)
		}
		if target.Top+target.Height > view.Height {
			top = min(top, view.Height-handleHeight)
		}
		return handleAt{block: target, top: top, ok: true}
	})

	stopScroll := func() {
		if h.scrolling != nil {
			h.scrolling()
			h.scrolling = nil
		}
	}
	// While a drag holds past the top or the bottom, the text scrolls.
	var step func()
	step = func() {
		h.scrolling = nil
		height := g.view.Peek().Height
		switch {
		case h.dragY < handleHeight:
			doc.ScrollBy(h.dragY - handleHeight)
		case h.dragY > height-handleHeight:
			doc.ScrollBy(h.dragY - (height - handleHeight))
		default:
			return
		}
		h.scrolling = state.c.After(dragScrollEvery, step)
	}
	// place returns where v goes, dropped at a point of the window: before
	// which paragraph, at the level the pointer went to by whole steps.
	place := func(v blockDrag, at ui.Point) (gap, level int, ok bool) {
		gap = blockGap(blocks(), at.Y-host.Bounds().Y)
		if gap > v.Block.Index && gap < v.Block.End {
			return 0, 0, false // within itself
		}
		s := state.indexStands()
		if v.Block.End > s.count() {
			return 0, 0, false
		}
		want := v.Level + int(math.Round(float64((at.X-h.pressX)/state.levelWidth())))
		return gap, s.level(gap, v.Block.Style, paraSpan{v.Block.Index, v.Block.End - 1}, max(want, 0), v.Height), true
	}
	over := func(v blockDrag, at ui.Point) {
		h.dragY = at.Y - host.Bounds().Y
		if gap, level, ok := place(v, at); ok {
			h.dropLeft.Set(state.levelWidth() * float32(level))
			h.dropAt.Set(dropLine(g.boxes.Peek(), gap, g.view.Peek().Height))
		} else {
			h.dropAt.Set(-1)
		}
		if h.scrolling == nil {
			step()
		}
	}
	leave := func() {
		stopScroll()
		h.dropAt.Set(-1)
	}
	// A block is dropped on the text or on the gutter beside it.
	takeDrops := func(el ui.Element) {
		el.OnDragMove(over).
			OnDragOver(func(_ blockDrag, in bool) {
				if !in {
					leave()
				}
			}).
			OnDrop(func(v blockDrag, at ui.Point) {
				leave()
				if gap, level, ok := place(v, at); ok {
					state.moveSpan(v.Block, gap, level)
				}
			})
	}
	takeDrops(host)
	ui.OnCleanup(stopScroll)

	// Only a move of the pointer to another block slides the controls there:
	// they follow the layout and the scrolling at once.
	top := ui.NewAnimated(ui.Untrack(selected.Get).top, ui.Animation{Duration: handleSlide})
	ui.Watch(selected.Get, func(now, was handleAt) {
		switch {
		case !now.ok:
		case was.ok && now.block.Index != was.block.Index && now.block.Index == h.hovered.Peek():
			top.Set(now.top)
		default:
			top.Jump(now.top)
		}
	})
	gutter := ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Left(-gutterWidth), style.Width(gutterWidth))
	takeDrops(gutter)
	gutter.OnPointerMove(func(x, y float32) {
		if at := gutter.Bounds(); !onControls(at.X+x, at.Y+y) {
			hover(at.Y + y - host.Bounds().Y)
		}
	})
	gutter.Children(func() {
		ui.Show(func() bool { return selected.Get().ok }, func() {
			h.controls = ui.Row().Style(style.Position(style.Absolute), style.Left(0), style.Top(top.Get),
				style.Gap(4), style.Height(handleHeight), style.Align(style.Center))
			h.controls.Children(func() {
				buildInsertMenu(doc, state, opts, h, selected)
				buildBlockMenu(doc, state, h, selected)
			})
		})
	})
	ui.Show(func() bool { return h.dropAt.Get() >= 0 }, func() {
		ui.Box().PassThrough(true).Style(style.Position(style.Absolute), style.Left(h.dropLeft.Get), style.Right(0),
			style.Top(func() float32 { return h.dropAt.Get() }), style.Height(2), style.Background(style.Palette.Accent))
	})
	return move
}

func buildBlockMenu(doc *Document, state *editorState, h *handleState, selected *ui.Memo[handleAt]) {
	msg := state.m()
	grip := blockHandleButton("⋮⋮", msg.BlockMenu, msg.BlockMenuTip)
	grip.ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind == ui.InputPointerDown {
			h.pressX = grip.Bounds().X + ev.X
		}
	})
	grip.DragFrom(func() any {
		b := state.selectionSpan(selected.Peek().block)
		level, height := state.indexStands().branches(b.Index, b.End)
		return blockDrag{Block: b, Level: level, Height: height}
	})
	grip.OnClick(func() {
		h.menuBlock = state.selectionSpan(selected.Peek().block)
		h.blockMenu.Set(true)
	})
	// The menu opens by a click that was no drag, from a button out of sight.
	ui.ButtonBase().IgnoreInput(true).TabStop(false).AccessHidden(true).
		Style(style.Position(style.Absolute), style.Left(28), style.Top(handleHeight), style.Width(1), style.Height(1), style.Opacity(0)).
		PopoverMenuButton(func(m *ui.Menu) { blockMenu(m, doc, state, h.menuBlock) }, ui.PopoverMenuButtonOptions{Open: h.blockMenu})
}

func blockMenu(m *ui.Menu, doc *Document, state *editorState, target block) {
	msg := state.m()
	colorsMenu(m, msg, func(text bool, color style.Color) { setBlockColor(doc, target, text, color) })
	m.Submenu(msg.BlockTurnInto, func(m *ui.Menu) {
		for _, item := range msg.Blocks[:min(len(msg.Blocks), 9)] {
			m.Item(item.Title).OnClick(func() { state.turnBlocks(target, item) })
		}
	})
	m.Item(msg.ResetFormatting).OnClick(func() { resetBlockFormatting(doc, target) })
	m.Separator()
	m.Item(msg.DuplicateNode).Shortcut(ui.Cmd, ui.KeyD).OnClick(func() { duplicateBlock(doc, target) })
	m.Item(msg.CopyToClipboard).Shortcut(ui.Cmd, ui.KeyC).OnClick(func() {
		state.c.WriteClipboard(doc.Text().SliceParagraphs(target.Index, target.End).Markdown())
	})
	if target.Style.ID != "" {
		m.Item(msg.CopyAnchorLink).OnClick(func() { state.c.WriteClipboard("#" + target.Style.ID) })
	}
	m.Separator()
	m.Item(msg.Delete).Shortcut(0, ui.KeyBackspace).OnClick(func() { deleteBlock(doc, target) })
}

func buildInsertMenu(doc *Document, state *editorState, opts Options, h *handleState, selected *ui.Memo[handleAt]) {
	items := opts.Slash
	if items == nil {
		items = state.m().Blocks
	}
	// The block and the text as the menu opened, which it inserts into.
	var snapshot richtext.Text
	var target block
	blockHandleButton("+", state.m().InsertBlockBelow, state.m().InsertBlockBelow).Disabled(len(items) == 0).
		PopoverMenuButton(func(m *ui.Menu) {
			h.menuBlock, snapshot = selected.Peek().block, ui.Untrack(doc.Text)
			target = state.indexStands().branch(h.menuBlock)
			for _, item := range items {
				m.Item(item.Title).Subtitle(item.Description).Disabled(item.Kind == SlashImage && state.imagePicker == nil).OnClick(func() {
					below := target
					if item.Kind == SlashTable {
						state.table.show(snapshot, 0, 0, &below)
					} else if insertBlockBelow(doc, below, item, snapshot) {
						state.focusText()
						if item.Action != nil {
							item.Action(doc)
							return
						}
						if item.Kind == SlashImage {
							startImagePicker(state)
						}
					}
				})
			}
		}, ui.PopoverMenuButtonOptions{Open: h.insertMenu})
}

func blockHandleButton(text, label, tip string) ui.Element {
	button := ui.ButtonBase().KeepFocus().Label(label).Tooltip(tip).Style(style.Width(handleHeight), style.Height(handleHeight),
		style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(5),
		style.Align(style.Center), style.Justify(style.Center))
	button.Children(func() { ui.Text(text).Style(style.FontSize(13), style.SingleLine(true)) })
	return button
}

func blockLineHeight(paragraph richtext.ParagraphStyle, size, lineHeight float32) float32 {
	switch {
	case paragraph.Heading > 0:
		size *= [...]float32{1.8, 1.45, 1.2, 1.1, 1, 0.9}[min(paragraph.Heading, 6)-1]
	case paragraph.CodeBlock:
		size *= 0.92
	}
	return ui.ShapeText("Ag", style.Of(style.FontSize(size), style.LineHeight(lineHeight)), 0).Height
}

// turnBlocks makes the blocks of target of item's kind, and leaves what they
// hold as it is.
func (state *editorState) turnBlocks(target block, item SlashItem) {
	s := state.indexStands()
	roots := s.roots(target)
	for i := range roots {
		// A folded section stays what it is under its heading.
		if s.isFolded(roots[i].Index) {
			roots[i].End = roots[i].Index + 1
		}
	}
	state.doc.Edit(func(e *richtext.Edit) {
		// Those next to each other together, from the last.
		for i := len(roots) - 1; i >= 0; i-- {
			end := roots[i].End
			for i > 0 && roots[i-1].End == roots[i].Index {
				i--
			}
			turnInto(e, roots[i].Index, end, item)
		}
		e.Select(target.Start, target.Start)
	})
}

// levelWidth is how far a level of a list goes to the right, in DIPs.
func (state *editorState) levelWidth() float32 {
	ems := richtext.DefaultTheme().Indent
	if theme := state.opts.Theme; theme != nil && theme.RichText != nil && theme.RichText.Indent > 0 {
		ems = theme.RichText.Indent
	}
	return max(1, state.fontSize(state.doc)*ems)
}

// dropLine is where the line of a drop before block gap goes.
func dropLine(boxes []richtext.ParagraphBox, gap int, height float32) float32 {
	if len(boxes) == 0 {
		return -1
	}
	last := boxes[len(boxes)-1]
	y := last.Top + last.Height + 2
	for _, box := range boxes {
		if box.Index == gap {
			y = box.Top - 2
			break
		}
	}
	return max(0, min(y, height-2))
}
