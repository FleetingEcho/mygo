package mdeditor

import (
	"github.com/egoist/mygo/legacy/ui"
	codeeditor "github.com/egoist/mygo/legacy/ui/editor"
)

// sourceEditor shows a Binding's raw Markdown in the code editor of package
// editor: Markdown highlighted, a minimap, line numbers, folding, finding. The
// code editor edits a Buffer of its own, so what it holds is mirrored into the
// Binding's raw buffer as the one region the text changed in, which the
// Binding imports like any raw edit; a change of the raw buffer from elsewhere
// is taken back into the editor.
type sourceEditor struct {
	binding *Binding
	state   *codeeditor.State
	// editorSeen and bufferSeen are the versions of the two buffers when they
	// last held the same text.
	editorSeen, bufferSeen uint64
}

func newSourceEditor(b *Binding) *sourceEditor {
	text := b.Buffer().String()
	buffer := codeeditor.NewBuffer(text)
	buffer.SetLanguage(codeeditor.LanguageFor("document.md"))
	return &sourceEditor{
		binding:    b,
		state:      &codeeditor.State{Buffer: buffer, SoftWrap: true, NoScrollPastEnd: true},
		editorSeen: buffer.Version(),
		bufferSeen: b.Buffer().Version(),
	}
}

// mirror brings the two buffers to the same text: the editor's edits go to the
// raw buffer as the ranges they replaced, and a raw buffer changed by someone
// else replaces the editor's text. When both changed, the editor wins, as raw
// does in a Binding.
//
// Edits are followed from the editor's log of changes, in the time of the
// edit and not of the document: the texts are never compared, which a key
// press in a large document could not afford. When the log does not reach back,
// or several versions passed at once, the one range in which the texts differ
// is found instead.
func (s *sourceEditor) mirror() {
	raw, buffer := s.binding.Buffer(), s.state.Buffer
	if buffer.Version() != s.editorSeen {
		if !s.follow(raw, buffer) {
			s.compare(raw, buffer)
		}
		return
	}
	if version := raw.Version(); version != s.bufferSeen {
		text := raw.String()
		buffer.Set(text)
		s.editorSeen, s.bufferSeen = buffer.Version(), version
	}
}

// follow writes the editor's changes since the last mirror into raw, and
// reports false, writing nothing, when they cannot be followed from the log:
// the log is gone, or more than one version passed, whose changes are in the
// coordinates of texts that are no longer there.
func (s *sourceEditor) follow(raw *ui.TextBuffer, buffer *codeeditor.Buffer) bool {
	if raw.Version() != s.bufferSeen {
		// Raw changed too: its text is not the one the changes are of.
		return false
	}
	changes, now, ok := buffer.ChangesSince(s.editorSeen)
	if !ok || len(changes) != 1 {
		return false
	}
	for _, c := range changes[0] {
		// c.NewStart is where the change is in the text as the changes before
		// it left it, which is the raw buffer's text now.
		start := raw.RuneOffsetOfByte(c.NewStart)
		end := raw.RuneOffsetOfByte(c.NewStart + c.OldEnd - c.OldStart)
		raw.Replace(start, end, now.Slice(c.NewStart, c.NewEnd))
	}
	s.editorSeen, s.bufferSeen = now.Version(), raw.Version()
	return true
}

// compare writes the one range in which the editor's text differs from raw's
// into raw.
func (s *sourceEditor) compare(raw *ui.TextBuffer, buffer *codeeditor.Buffer) {
	old, now := []rune(raw.String()), []rune(buffer.String())
	start, oldEnd, newEnd := changedRange(old, now)
	raw.Replace(start, oldEnd, string(now[start:newEnd]))
	s.editorSeen, s.bufferSeen = buffer.Version(), raw.Version()
}

// changedRange returns the one range of old that now replaced: its runes from
// start to oldEnd are the runes of now from start to newEnd. Equal texts give
// an empty range.
func changedRange(old, now []rune) (start, oldEnd, newEnd int) {
	for start < len(old) && start < len(now) && old[start] == now[start] {
		start++
	}
	oldEnd, newEnd = len(old), len(now)
	for oldEnd > start && newEnd > start && old[oldEnd-1] == now[newEnd-1] {
		oldEnd--
		newEnd--
	}
	return start, oldEnd, newEnd
}

// build lays out the editor with its minimap and takes its input into the
// document. It returns the editor's element.
func (s *sourceEditor) build(c *ui.Context, label string, focus bool) ui.Element {
	var text ui.Element
	ui.Row(c).Grow(1).MinWidth(0).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
		text = codeeditor.View(c, s.state).Grow(1).MinWidth(0).Label(label)
		codeeditor.Minimap(c, s.state).Width(96)
	})
	if focus {
		text.Focus(ui.FocusOptions{PreventScroll: true})
	}
	s.mirror()
	return text
}
