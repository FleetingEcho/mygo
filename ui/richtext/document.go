package richtext

import (
	"github.com/egoist/mygo/internal/l10n"
	"time"

	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// Document is what an Editor edits: a Text, its
// selection with the attributes typing gets there, and the history of
// undo, which the app keeps as long as it shows the text. A toolbar, a
// menu or a timer formats and edits it while the editor shows it, and the
// editor follows what changed, laying out the paragraphs that changed
// alone. What reads it in a binding follows it too: a toolbar's button
// reading Formatting shows the selection's formats as they change.
//
// Use it on the main thread, as signals are (Context.Post from other
// goroutines). The Text it returns is a value any goroutine can read.
//
// Commands act on the selection as the editor's shortcuts do: on a range
// they change its runs or paragraphs, as one step of undo; on a caret,
// character formats change only the typing attributes, which the next
// typed text gets and the next move of the caret forgets, as ⌘B does in
// NSTextView.
type Document struct {
	text Text
	// step is what the edits being made name their step of undo, as
	// l10n's undoStep selects it (naming), "" for none: an app's Edit.
	step   string
	anchor int
	caret  int
	typing *Attributes // nil: derived from the text at the caret
	// typingPara is the style of the paragraphs that replace the selection
	// (SetTypingParagraph), nil for the text's own.
	typingPara *ParagraphStyle
	version    uint64
	// highlightOverride is the color Markdown's ==marks== take.
	highlightOverride style.Color
	// selVersion counts changes of the selection made by the document's
	// methods, which the editor then takes.
	selVersion uint64
	undo, redo []undoStep
	lastEdit   time.Time
	coalesce   bool // typing may join the last step
	// join makes the next edit join the last step, whenever it was made:
	// an input method's commit joins the deletion of the selection its
	// composition replaced.
	join bool
	// log is what changed since the versions the editor last saw, for it
	// to lay out only the paragraphs that changed.
	log []change
	// newID names the paragraphs edits make (IdentifyParagraphs).
	newID func() string
	// sig counts the changes of the document, of its text, selection,
	// typing attributes or history, which its readers follow; at is what
	// they were as the method changing them started (lock).
	sig   *reactive.Signal[uint64]
	at    docState
	depth int
	// shown is the editor made last that shows the document, for
	// CaretRect and VisibleParagraphs.
	shown *editor
}

// docState is what of a document its readers follow.
type docState struct {
	version, selVersion uint64
	anchor, caret       int
	typing              *Attributes
	undo, redo          int
}

func (d *Document) state() docState {
	return docState{d.version, d.selVersion, d.anchor, d.caret, d.typing, len(d.undo), len(d.redo)}
}

// change is a change of a document: the runes from start to oldEnd
// became those from start to newEnd, at version.
type change struct {
	version               uint64
	start, oldEnd, newEnd int
}

// undoStep is a step of undo: the texts before and after it, which share
// all they did not change, the selections, and the region it changed.
type undoStep struct {
	before, after         Text
	selBefore, selAfter   [2]int
	start, oldEnd, newEnd int
	// parts are its replacements in the order they were made, each in the
	// text the ones before it left, for undo and redo to tell the editor
	// of one by one, as the edit did; nil past maxUndoParts (typing a
	// while), for them to tell it of the region.
	parts []change
	// name says what the step did, for an Edit menu's "Undo Typing":
	// the editor's own, in the app's language, or the app's (Edit.Name).
	name string
}

// maxUndoParts is how many replacements a step of undo keeps: more than
// the edits that move text need (a move is two), and well under the 128
// changes the log keeps for the editor, past which it lays the whole text
// out again. A longer step, as typing a while, is one region.
const maxUndoParts = 16

// NewDocument returns a document of text, its caret at the end.
func NewDocument(text Text) *Document {
	n := text.Len()
	return &Document{text: text, anchor: n, caret: n, version: 1}
}

// lock starts a method of the document, and unlock ends it: what reads
// the document hears of what it changed once the outermost ends.
func (d *Document) lock() {
	if d.version == 0 {
		d.version = 1 // the zero value is an empty document
	}
	if d.sig == nil {
		d.sig = reactive.NewSignal(uint64(0)).OwnedWrite()
	}
	if d.depth == 0 {
		d.at = d.state()
	}
	d.depth++
}

func (d *Document) unlock() {
	d.depth--
	if d.depth == 0 && d.state() != d.at {
		d.sig.Set(d.sig.Peek() + 1)
	}
}

// track has the binding running follow the document.
func (d *Document) track() {
	if d.sig == nil {
		d.lock()
		d.unlock()
	}
	d.sig.Get()
}

// Text returns the text of the document, which later edits leave as it is.
func (d *Document) Text() Text {
	d.lock()
	d.track()
	defer d.unlock()
	return d.text
}

// Version counts the changes of the document's text.
func (d *Document) Version() uint64 {
	d.lock()
	d.track()
	defer d.unlock()
	return d.version
}

// SetText replaces the text, as when the app opens another note: it is not
// a step of undo, and clears the history. The selection goes to the end.
func (d *Document) SetText(text Text) {
	d.lock()
	defer d.unlock()
	old := d.text.Len()
	d.text = d.identify(text, 0, text.ParagraphCount()-1)
	d.undo, d.redo = nil, nil
	d.coalesce = false
	d.changed(0, old, text.Len())
	n := text.Len()
	d.setSelection(n, n)
}

// Selection returns the selection: anchor is where it started, caret where
// it ends and the caret is, equal for a caret.
func (d *Document) Selection() (anchor, caret int) {
	d.lock()
	d.track()
	defer d.unlock()
	return d.anchor, d.caret
}

// SetSelection selects the runes between anchor and caret, or puts the
// caret at caret when they are equal; the editor scrolls it into view.
func (d *Document) SetSelection(anchor, caret int) {
	d.lock()
	defer d.unlock()
	d.setSelection(anchor, caret)
}

func (d *Document) setSelection(anchor, caret int) {
	n := d.text.Len()
	d.anchor, d.caret = max(0, min(anchor, n)), max(0, min(caret, n))
	if d.anchor == d.caret {
		d.caret = d.text.uncovered(d.caret)
		d.anchor = d.caret
	}
	d.typing, d.typingPara = nil, nil
	d.coalesce = false
	d.selVersion++
}

func (d *Document) span() (int, int) {
	return min(d.anchor, d.caret), max(d.anchor, d.caret)
}

// TypingAttributes returns the attributes typing gets at the caret: those
// a command set at the caret, else those of the character before it (after
// it at the start of a paragraph), or of the first selected character,
// without a link, code or tag at their edges, as NSTextView derives them.
func (d *Document) TypingAttributes() Attributes {
	d.lock()
	d.track()
	defer d.unlock()
	return d.typingAttributes()
}

func (d *Document) typingAttributes() Attributes {
	if d.typing != nil {
		return *d.typing
	}
	a, z := d.span()
	return typingAttributes(d.text, a, z)
}

// typingAttributes returns the attributes typing gets in place of the runes
// from start to end of t.
func typingAttributes(t Text, start, end int) Attributes {
	if start < end {
		a := t.AttributesAt(start)
		a.Attachment = nil
		return a
	}
	ps, _ := t.ParagraphRange(start)
	if start == ps {
		return t.AttributesAt(start).extending()
	}
	before, after := t.AttributesAt(start-1), t.AttributesAt(start)
	if _, pe := t.ParagraphRange(start); start == pe {
		// The newline: a link or code ends with the line, as a selection
		// of whole lines formats newlines too.
		after = Attributes{}
	}
	a := before.extending()
	// What does not extend holds inside: between two runes of a link.
	if before.Link == after.Link {
		a.Link = before.Link
	}
	if before.Code && after.Code {
		a.Code = true
	}
	if before.Tag == after.Tag {
		a.Tag = before.Tag
	}
	return a
}

// SetTypingAttributes sets the attributes the next typed text gets, until
// the caret moves.
func (d *Document) SetTypingAttributes(a Attributes) {
	d.lock()
	defer d.unlock()
	a.Attachment = nil
	d.typing = &a
}

// changed notes that the runes from start to oldEnd became those from start
// to newEnd.
func (d *Document) changed(start, oldEnd, newEnd int) {
	d.version++
	d.log = append(d.log, change{d.version, start, oldEnd, newEnd})
	if len(d.log) > 256 {
		// The editor reloads a text it is too far behind.
		d.log = append(d.log[:0], d.log[len(d.log)-128:]...)
	}
}

// since returns the change from version v to the document's, as one
// region, the changes it is made of in the order they were made, and
// whether the log holds all of it. The changes are the log's, which the
// next change of the document reuses.
func (d *Document) since(v uint64) (change, []change, bool) {
	if v == d.version {
		return change{version: v}, nil, true
	}
	var c change
	from := -1
	for i, l := range d.log {
		if l.version <= v {
			continue
		}
		if from < 0 {
			if l.version != v+1 {
				return change{}, nil, false
			}
			c, from = l, i
			continue
		}
		c = composeChanges(c, l)
	}
	if from < 0 || c.version != d.version {
		return change{}, nil, false
	}
	return c, d.log[from:], true
}

// composeChanges returns the change a then b make together.
func composeChanges(a, b change) change {
	// Map a's new end through b, and b's old end back through a.
	end := a.newEnd
	switch {
	case end > b.start && end < b.oldEnd:
		end = b.newEnd
	case end >= b.oldEnd:
		end += b.newEnd - b.oldEnd
	}
	old := b.oldEnd
	switch {
	case old > a.start && old < a.newEnd:
		old = a.oldEnd
	case old >= a.newEnd:
		old -= a.newEnd - a.oldEnd
	}
	return change{
		version: b.version,
		start:   min(a.start, b.start),
		oldEnd:  max(a.oldEnd, old),
		newEnd:  max(end, b.newEnd),
	}
}

// Edit changes a document as one step of undo, in
// Document.Edit. Offsets are into the text as the edit's changes
// so far left it, and the selection follows them.
type Edit struct {
	d    *Document
	step *undoStep
}

// Name names the step of undo the edit makes, as an Edit menu shows it:
// "Undo " + Document.UndoName(), as NSUndoManager's action names do. The
// editor names the steps it makes itself, in the app's language (Typing,
// Paste, Format, …).
//
//	doc.Edit(func(e *richtext.Edit) {
//		e.Name("Insert Signature")
//		e.ReplaceString(n, n, signature, richtext.Attributes{})
//	})
func (e *Edit) Name(name string) { e.step.name = name }

// Text returns the text as the edit's changes so far left it.
func (e *Edit) Text() Text { return e.d.text }

// Selection returns the selection as the edit's changes so far moved it.
func (e *Edit) Selection() (anchor, caret int) { return e.d.anchor, e.d.caret }

// Select selects the runes between anchor and caret.
func (e *Edit) Select(anchor, caret int) { e.d.setSelection(anchor, caret) }

// Replace replaces the runes from start to end with text.
func (e *Edit) Replace(start, end int, text Text) {
	n := e.d.text.Len()
	start, end = max(0, min(start, end, n)), max(0, min(max(start, end), n))
	e.d.apply(e.step, start, end-start, text.Len(), e.d.text.Replace(start, end, text))
}

// MoveParagraphs moves paragraphs [first, end) before the original paragraph
// at before, or to the end when before is the paragraph count. It preserves
// paragraph styles, IDs and runs. Invalid ranges and destinations within or
// adjacent to the source do nothing.
func (e *Edit) MoveParagraphs(first, end, before int) {
	t := e.d.text
	count := t.ParagraphCount()
	if first < 0 || first >= end || end > count || before < 0 || before > count || (before >= first && before <= end) {
		return
	}
	head, rest := t.splitParagraphs(first)
	moving, tail := rest.splitParagraphs(end - first)
	remaining := joinParagraphs(head, tail)
	cut := t.paraStart(first)
	if end == count {
		cut-- // the last block takes its preceding newline
	}
	if before > end {
		before -= end - first
	}
	insert := remaining.paraStart(before)
	left, right := remaining.splitParagraphs(before)
	moved := joinParagraphs(joinParagraphs(left, moving), right)
	size := t.Len() - remaining.Len()
	moved.blocks = t.blocks
	if t.blocks > 0 {
		remaining.blocks = t.blocks - countBlocksIn(t.seq(), first, end-1)
	}
	// Two changes let the view follow its scroll anchor through the move.
	e.d.apply(e.step, cut, size, 0, remaining)
	e.d.apply(e.step, insert, 0, size, moved)
}

// ReplaceString replaces the runes from start to end with s, which takes
// attributes a.
func (e *Edit) ReplaceString(start, end int, s string, a Attributes) {
	n := e.d.text.Len()
	start, end = max(0, min(start, end, n)), max(0, min(max(start, end), n))
	t := e.d.text.ReplaceString(start, end, s, a)
	e.d.apply(e.step, start, end-start, t.Len()-n+end-start, t)
}

// Format changes the attributes of the runes from start to end.
func (e *Edit) Format(start, end int, fn func(a *Attributes)) {
	n := e.d.text.Len()
	start, end = max(0, min(start, end, n)), max(0, min(max(start, end), n))
	t := e.d.text.Format(start, end, fn)
	if !t.Same(e.d.text) {
		e.d.apply(e.step, start, end-start, end-start, t)
	}
}

// FormatParagraphs changes the styles of the paragraphs from the one
// holding start to the one holding end (see Text.FormatParagraphs).
func (e *Edit) FormatParagraphs(start, end int, fn func(p *ParagraphStyle)) {
	t := e.d.text
	pa, pz := t.paragraphSpan(start, end)
	a := t.paraStart(pa)
	z := t.paraStart(pz) + seqAt(t.seq(), pz).n
	if f := t.FormatParagraphs(start, end, fn); !f.Same(t) {
		e.d.apply(e.step, a, z-a, z-a, f)
	}
}

// apply makes t, in which the runes from start to start+removed of the text
// are now start to start+inserted, the document's text, as part of step.
func (d *Document) apply(step *undoStep, start, removed, inserted int, t Text) {
	t = d.identify(t, t.paraAt(start), t.paraAt(start+inserted))
	formatted := t.text == d.text.text // the text is the same: only formats changed
	d.text = t
	if step != nil {
		part := change{start: start, oldEnd: start + removed, newEnd: start + inserted}
		if step.start < 0 {
			step.start, step.oldEnd, step.newEnd = part.start, part.oldEnd, part.newEnd
			step.parts = []change{part}
		} else {
			c := composeChanges(change{start: step.start, oldEnd: step.oldEnd, newEnd: step.newEnd}, part)
			step.start, step.oldEnd, step.newEnd = c.start, c.oldEnd, c.newEnd
			if step.parts != nil && len(step.parts) < maxUndoParts {
				step.parts = append(step.parts, part)
			} else {
				step.parts = nil
			}
		}
		step.after = t
	}
	d.changed(start, start+removed, start+inserted)
	if formatted {
		return
	}
	a, z := d.span()
	if a == z {
		a = mapPosition(a, start, removed, inserted, false)
		z = a
	} else {
		a, z = mapPosition(a, start, removed, inserted, false), mapPosition(z, start, removed, inserted, true)
	}
	if d.caret >= d.anchor {
		d.anchor, d.caret = a, z
	} else {
		d.anchor, d.caret = z, a
	}
	d.typing, d.typingPara = nil, nil
}

// replaceImported applies an external, localized edit without adding a
// second undo stream to the document. Layout consumers see an ordinary change
// range and selections move with it. The history of undo and redo, whose texts
// the edit makes stale, is cleared.
func (d *Document) replaceImported(start, end int, text Text, separatorBefore bool) {
	d.lock()
	defer d.unlock()
	n := d.text.Len()
	start, end = max(0, min(start, end, n)), max(0, min(max(start, end), n))
	// Imported chunks are complete external paragraphs, not caret edits.
	// Split at the paragraph boundaries, preserving the untouched sequence
	// and its formatting instead of merging runs across a rune selection.
	first, last := d.text.paraAt(start), d.text.paraAt(end)
	// A range that starts at the end of a paragraph starts with the separator
	// after it, so the paragraph stays. Without a paragraph before the range
	// there is no such separator: an empty first paragraph is in the range,
	// not before it, though its end is also the range's start.
	if separatorBefore && start == d.text.paraStart(first)+seqAt(d.text.seq(), first).n {
		first++
	}
	if end == d.text.paraStart(last)+seqAt(d.text.seq(), last).n {
		last++
	}
	prefix, _ := d.text.splitParagraphs(first)
	_, suffix := d.text.splitParagraphs(last)
	combined := joinParagraphs(joinParagraphs(prefix, text), suffix)
	// The imported blocks of code, and those after them, stand apart from
	// the ones now above them.
	for _, i := range [2]int{first, first + text.ParagraphCount()} {
		if i > 0 && i < combined.ParagraphCount() && (i > first || text.paras != nil) {
			prev := combined.ParagraphStyleAt(combined.paraStart(i) - 1)
			combined = combined.alignCode(i, &prev)
		} else if i == 0 {
			combined = combined.alignCode(0, nil)
		}
	}
	// The splice restores the separator before the suffix, which lies
	// outside the imported range. Use the net length change for the journal.
	removed := end - start
	d.apply(nil, start, removed, removed+combined.Len()-n, combined)
	// A step of undo holds whole texts, from before and after its edit. With
	// text imported since, they no longer say what the document was: undo would
	// put back a text the imported edit never saw and tell the editors of a
	// region that does not match it. The history ends here, as for SetText.
	clear(d.undo)
	clear(d.redo)
	d.undo, d.redo = nil, nil
	d.coalesce = false
}

// DressAttachments has fn give the attachments of the text what they show, as
// pictures that were read since: it returns the attachment to put in at's
// place, or at to leave it. It is no edit: it makes no step of undo and leaves
// those there are, whose texts are dressed too, so that undoing what was typed
// before a picture came keeps the picture. fn is called once for each
// attachment, and must not change at itself.
func (d *Document) DressAttachments(fn func(at *Attachment) *Attachment) {
	d.lock()
	defer d.unlock()
	dressed := map[*Attachment]*Attachment{}
	dress := func(at *Attachment) *Attachment {
		to, ok := dressed[at]
		if !ok {
			if to = fn(at); to == nil {
				to = at
			}
			dressed[at] = to
		}
		return to
	}
	text, at := d.text.dressAttachments(dress)
	if len(at) > 0 {
		d.text = text
		if len(at) > 64 {
			// One region: the log is for the editor to follow edits by.
			at = [][2]int{{at[0][0], at[len(at)-1][1]}}
		}
		for _, r := range at {
			d.changed(r[0], r[1], r[1])
		}
	}
	// A step's text after it is mostly the next one's before it.
	was, now := d.text, d.text
	redo := func(t *Text) {
		if !t.Same(was) {
			was = *t
			now, _ = t.dressAttachments(dress)
		}
		*t = now
	}
	for _, steps := range [][]undoStep{d.undo, d.redo} {
		for i := range steps {
			redo(&steps[i].before)
			redo(&steps[i].after)
		}
	}
}

// dressAttachments returns t with the attachments fn gives in place of its own,
// and the runes of those that are others.
func (t Text) dressAttachments(fn func(at *Attachment) *Attachment) (Text, [][2]int) {
	var at [][2]int
	type para struct {
		i int
		p richPara
	}
	var changed []para
	start := 0
	seqEach(t.seq(), 0, func(i int, p *richPara) bool {
		var runs []attrRun
		pos, k := start, 0
		for r := range eachRun(p.runs) {
			if a := r.a.Attachment; a != nil {
				if to := fn(a); to != a {
					if runs == nil {
						for q := range eachRun(p.runs) {
							runs = append(runs, *q)
						}
					}
					runs[k].a.Attachment = to
					at = append(at, [2]int{pos, pos + r.n})
				}
			}
			pos += r.n
			k++
		}
		if runs != nil {
			q := *p
			q.runs = seqBuild(runs)
			changed = append(changed, para{i, q})
		}
		start += p.n + 1
		return true
	})
	for _, c := range changed {
		t.blocks += countBlocks([]richPara{c.p}) - countBlocksIn(t.seq(), c.i, c.i)
		t.paras = seqSet(t.seq(), c.i, c.p)
	}
	return t, at
}

// mapPosition returns where p goes as the runes from start to
// start+removed become inserted others, as AttributedString tracks indices:
// a caret or the start of a range where text is inserted goes after it,
// the end of a range does not grow, and what was replaced collapses to
// its edges.
func mapPosition(p, start, removed, inserted int, upper bool) int {
	end := start + removed
	switch {
	case p < start:
		return p
	case removed == 0 && p == start:
		if upper {
			return p
		}
		return p + inserted
	case p < end:
		if upper {
			return start + inserted
		}
		return start
	}
	return p + inserted - removed
}

// Edit changes the document with fn, as one step of undo, which undoing
// takes back whole with the selection before it:
//
//	doc.Edit(func(e *richtext.Edit) {
//		e.ReplaceString(0, 0, "Dear Ann,\n", richtext.Attributes{})
//		e.Format(0, 8, func(a *richtext.Attributes) { a.Italic = true })
//	})
func (d *Document) Edit(fn func(e *Edit)) {
	d.lock()
	defer d.unlock()
	d.edit(false, fn)
}

// clock is the time typing's steps of undo are joined by: the wall
// clock's, or a test's.
var clock = time.Now

// edit runs fn as a step of undo, joined to the last one when join is set
// and the last edit was typing a moment ago.
func (d *Document) edit(join bool, fn func(e *Edit)) {
	now := clock()
	var step *undoStep
	joinLast := d.join
	d.join = false
	if len(d.undo) > 0 && (joinLast || join && d.coalesce && now.Sub(d.lastEdit) < time.Second) {
		step = &d.undo[len(d.undo)-1]
	} else {
		d.undo = append(d.undo, undoStep{before: d.text, after: d.text, selBefore: [2]int{d.anchor, d.caret}, start: -1})
		if d.step != "" {
			d.undo[len(d.undo)-1].name = l10n.UndoStep(d.step)
		}
		step = &d.undo[len(d.undo)-1]
	}
	edit := &Edit{d: d, step: step}
	fn(edit)
	edit.headTables()
	if step.start < 0 {
		// Nothing changed.
		d.undo = d.undo[:len(d.undo)-1]
		return
	}
	if len(d.undo) > 200 {
		d.undo[0] = undoStep{}
		d.undo = d.undo[1:]
	}
	step.selAfter = [2]int{d.anchor, d.caret}
	clear(d.redo)
	d.redo = d.redo[:0]
	d.coalesce = join
	d.lastEdit = now
}

// headTables makes the first row of a table its header where the edit took the
// header away, or brought rows without it: a table of Markdown has one, and
// the file would read back with an empty row more.
func (e *Edit) headTables() {
	if e.step.start < 0 {
		return
	}
	t := e.d.text
	last := t.ParagraphCount() - 1
	p, q := t.paraAt(e.step.start), t.paraAt(min(e.step.newEnd, t.Len()))
	for _, i := range []int{p, p + 1, q, q + 1} {
		if i > last {
			continue
		}
		st := seqAt(e.d.text.seq(), i).style
		if st.Row != BodyRow || st.HTMLTable != NotHTMLTable || i > 0 && seqAt(e.d.text.seq(), i-1).style.Row != NoRow {
			continue
		}
		at := e.d.text.paraStart(i)
		e.FormatParagraphs(at, at, func(s *ParagraphStyle) { s.Row = HeaderRow })
	}
}

// IdentifyParagraphs has newID give an ID (ParagraphStyle.ID) to each
// paragraph without one: those of the text now and of SetText, and those
// edits make, as a paragraph split or text pasted, in the step of undo
// that makes them, so that undo and redo bring them back with their IDs,
// and the app finds every paragraph by its ID when it saves:
//
//	doc := richtext.NewDocument(chapter)
//	doc.IdentifyParagraphs(func() string { return rand.Text() })
//
// Call it before the document is edited: the steps of undo before it keep
// their texts. newID runs with the document locked, so it must not call
// the document's methods. nil stops naming paragraphs.
func (d *Document) IdentifyParagraphs(newID func() string) {
	d.lock()
	defer d.unlock()
	d.newID = newID
	if t := d.identify(d.text, 0, d.text.ParagraphCount()-1); !t.Same(d.text) {
		d.text = t
		n := t.Len()
		d.changed(0, n, n)
	}
}

// identify returns t with the paragraphs from pa to pz that have no ID
// given one, when the document names paragraphs.
func (d *Document) identify(t Text, pa, pz int) Text {
	if d.newID == nil {
		return t
	}
	return t.formatParas(pa, pz, func(p *ParagraphStyle) {
		if p.ID == "" {
			p.ID = d.newID()
		}
	})
}

// CanUndo and CanRedo report whether there is a step to undo or redo.
func (d *Document) CanUndo() bool {
	d.lock()
	d.track()
	defer d.unlock()
	return len(d.undo) > 0
}

func (d *Document) CanRedo() bool {
	d.lock()
	d.track()
	defer d.unlock()
	return len(d.redo) > 0
}

// UndoName and RedoName return the name of the step Undo and Redo would
// take (Edit.Name, the editor's own), "" when there is none or it has no
// name.
func (d *Document) UndoName() string {
	d.lock()
	d.track()
	defer d.unlock()
	if n := len(d.undo); n > 0 {
		return d.undo[n-1].name
	}
	return ""
}

func (d *Document) RedoName() string {
	d.lock()
	d.track()
	defer d.unlock()
	if n := len(d.redo); n > 0 {
		return d.redo[n-1].name
	}
	return ""
}

// naming has the steps of undo the edits make until the returned func runs
// named step, as l10n's undoStep selects it, unless one names them
// already; the document is locked or the caller is the editor.
func (d *Document) naming(step string) (done func()) {
	old := d.step
	if old == "" {
		d.step = step
	}
	return func() { d.step = old }
}

// Undo takes back the last step of undo, and Redo the last step undone,
// restoring the text, its attributes and the selection.
func (d *Document) Undo() {
	d.lock()
	defer d.unlock()
	d.takeBack(false)
}

func (d *Document) Redo() {
	d.lock()
	defer d.unlock()
	d.takeBack(true)
}

func (d *Document) takeBack(redo bool) {
	from, to := &d.undo, &d.redo
	if redo {
		from, to = to, from
	}
	n := len(*from)
	if n == 0 {
		return
	}
	s := (*from)[n-1]
	(*from)[n-1] = undoStep{}
	*from = (*from)[:n-1]
	switch {
	case redo:
		d.text = s.after
		for _, p := range s.parts {
			d.changed(p.start, p.oldEnd, p.newEnd)
		}
		if s.parts == nil {
			d.changed(s.start, s.oldEnd, s.newEnd)
		}
		d.setSelection(s.selAfter[0], s.selAfter[1])
	default:
		// The parts taken back from the last.
		d.text = s.before
		for i := len(s.parts) - 1; i >= 0; i-- {
			p := s.parts[i]
			d.changed(p.start, p.newEnd, p.oldEnd)
		}
		if s.parts == nil {
			d.changed(s.start, s.newEnd, s.oldEnd)
		}
		d.setSelection(s.selBefore[0], s.selBefore[1])
	}
	*to = append(*to, s)
}

// BreakUndoCoalescing ends the step typing adds to, as at a save, so that
// what is typed next undoes on its own.
func (d *Document) BreakUndoCoalescing() {
	d.lock()
	defer d.unlock()
	d.coalesce = false
}
