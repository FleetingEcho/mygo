package ui

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/rope"
)

// TextEdit replaces a half-open range of the text as it is just before
// the edit: Start and End count runes, ByteStart and ByteEnd the same
// places in bytes of UTF-8. The edits of one ChangesSince are in the order
// they were made, so that a later one's offsets count what the earlier
// ones did.
type TextEdit struct {
	Start, End         int
	ByteStart, ByteEnd int
	Replacement        string
}

// TextChanges are the edits that take a TextBuffer from version From to
// version To. Reset asks to read the whole text again instead: a text was
// put in the buffer without telling what changed (Set, Restore).
type TextChanges struct {
	From, To uint64
	Edits    []TextEdit
	Reset    bool
}

// textJournal keeps the last edits of a buffer someone follows.
type textJournal struct {
	entries []textVersionChanges
	bytes   int
}

type textVersionChanges struct {
	version uint64
	edits   []TextEdit
	reset   bool
	bytes   int
}

// A journal keeps up to textChangeJournalLimit versions, of up to
// textChangeJournalBytes of inserted text.
const (
	textChangeJournalLimit = 128
	textChangeJournalBytes = 1 << 20
)

// ChangesSince returns the edits made after version since, those typed in
// views of the buffer included. The first call has the buffer keep a
// journal of its edits, so that a buffer nobody follows keeps none: ask
// for the changes since Version first, to have those made from then on.
// The result is consistent up to To, even as other goroutines edit the
// buffer. It is false when since is later than the buffer's version, or
// older than the journal, which keeps a bounded number of versions: read
// the whole text then, as for Reset.
//
// A view of a buffer that is followed takes the edits the app makes
// (Replace) where they are: its caret and scroll stay with their text,
// rather than the text being laid out anew.
func (b *TextBuffer) ChangesSince(since uint64) (changes TextChanges, ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.journal == nil {
		b.journal = &textJournal{}
		// Recording is linked only into apps that follow a buffer.
		b.record = b.journal.add
		b.diff = textBufferDiff
		b.tracking.Store(true)
	}
	changes.From, changes.To = since, b.version
	if since == b.version {
		return changes, true
	}
	entries := b.journal.entries
	if since > b.version || len(entries) == 0 || since < entries[0].version-1 {
		return changes, false
	}
	for _, entry := range entries {
		if entry.version <= since {
			continue
		}
		if entry.reset {
			changes.Edits, changes.Reset = nil, true
			return changes, true
		}
		changes.Edits = append(changes.Edits, entry.edits...)
	}
	return changes, true
}

// add records the edits that made version, nil ones as a reset. It keeps
// the inserted text, not either whole document, in strings of their own,
// so that a small part of a large input does not keep all of it.
func (j *textJournal) add(version uint64, edits []TextEdit) {
	if edits == nil {
		clear(j.entries)
		j.entries = append(j.entries[:0], textVersionChanges{version: version, reset: true})
		j.bytes = 0
		return
	}
	owned := make([]TextEdit, len(edits))
	n := 0
	for i, edit := range edits {
		edit.Replacement = strings.Clone(edit.Replacement)
		owned[i] = edit
		n += len(edit.Replacement)
	}
	j.entries = append(j.entries, textVersionChanges{version: version, edits: owned, bytes: n})
	j.bytes += n
	for len(j.entries) > 1 && (len(j.entries) > textChangeJournalLimit || j.bytes > textChangeJournalBytes) {
		j.bytes -= j.entries[0].bytes
		j.entries[0] = textVersionChanges{}
		j.entries = j.entries[1:]
	}
}

// textBufferDiff returns the one edit that makes new of old, none for the same
// text: what an undo changes, which restores a whole version.
func textBufferDiff(old, new *rope.Node) []TextEdit {
	a, az, bz := rope.Diff(old, new)
	if a == az && a == bz {
		return []TextEdit{}
	}
	return []TextEdit{{
		Start: rope.Prefix(old, a).Runes, End: rope.Prefix(old, az).Runes,
		ByteStart: a, ByteEnd: az,
		Replacement: rope.TextOf(new).Slice(a, bz),
	}}
}

// followEdits makes the edits the app made to a followed buffer where
// they are, keeping the caret, the selection and the view with their
// text. It reports false when the journal does not tell them.
func (ed *textEdit) followEdits() bool {
	changes, ok := ed.buf.ChangesSince(ed.bver)
	if !ok || changes.Reset {
		return false
	}
	for _, c := range changes.Edits {
		inserted := utf8.RuneCountInString(c.Replacement)
		move := func(at int) int {
			switch {
			case at < c.Start:
				return at
			case at >= c.End:
				// Text put at the caret goes before it.
				return at + inserted - (c.End - c.Start)
			}
			return c.Start
		}
		ed.caret, ed.anchor = move(ed.caret), move(ed.anchor)
		ed.from, ed.to = move(ed.from), move(ed.to)
		ed.replaceBytes(c.ByteStart, c.ByteEnd, c.Replacement)
	}
	ed.bver = changes.To
	if snap := ed.buf.Snapshot(); snap.version == changes.To {
		ed.doc = rope.TextOf(snap.root) // shared with the buffer again
	}
	ed.pending = nil
	return true
}

// RuneOffsetOfByte returns the number of runes before byte index of the
// text.
func (b *TextBuffer) RuneOffsetOfByte(index int) int { return b.Snapshot().RuneOffsetOfByte(index) }

// RuneOffsetOfByte returns the number of runes before byte index of the
// text, as what finds ranges in bytes (a Markdown parser) needs to give
// them to Replace.
func (s TextSnapshot) RuneOffsetOfByte(index int) int {
	return rope.Prefix(s.root, max(0, min(index, s.ByteLen()))).Runes
}

// ByteOffsetOfRune returns the byte rune index of the text starts at.
func (s TextSnapshot) ByteOffsetOfRune(index int) int {
	return rope.ByteOfRune(s.root, max(0, min(index, s.Len())))
}
