package editor

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Symbol is a named part of a document: a heading, a function or a type,
// as an outline lists and GoToSymbol finds. The app gives the editor
// the State's Symbols, as its SemanticTokens.
type Symbol struct {
	// Name is what the symbol is called, which the text typed matches.
	Name string
	// Start is where the symbol begins, and End where it ends: its whole
	// body, as a function's.
	Start, End int
}

// symbols is the bar going to a symbol: the symbols fuzzy matched to
// their names as one is typed, as VS Code's go to symbol.
type symbols struct {
	open, focus bool
	text        string
	matches     []Symbol
	chosen      int // the index in matches the arrows chose
	gen         int // counts the searches, for the list to follow
}

func (s *symbols) show(ed *editor) {
	s.open, s.focus = true, true
	s.text = ""
	s.search(ed)
}

func (s *symbols) close(ed *editor) {
	s.open = false
	s.matches = nil
	ed.refocus = true
}

// search finds the symbols the text typed matches, best first: every
// symbol, in the order of the text, while the text is empty.
func (s *symbols) search(ed *editor) {
	s.matches = fuzzyBest(ed.o.symbols, s.text, func(sym Symbol) string { return sym.Name })
	s.chosen = 0
	s.gen++
}

// step moves the choice by d, wrapping around the matches, as the
// completions' do.
func (s *symbols) step(d int) {
	if n := len(s.matches); n > 0 {
		s.chosen = (s.chosen + d + n) % n
	}
}

// SymbolBar is an editor's bar going to a symbol, as RenderSymbols
// builds it: the symbols of the State's Symbols fuzzy matched to the
// text typed, and the one chosen, which Enter or a click goes to.
type SymbolBar struct {
	c  *ui.Context
	ed *editor
}

// Text is the text of the bar's field, to bind an input to, with Input.
func (s *SymbolBar) Text() *ui.Signal[string] { return s.ed.parts.symText }

// Input makes in the bar's field: it takes the focus as the bar opens,
// the arrows choose a symbol, Enter goes to the one chosen, and Escape
// closes the bar back to the editor. It returns in.
func (s *SymbolBar) Input(in *ui.TextInputElement) *ui.TextInputElement {
	ed := s.ed
	ed.parts.symIn = in
	in.OnKey(func(k ui.KeyEvent) bool {
		return ed.listKey(k, ed.symbols.step, s.Close)
	})
	return in.OnSubmit(func() { s.Choose(ed.symbols.chosen) })
}

// Updates changes as the symbols matched do: a list built from Items
// follows it (ui.Dynamic).
func (s *SymbolBar) Updates() *ui.Signal[int] { return s.ed.parts.symGen }

// Items are the symbols shown, best first: those the text typed
// matches, or every symbol in the order of the text while it is empty.
func (s *SymbolBar) Items() []Symbol { return slices.Clone(s.ed.symbols.matches) }

// Selected is the index in Items of the symbol chosen.
func (s *SymbolBar) Selected() *ui.Signal[int] { return s.ed.parts.symSel }

// Name is the name of the symbol i of Items, and Range where it is in
// the text.
func (s *SymbolBar) Name(i int) string { return s.ed.symbols.matches[i].Name }

func (s *SymbolBar) Range(i int) (start, end int) {
	sym := s.ed.symbols.matches[i]
	return sym.Start, sym.End
}

// Item makes the row of the symbol i of Items: checked while chosen,
// scrolled into view as the arrows choose it, and going to it when
// clicked. Style it and build its content as the row of a list.
func (s *SymbolBar) Item(i int) ui.Element {
	return listRow(s.Name(i), i, s.Selected(), func() { s.Choose(i) })
}

// Choose goes to the symbol i of Items and closes the bar; Close closes
// it without going to one.
func (s *SymbolBar) Choose(i int) {
	ed := s.ed
	if i < 0 || i >= len(ed.symbols.matches) {
		return
	}
	target := ed.symbols.matches[i]
	ed.symbols.close(ed)
	ed.sync()
	off := min(max(0, target.Start), ed.view.text.Len())
	ed.setSels([]sel{ed.newSel(off, off)}, revealCenter)
	ed.askRevealNow(off)
	ed.update()
}

func (s *SymbolBar) Close() {
	s.ed.symbols.close(s.ed)
	s.ed.update()
}

// Font is the editor's font, LineHeight the height of its lines, and
// Theme its colors, to show the symbols as the completions show theirs.
func (s *SymbolBar) Font() Font          { return s.ed.view.font }
func (s *SymbolBar) LineHeight() float32 { return s.ed.view.lineHeight }
func (s *SymbolBar) Theme() *Theme       { return s.ed.theme }

// DefaultSymbols fills bar with the editor's own bar going to a symbol,
// as VS Code's: the field matching symbols as one types, and the list of
// them below it, nine rows high.
func DefaultSymbols(bar ui.Element, s *SymbolBar) {
	tx := s.ed.texts
	font, lh := s.Font(), s.LineHeight()
	bar.Style(partPanel, style.Width(320))
	s.Input(ui.TextInput(s.Text()).Placeholder(tx.GoToSymbol())).Label(tx.GoToSymbol()).Style(partField, style.Width(style.Fill))
	updates := s.Updates()
	ui.ScrollView().Style(style.MaxHeight(lh*9 + 18)).Children(func() {
		ui.Dynamic(func() {
			updates.Get()
			ui.Untrack(func() struct{} {
				for i := range min(len(s.ed.symbols.matches), maxListRows) {
					name := s.Name(i)
					s.Item(i).Style(listRowStyle(lh)).Children(func() {
						ui.Text(name).Style(style.Font(font.Family), style.FontSize(font.Size), style.NoWrap(true))
					})
				}
				return struct{}{}
			})
		})
	})
}
