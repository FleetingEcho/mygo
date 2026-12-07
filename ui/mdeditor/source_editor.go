package mdeditor

import (
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	codeeditor "github.com/egoist/mygo/ui/editor"
)

// sourceEditor shows a Binding's raw Markdown in the code editor of package
// editor: Markdown highlighted, line numbers, folding, finding. The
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
// raw buffer as the one range they changed, and a raw buffer changed by
// someone else replaces the editor's text. When both changed, the editor wins,
// as raw does in a Binding.
func (s *sourceEditor) mirror() {
	raw, buffer := s.binding.Buffer(), s.state.Buffer
	if buffer.Version() != s.editorSeen {
		s.compare(raw, buffer)
		return
	}
	if version := raw.Version(); version != s.bufferSeen {
		text := raw.String()
		buffer.Set(text)
		s.state.Refresh()
		s.editorSeen, s.bufferSeen = buffer.Version(), version
	}
}

// compare writes the one range in which the editor's text differs from raw's
// into raw.
func (s *sourceEditor) compare(raw *ui.TextBuffer, buffer *codeeditor.Buffer) {
	old, now := raw.String(), buffer.String()
	start, oldEnd, newEnd := changedRange(old, now)
	if start != oldEnd || start != newEnd {
		raw.Replace(raw.RuneOffsetOfByte(start), raw.RuneOffsetOfByte(oldEnd), now[start:newEnd])
	}
	s.editorSeen, s.bufferSeen = buffer.Version(), raw.Version()
}

// changedRange returns the one range of old that now replaced: its bytes from
// start to oldEnd are the bytes of now from start to newEnd, both ends on
// whole runes. Equal texts give an empty range.
func changedRange(old, now string) (start, oldEnd, newEnd int) {
	for start < len(old) && start < len(now) && old[start] == now[start] {
		start++
	}
	for start > 0 && (start < len(old) && !utf8.RuneStart(old[start]) || start < len(now) && !utf8.RuneStart(now[start])) {
		start--
	}
	oldEnd, newEnd = len(old), len(now)
	for oldEnd > start && newEnd > start && old[oldEnd-1] == now[newEnd-1] {
		oldEnd--
		newEnd--
	}
	for oldEnd < len(old) && !utf8.RuneStart(old[oldEnd]) {
		oldEnd++
		newEnd++
	}
	return start, oldEnd, newEnd
}

// build lays out the editor, with the keyboard.
func (s *sourceEditor) build(label string) ui.Element {
	s.state.Label = label
	return codeeditor.View(s.state).Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0)).AutoFocus(ui.FocusOptions{PreventScroll: true})
}
