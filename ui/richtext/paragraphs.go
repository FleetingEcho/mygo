package richtext

import (
	"encoding/json"

	"github.com/egoist/mygo/transfer"
)

// What an editor of blocks needs of a text: its paragraphs by their index,
// edits that take and give them whole, and a clipboard that tells whole
// paragraphs from the words of some.

// ParagraphAt returns the index of the paragraph holding rune i.
func (t Text) ParagraphAt(i int) int { return t.paraAt(i) }

// ParagraphStart returns the rune paragraph p starts at.
func (t Text) ParagraphStart(p int) int { return t.paraStart(min(p, t.ParagraphCount()-1)) }

// SliceParagraphs returns paragraphs first up to end, whole, with their IDs.
// It shares them with t, so it costs the same however many they are.
func (t Text) SliceParagraphs(first, end int) Text {
	count := t.ParagraphCount()
	first, end = max(0, min(first, count)), max(0, min(end, count))
	if first >= end {
		return Text{}
	}
	t = t.explicit()
	_, rest := t.splitParagraphs(first)
	part, _ := rest.splitParagraphs(end - first)
	if t.blocks > 0 {
		part.blocks = countBlocksIn(part.seq(), 0, end-first-1)
	}
	return part
}

// explicit returns t with the one paragraph of an empty text in its sequence,
// which splitting tells from no paragraphs.
func (t Text) explicit() Text {
	if t.paras == nil {
		t.paras = emptyParas
	}
	return t
}

// ReplaceParagraphs replaces paragraphs first up to end with those of with,
// whole: unlike Replace, it joins none to those around, which keep their
// styles and IDs. Those of with keep their styles and leave their IDs, for no
// two paragraphs to have one. The zero Text has no paragraphs: it takes the
// others away, leaving an empty one when there are no more.
func (e *Edit) ReplaceParagraphs(first, end int, with Text) {
	t := e.d.text.explicit()
	count, n := t.ParagraphCount(), t.Len()
	first = max(0, min(first, count))
	end = max(first, min(end, count))
	if with.paras == nil {
		if first == end {
			return
		}
		if first == 0 && end == count {
			with = Text{}.explicit()
		}
	}
	added := 0 // the runes of with and the newline that sets it apart
	if with.paras != nil {
		with = with.anew()
		added = with.Len() + 1
	}
	head, rest := t.splitParagraphs(first)
	_, tail := rest.splitParagraphs(end - first)
	out := joinParagraphs(joinParagraphs(head, with), tail)
	out.blocks = t.blocks + with.blocks
	if t.blocks > 0 && first < end {
		out.blocks -= countBlocksIn(t.seq(), first, end-1)
	}
	var start, removed int
	switch {
	case first == end && first > 0 && first < count:
		// Right after the paragraph before, for the Markdown of the one after
		// to stay as it was written.
		start = t.paraStart(first) - 1
	case end < count:
		start = t.paraStart(first)
		removed = t.paraStart(end) - start
	case first == 0:
		start, removed, added = 0, n, with.Len()
	default:
		// The newline before them goes, as there is none after.
		start = n
		if first < count {
			start = t.paraStart(first) - 1
		}
		removed = n - start
	}
	e.d.apply(e.step, start, removed, added, out)
}

// FormatParagraphRange changes the styles of paragraphs first up to end as
// FormatParagraphs does those a range of runes touches, which an empty last
// paragraph is none of. They all count as changed when one is.
func (e *Edit) FormatParagraphRange(first, end int, fn func(p *ParagraphStyle)) {
	t := e.d.text
	first, end = max(0, first), min(end, t.ParagraphCount())
	if first >= end {
		return
	}
	if f := t.formatParas(first, end-1, fn); !f.Same(t) {
		a := t.paraStart(first)
		z := t.paraStart(end-1) + seqAt(t.seq(), end-1).n
		e.d.apply(e.step, a, z-a, z-a, f)
	}
}

// anew returns t with its paragraphs new ones, without IDs.
func (t Text) anew() Text {
	n := t.ParagraphCount()
	out := make([]richPara, 0, n)
	base := paraIDs.Add(uint64(n)) - uint64(n)
	seqEach(t.seq(), 0, func(i int, p *richPara) bool {
		q := *p
		q.id, q.style.ID = base+uint64(i+1), ""
		out = append(out, q)
		return true
	})
	t.paras = seqBuild(out)
	return t
}

// ChangedSince returns the change from an earlier version of the document to
// the one now, as one region: the runes from start to oldEnd became those from
// start to newEnd. ok is false when the document no longer knows, as after
// many edits. An index of the text reads again only the paragraphs there, as
// HeadingIndex does.
func (d *Document) ChangedSince(version uint64) (start, oldEnd, newEnd int, ok bool) {
	d.lock()
	defer d.unlock()
	c, _, ok := d.since(version)
	return c.start, c.oldEnd, c.newEnd, ok
}

// SetTypingParagraph has the text next typed, composed or pasted as plain text
// in place of the selection be plain text in paragraphs of style st, until the
// selection moves: blocks selected whole are replaced, a table and a heading
// too, rather than their words.
func (d *Document) SetTypingParagraph(st ParagraphStyle) {
	d.lock()
	defer d.unlock()
	d.typing = &Attributes{}
	d.typingPara = &st
}

// BlocksData returns whole paragraphs as the clipboard takes them, which
// ReadBlocks tells from the words an editor copies. Other apps read them as
// any text copied.
func BlocksData(t Text) transfer.Data {
	t = t.explicit()
	name := registerCopy(t)
	size, htmlSize, _ := estimateClipSizes(name, t)
	clip, err := marshalTextClipJSONSized(name, t, size, true)
	if err == nil {
		clip = append([]byte(`{"blocks":true,`), clip[1:]...)
	}
	return transfer.New(transfer.NewItem(
		transfer.Bytes(Format, clip),
		transfer.Bytes(transfer.HTML, paragraphsHTMLBytesSized(t.collectParagraphs(), htmlSize)),
		transfer.Bytes(transfer.Text, t.plainTextBytes()),
	))
}

// ReadBlocks returns the paragraphs BlocksData put on the clipboard, and
// whether d has some.
func ReadBlocks(d transfer.Data) (Text, bool) {
	b, err := d.Read(Format)
	if err != nil {
		return Text{}, false
	}
	var c struct {
		Blocks bool `json:"blocks"`
	}
	if json.Unmarshal(b, &c) != nil || !c.Blocks {
		return Text{}, false
	}
	t, ok := decodeClip(b)
	return t.explicit(), ok
}
