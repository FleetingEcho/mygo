package mdeditor

import (
	"time"

	"github.com/egoist/mygo/legacy/ui"
	"github.com/egoist/mygo/legacy/ui/richtext"
)

type handleMotion struct {
	block            block
	pointer          ui.Point
	top, target      float32
	visible, pressed bool
}

// Handles builds block insert/menu/drag controls for editor, the element
// returned by richtext.EditorBase. Position its box beside that editor.
func Handles(c *ui.Context, doc *Document, editor ui.Element) ui.Element {
	if doc == nil {
		panic("mdeditor: Handles requires a non-nil Document")
	}
	box := ui.Box(c)
	state := ui.Local(box, "mdeditor-handles", func() editorState {
		return editorState{slashSuppressed: -1}
	})
	state.services = c.Services()
	box.Children(func() {
		buildHandles(c, doc, state, Options{Handles: true}, editor, doc.VisibleParagraphs())
		buildTableDialog(c, doc, state, editor)
	})
	return box
}

func buildHandles(c *ui.Context, doc *Document, state *editorState, opts Options, text ui.Element, boxes []richtext.ParagraphBox) {
	if opts.ReadOnly {
		return
	}
	const gutterWidth = 56
	bounds := text.Bounds()
	gutter := ui.Box(c).Absolute().Top(0).Left(-gutterWidth).Width(gutterWidth).Height(bounds.H)
	x, y, overText := text.PointerPosition()
	_, _, overGutter := gutter.PointerPosition()
	_, dragText := ui.DragOver[blockDrag](text)
	_, dragGutter := ui.DragOver[blockDrag](gutter)
	dragging := dragText || dragGutter
	blocks := visibleBlocks(boxes, doc.Text())
	hovered := state.hoveredBlock
	menuOpen := (state.blockMenuOpen || state.insertMenuOpen) && state.menuBlockSet
	motion := &state.handleMotion
	pointer := ui.Point{X: x, Y: y}
	pointerMoved := pointer != motion.pointer
	motion.pointer = pointer
	frozen := c.PopoverMenuOpen() || menuOpen || motion.pressed
	overControls := overGutter && motion.visible && y >= motion.top && y < motion.top+24
	if menuOpen {
		hovered = state.menuBlock.Index
	} else if !frozen && !dragging && !overControls && (overText || overGutter) {
		for _, b := range blocks {
			if y >= b.Top-4 && y <= b.Top+b.Height+4 {
				hovered = b.Index
				state.hoveredBlock = hovered
				break
			}
		}
	}
	if _, visible := blockAt(blocks, hovered); !visible && !frozen {
		hovered = -1
		anchor, _ := doc.Selection()
		start, _ := doc.Text().ParagraphRange(anchor)
		for _, b := range blocks {
			if b.Start == start {
				hovered = b.Index
				break
			}
		}
		state.hoveredBlock = hovered
	}
	selected, selectedOK := blockAt(blocks, hovered)
	if menuOpen {
		selected, selectedOK = state.menuBlock, true
	} else {
		state.menuBlockSet = false
		if frozen {
			selected, selectedOK = motion.block, motion.visible
		}
	}
	if dragging {
		switch {
		case y < 24:
			doc.ScrollBy(y - 24)
			c.After(16 * time.Millisecond)
		case y > bounds.H-24:
			doc.ScrollBy(y - (bounds.H - 24))
			c.After(16 * time.Millisecond)
		}
		buildDropLine(c, boxes, blockGap(blocks, y), bounds)
	}
	dropped, dropText := ui.Drop[blockDrag](text)
	droppedGutter, dropGutter := ui.Drop[blockDrag](gutter)
	if dropGutter {
		dropped = droppedGutter
	}
	if dropText || dropGutter {
		target := blockGap(blocks, y)
		moveBlock(doc, dropped.Block, target)
		motion.visible, motion.pressed = false, false
		return
	}
	if !selectedOK {
		motion.visible, motion.pressed = false, false
		return
	}
	// A block cut by the top or the foot of the view keeps its controls within
	// it, rather than over what is above the editor, as long as they are
	// beside some of the block.
	target := selected.Top + (blockLineHeight(selected.Style, state.fontSize(c, doc), state.lineHeight(doc))-24)/2
	if selected.Top < 0 {
		target = max(target, 0)
	}
	if selected.Top+selected.Height > bounds.H {
		target = min(target, bounds.H-24)
	}
	if selected.Top+selected.Height <= 0 || selected.Top >= bounds.H {
		motion.visible, motion.pressed = false, false
		return
	}
	const position = "block controls top"
	switch {
	case frozen && motion.visible:
		motion.top = gutter.Jump(position, motion.top)
	case !motion.visible || dragging || target != motion.target && (!pointerMoved || selected.Index == motion.block.Index):
		// Follow layout and scrolling immediately. Only a hover change slides.
		motion.top = gutter.Jump(position, target)
	default:
		motion.top = gutter.Animate(position, target, 120*time.Millisecond)
	}
	motion.target, motion.block, motion.visible = target, selected, true
	gutter.Children(func() { buildBlockControls(c, doc, state, opts, text, selected, motion.top) })
}

