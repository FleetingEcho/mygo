package mdeditor

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// editorKeymap overrides only shortcuts where Tiptap differs from richtext's
// word-processor map. All other editing, navigation, undo and IME keys belong
// to the underlying editor.
func editorKeymap(doc *Document, state *editorState, readOnly bool) func(ui.Key, ui.Modifiers) bool {
	slash := slashKey(doc, state)
	emoji := emojiKey(doc, state)
	completion := completionKey(doc, state)
	return func(key ui.Key, mods ui.Modifiers) bool {
		if key == ui.KeyEscape && mods == 0 && state.linkCard.dismiss() {
			return true
		}
		if key == ui.KeyO && mods == ui.Cmd|ui.Shift {
			state.jumpOpen.Set(true)
			return true
		}
		back, forward, modifier := ui.KeyLeft, ui.KeyRight, ui.Modifiers(ui.Alt)
		if ui.Cmd == ui.Super {
			back, forward, modifier = ui.KeyBracketLeft, ui.KeyBracketRight, ui.Super
		}
		if mods == modifier && (key == back || key == forward) && state.navigate(key == forward) {
			return true
		}
		if slash(key, mods) || completion(key, mods) || emoji(key, mods) || findCommand(state, key, mods, readOnly) {
			return true
		}
		if key == ui.KeyEscape && mods == 0 && closeObject(state) {
			return true
		}
		if key == ui.KeyEscape && state.linkOpen.Peek() {
			state.linkOpen.Set(false)
			return true
		}
		if key == ui.KeyEnter && mods == ui.Cmd {
			_, caret := doc.Selection()
			s := state.indexStands()
			p := s.paragraphAt(caret)
			if s.foldable(p) {
				state.toggleFold(p)
				return true
			}
			if g := s.groups[p]; g != nil && g.kind == standDetails {
				state.toggleFold(g.first)
				return true
			}
		}
		if state.blockKeys(key, mods) {
			return true
		}
		if key == ui.KeyA && (mods == ui.Cmd || mods == ui.Ctrl) && selectCodeBlock(doc) {
			return true
		}
		if readOnly {
			return false
		}
		if key == ui.KeyEnter && mods == ui.Shift && breakLine(doc) {
			return true
		}
		if ui.Cmd != ui.Ctrl {
			switch mods {
			case ui.Ctrl:
				switch key {
				case ui.KeyB:
					doc.ToggleBold()
				case ui.KeyI:
					doc.ToggleItalic()
				case ui.KeyU:
					doc.ToggleUnderline()
				case ui.KeyZ:
					doc.Undo()
				case ui.KeyY:
					doc.Redo()
				default:
					return false
				}
				return true
			case ui.Ctrl | ui.Shift:
				if key == ui.KeyZ {
					doc.Redo()
					return true
				}
			}
		}
		switch mods {
		case ui.Cmd:
			switch key {
			case ui.KeyE:
				doc.ToggleCode()
			case ui.KeyK:
				openLink(doc, state)
			case ui.KeyPeriod:
				doc.ToggleSuperscript()
			case ui.KeyComma:
				doc.ToggleSubscript()
			default:
				return false
			}
			return true
		case ui.Cmd | ui.Shift:
			switch key {
			case ui.KeyS:
				doc.ToggleStrikethrough()
			case ui.KeyH:
				doc.ToggleHighlight()
			case ui.Key7:
				doc.ToggleList(richtext.Numbers)
			case ui.Key8:
				doc.ToggleList(richtext.Bullets)
			case ui.Key9:
				doc.ToggleList(richtext.Tasks)
			case ui.KeyB:
				doc.ToggleQuote()
			case ui.KeyL:
				doc.SetAlign(richtext.AlignStart)
			case ui.KeyE:
				doc.SetAlign(richtext.AlignCenter)
			case ui.KeyR:
				doc.SetAlign(richtext.AlignEnd)
			case ui.KeyJ:
				doc.SetJustify(true)
			case ui.KeyI:
				return startImagePicker(state)
			default:
				return false
			}
			return true
		case ui.Cmd | ui.Alt:
			if key == ui.KeyC {
				doc.ToggleCodeBlock()
				return true
			}
		}
		return false
	}
}
