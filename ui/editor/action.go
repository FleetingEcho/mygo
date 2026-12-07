package editor

import (
	"slices"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// CodeAction is something done to the text to fix or change it: a quick
// fix of a diagnostic, or an organize imports, as a language server
// offers. The app gives them with ShowCodeActions.
type CodeAction struct {
	// Title is what the action is called, which the menu lists.
	Title string
	// Edits are what it does to the text: every change together, undone
	// as one step (ApplyEdits).
	Edits []Edit
}

// CodeActionRequest asks what can be done to the text at Offset, as the
// command CodeActions runs.
type CodeActionRequest struct {
	Offset  int
	Version uint64
}

// RenameRequest asks about renaming: with NewName empty, what the caret
// is on to rename, which ShowRename answers; with it, what to rename it
// to, whose edits the app applies with ApplyEdits.
type RenameRequest struct {
	Offset  int
	Version uint64
	// Start and End are the range being renamed, and OldName the text
	// there, as ShowRename gave them. NewName is what the bar typed.
	Start, End int
	OldName    string
	NewName    string
}

// codeActions is the menu of what can be done to the text at the caret.
type codeActions struct {
	shown   bool
	actions []CodeAction
	at      int // where the menu sits
	chosen  int // the index in actions the arrows chose
	gen     int // counts the menus shown
}

func (a *codeActions) close() {
	a.shown = false
	a.actions = nil
}

// step moves the choice by d, wrapping around the actions, as the
// completions' do.
func (a *codeActions) step(d int) {
	if n := len(a.actions); n > 0 {
		a.chosen = (a.chosen + d + n) % n
	}
}

// acting reports whether the menu of code actions is open, closing it
// when the caret moves, as completing does.
func (ed *editor) acting() bool {
	a := &ed.actions
	if p := ed.primary(); a.shown && p.head != a.at {
		a.close()
	}
	return a.shown
}

// acceptAction makes the edits of the action the menu chose.
func (ed *editor) acceptAction() bool {
	a := &ed.actions
	if !a.shown || a.chosen < 0 || a.chosen >= len(a.actions) {
		return false
	}
	act := a.actions[a.chosen]
	a.close()
	return ed.applyEdits(act.Edits)
}

// renameBar is the bar renaming the name it holds: the text typed in
// its field goes to OnRename as it is submitted.
type renameBar struct {
	open, focus bool
	start, end  int
	oldName     string
	text        string
}

func (r *renameBar) show(start, end int, oldName string) {
	r.open, r.focus = true, true
	r.start, r.end, r.oldName = start, end, oldName
	r.text = oldName
}

func (r *renameBar) close(ed *editor) {
	r.open = false
	ed.refocus = true
}

// submit asks the app to rename the name to what the bar typed.
func (r *renameBar) submit(ed *editor) {
	r.open = false
	ed.refocus = true
	if ed.o.onRename == nil {
		return
	}
	ed.o.onRename(RenameRequest{
		Offset: ed.primary().head, Version: ed.view.version,
		Start: r.start, End: r.end, OldName: r.oldName, NewName: r.text,
	})
}

// ApplyEdits makes the edits of a code action or a rename together, as
// one step of undo: the range each replaces, and what replaces it. It
// reports whether they did.
func (st *State) ApplyEdits(edits []Edit) bool {
	st.ensure()
	return st.ed.retry(func() bool { return st.ed.applyEdits(edits) })
}

// applyEdits makes edits the app gave, in the order of the text.
func (ed *editor) applyEdits(edits []Edit) bool {
	if len(edits) == 0 || ed.o.readOnly {
		return false
	}
	all := slices.Clone(edits)
	sortEdits(all)
	return ed.apply(all, editOther, nil)
}

// sortEdits orders edits as the text goes. One of no range at an offset
// goes before one of a range there: an import added where a completion
// replaces lands above it.
func sortEdits(edits []Edit) {
	slices.SortStableFunc(edits, func(a, b Edit) int {
		if a.Start != b.Start {
			return a.Start - b.Start
		}
		return a.End - b.End
	})
}

// ShowCodeActions shows what can be done to the text, as a menu at the
// caret, as asked by a CodeActionRequest. One chosen makes its edits.
func (st *State) ShowCodeActions(actions []CodeAction) {
	st.ensure()
	st.ed.sync()
	a := &st.ed.actions
	a.shown = len(actions) > 0
	a.actions = slices.Clone(actions)
	a.at = st.ed.primary().head
	a.chosen = 0
	a.gen++
	st.ed.update()
}

// ShowRename renames the name from start to end: the bar types over
// oldName, and OnRename is asked with the new name as it is submitted.
func (st *State) ShowRename(start, end int, oldName string) {
	st.ensure()
	st.ed.sync()
	st.ed.rename.show(start, end, oldName)
	st.ed.update()
}

// requestCodeActions asks the app what can be done at the newest caret.
func (ed *editor) requestCodeActions() bool {
	if ed.o.onCodeActions == nil {
		return false
	}
	ed.o.onCodeActions(CodeActionRequest{Offset: ed.primary().head, Version: ed.view.version})
	return true
}

// requestRename asks the app what the newest caret is on to rename, or,
// without an app to ask, selects every occurrence of the word at the
// caret, which typing renames at once.
func (ed *editor) requestRename() bool {
	if ed.o.onRename == nil {
		a, z := wordAt(ed.view.text, ed.primary().head, ed.wordChars())
		if a >= z {
			return false
		}
		ed.setSels([]sel{ed.newSel(a, z)}, revealFit)
		return ed.selectAllMatches()
	}
	ed.o.onRename(RenameRequest{Offset: ed.primary().head, Version: ed.view.version})
	return true
}

// ActionMenu is an editor's menu of what can be done to the text at the
// caret, as RenderActions builds it: the CodeActions the app gave, and
// the one chosen, which Enter or a click makes the edits of.
type ActionMenu struct {
	c  *ui.Context
	ed *editor
}

// Items are the actions shown.
func (m *ActionMenu) Items() []CodeAction { return slices.Clone(m.ed.actions.actions) }

// Selected is the index in Items of the action chosen.
func (m *ActionMenu) Selected() *ui.Signal[int] { return m.ed.parts.actSel }

// Title is what the action i of Items is called.
func (m *ActionMenu) Title(i int) string { return m.ed.actions.actions[i].Title }

// Item makes the row of the action i of Items: checked while chosen,
// scrolled into view as the arrows choose it, and making it when
// clicked. Style it and build its content as the row of a list.
func (m *ActionMenu) Item(i int) ui.Element {
	return listRow(m.Title(i), i, m.Selected(), func() { m.Choose(i) })
}

// Choose makes the edits of the action i of Items and closes the menu;
// Close closes it without making one.
func (m *ActionMenu) Choose(i int) {
	ed := m.ed
	if i >= 0 && i < len(ed.actions.actions) {
		ed.actions.chosen = i
		ed.retry(func() bool { return ed.acceptAction() })
		ed.refocus = true
		ed.update()
	}
}

func (m *ActionMenu) Close() {
	m.ed.actions.close()
	m.ed.update()
}

// Font is the editor's font, LineHeight the height of its lines, and
// Theme its colors, to show the actions as the completions show theirs.
func (m *ActionMenu) Font() Font          { return m.ed.view.font }
func (m *ActionMenu) LineHeight() float32 { return m.ed.view.lineHeight }
func (m *ActionMenu) Theme() *Theme       { return m.ed.theme }

// DefaultCodeActions fills panel with the editor's own menu of what can
// be done: the title of each action, nine rows high.
func DefaultCodeActions(panel ui.Element, m *ActionMenu) {
	font, lh := m.Font(), m.LineHeight()
	panel.Style(style.Padding(4), style.MinWidth(160), style.MaxWidth(600))
	ui.ScrollView().Style(style.MaxHeight(lh*9 + 18)).Children(func() {
		for i := range min(len(m.ed.actions.actions), maxListRows) {
			title := m.Title(i)
			m.Item(i).Style(listRowStyle(lh)).Children(func() {
				ui.Text(title).Style(style.Font(font.Family), style.FontSize(font.Size), style.NoWrap(true))
			})
		}
	})
}

// RenameBar is an editor's bar renaming a name, as RenderRename builds
// it: the new name typed over the old, which OnRename is asked about as
// the bar is submitted.
type RenameBar struct {
	c  *ui.Context
	ed *editor
}

// Text is the text of the bar's field, to bind an input to, with Input.
func (b *RenameBar) Text() *ui.Signal[string] { return b.ed.parts.renameText }

// OldName is the name being renamed, and Range where it is in the text.
func (b *RenameBar) OldName() string { return b.ed.rename.oldName }

func (b *RenameBar) Range() (start, end int) { return b.ed.rename.start, b.ed.rename.end }

// Input makes in the bar's field: it takes the focus with the old name
// selected as the bar opens, Enter asks for the name typed, and Escape
// closes the bar. It returns in.
func (b *RenameBar) Input(in *ui.TextInputElement) *ui.TextInputElement {
	ed := b.ed
	ed.parts.renameIn = in
	return in.OnSubmit(func() {
		ed.rename.text = ed.parts.renameText.Peek()
		ed.rename.submit(ed)
		ed.update()
	})
}

func (b *RenameBar) Close() {
	b.ed.rename.close(b.ed)
	b.ed.update()
}

// selectAll selects the whole of a field holding s.
func selectAll(in *ui.TextInputElement, s string) { in.SetTextSelection(0, utf8.RuneCountInString(s)) }

// DefaultRename fills bar with the editor's own rename bar: the field of
// the new name.
func DefaultRename(bar ui.Element, b *RenameBar) {
	tx := b.ed.texts
	bar.Style(partPanel)
	b.Input(ui.TextInput(b.Text()).Placeholder(tx.RenameTo())).Label(tx.Rename()).Style(partField)
}