func buildBlockControls(c *ui.Context, doc *Document, state *editorState, opts Options, text ui.Element, selected block, top float32) {
	key := selected.Style.ID
	if key == "" {
		key = string(rune(selected.Index + 1))
	}
	ui.Row(c.Key(key)).Absolute().Left(0).Top(top).Gap(4).Height(24).AlignItems(ui.Center).Children(func() {
		plusPressed := buildInsertMenu(c, doc, state, opts, text, selected)
		grip := blockHandleButton(c, "⋮⋮", state.m().BlockMenu, state.m().BlockMenuTip).Drag(blockDrag{Block: selected})
		state.handleMotion.pressed = grip.Pressed() || plusPressed
		if grip.Clicked() {
			state.blockMenuOpen = true
			state.menuBlock = selected
			state.menuBlockSet = true
		}
		msg := state.m()
		ui.PopoverMenuButton(c, "", func(m *ui.Menu) {
			m.Submenu(msg.BlockColor, func(m *ui.Menu) {
				colorsMenu(m, msg, func(text bool, color ui.Color) {
					setBlockColor(doc, selected, text, color)
				})
			})
			m.Submenu(msg.BlockTurnInto, func(m *ui.Menu) {
				for _, item := range msg.Blocks[:9] {
					item := item
					if m.Item(item.Title).Chosen() {
						applyItemToBlock(doc, selected, item)
					}
				}
			})
			if m.Item(msg.ResetFormatting).Chosen() {
				resetBlockFormatting(doc, selected)
			}
			m.Separator()
			if m.Item(msg.DuplicateNode).Shortcut(ui.Cmd, ui.KeyD).Chosen() {
				duplicateBlock(doc, selected)
			}
			if m.Item(msg.CopyToClipboard).Shortcut(ui.Cmd, ui.KeyC).Chosen() {
				paragraphs := paragraphList(doc.Text())
				if selected.Index >= 0 && selected.End <= len(paragraphs) {
					c.Services().WriteClipboard(richtext.TextOf(paragraphs[selected.Index:selected.End]...).Markdown())
				}
			}
			if selected.Style.ID != "" && m.Item(msg.CopyAnchorLink).Chosen() {
				c.Services().WriteClipboard("#" + selected.Style.ID)
			}
			m.Separator()
			if m.Item(msg.Delete).Shortcut(0, ui.KeyBackspace).Chosen() {
				deleteBlock(doc, selected)
			}
		}, ui.PopoverMenuButtonOptions{Open: &state.blockMenuOpen}).Absolute().Left(28).Top(24).Size(1, 1).MaxWidth(1).MaxHeight(1).Opacity(0).IgnoreInput(true)
	})
}

func buildInsertMenu(c *ui.Context, doc *Document, state *editorState, opts Options, text ui.Element, selected block) bool {
	items := opts.Slash
	if items == nil {
		items = state.m().Blocks
	}
	wasOpen := state.insertMenuOpen
	plus := blockHandleButton(c, "+", state.m().InsertBlockBelow, state.m().InsertBlockBelow).Disabled(len(items) == 0).
		PopoverMenuButton(func(m *ui.Menu) {
			for _, item := range items {
				if !m.Item(item.Title).Subtitle(item.Description).Disabled(item.Kind == SlashImage && state.imagePicker == nil).Chosen() {
					continue
				}
				if item.Kind == SlashTable {
					state.table = newTableDialog(state.insertMenuText, 0, 0, &selected)
				} else if insertBlockBelow(doc, selected, item, state.insertMenuText) {
					text.Focus()
					if item.Kind == SlashImage {
						startImagePicker(state)
					}
				}
			}
		}, ui.PopoverMenuButtonOptions{Open: &state.insertMenuOpen})
	if state.insertMenuOpen && !wasOpen {
		state.menuBlock = selected
		state.menuBlockSet = true
		state.insertMenuText = doc.Text()
	} else if !state.insertMenuOpen {
		state.insertMenuText = richtext.Text{}
	}
	return plus.Pressed()
}

func blockHandleButton(c *ui.Context, text, label, tip string) ui.Element {
	t := c.Theme()
	button := ui.ButtonBase(c).Size(24, 24).Background(t.Surface).Border(1, t.Border).Radius(5).
		KeepFocus().Label(label).Tooltip(tip)
	button.Children(func() { ui.Text(c, text).FontSize(13).SingleLine() })
	return button
}

func blockLineHeight(style richtext.ParagraphStyle, size, lineHeight float32) float32 {
	switch {
	case style.Heading > 0:
		size *= [...]float32{1.8, 1.45, 1.2, 1.1, 1, 0.9}[min(style.Heading, 6)-1]
	case style.CodeBlock:
		size *= 0.92
	}
	_, height := ui.ShapeText("Ag", ui.Font{Size: size, LineHeight: lineHeight}, 0).Size()
	return height
}

func applyItemToBlock(doc *Document, target block, item SlashItem) {
	doc.Edit(func(e *richtext.Edit) {
		e.FormatParagraphs(target.Start, target.EndAt, func(p *richtext.ParagraphStyle) { setSlashStyle(item, p) })
		e.Select(target.Start, target.Start)
	})
}

func buildDropLine(c *ui.Context, boxes []richtext.ParagraphBox, gap int, bounds ui.Rect) {
	if len(boxes) == 0 {
		return
	}
	last := boxes[len(boxes)-1]
	y := last.Top + last.Height + 2
	for _, box := range boxes {
		if box.Index == gap {
			y = box.Top - 2
			break
		}
	}
	y = max(0, min(y, bounds.H-2))
	ui.Box(c).Absolute().Left(0).Top(y).Width(bounds.W).Height(2).Background(c.Theme().Accent).PassThrough()
}
