package editor

import (
	"slices"
	"strings"
	"unicode"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// palette is the bar running a command chosen from all of them: the
// commands fuzzy matched to their names as one is typed, as Zed's
// command palette.
type palette struct {
	open, focus bool
	text        string
	matches     []Command
	chosen      int // the index in matches the arrows chose
	gen         int // counts the searches, for the list to follow
}

func (p *palette) show() {
	p.open, p.focus = true, true
	p.text = ""
	p.search()
}

func (p *palette) close(ed *editor) {
	p.open = false
	p.matches = nil
	ed.refocus = true
}

// search finds the commands the text typed matches, best first: every
// command, in their order, while the text is empty.
func (p *palette) search() {
	var all []Command
	for c := Command(1); c < commandCount; c++ {
		all = append(all, c)
	}
	p.matches = fuzzyBest(all, p.text, Command.String)
	p.chosen = 0
	p.gen++
}

// step moves the choice by d, wrapping around the matches, as the
// completions' do.
func (p *palette) step(d int) {
	if n := len(p.matches); n > 0 {
		p.chosen = (p.chosen + d + n) % n
	}
}

// fuzzyBest returns the items whose name query matches, best first, in
// their order while the query is empty.
func fuzzyBest[T any](items []T, query string, name func(T) string) []T {
	type hit struct {
		item  T
		score int
	}
	var hits []hit
	for _, it := range items {
		if s, ok := fuzzyScore(name(it), query); ok {
			hits = append(hits, hit{it, s})
		}
	}
	if query != "" {
		slices.SortStableFunc(hits, func(a, b hit) int { return b.score - a.score })
	}
	out := make([]T, len(hits))
	for i, h := range hits {
		out[i] = h.item
	}
	return out
}

// PaletteBar is an editor's command palette, as RenderPalette builds it:
// every command of the editor, fuzzy matched to the text typed, and the
// one chosen, which Enter or a click runs.
type PaletteBar struct {
	c  *ui.Context
	ed *editor
}

// Text is the text of the bar's field, to bind an input to, with Input.
func (p *PaletteBar) Text() *ui.Signal[string] { return p.ed.parts.palText }

// Input makes in the bar's field: it takes the focus as the bar opens,
// the arrows choose a command, Enter runs the one chosen, and Escape
// closes the bar back to the editor. It returns in.
func (p *PaletteBar) Input(in *ui.TextInputElement) *ui.TextInputElement {
	ed := p.ed
	ed.parts.palIn = in
	in.OnKey(func(k ui.KeyEvent) bool {
		return ed.listKey(k, ed.palette.step, p.Close)
	})
	return in.OnSubmit(func() { p.Choose(ed.palette.chosen) })
}

// Updates changes as the commands matched do: a list built from Items
// follows it (ui.Dynamic).
func (p *PaletteBar) Updates() *ui.Signal[int] { return p.ed.parts.palGen }

// Items are the commands shown, best first: those the text typed
// matches, or every command in its order while the text is empty.
func (p *PaletteBar) Items() []Command { return slices.Clone(p.ed.palette.matches) }

// Selected is the index in Items of the command chosen.
func (p *PaletteBar) Selected() *ui.Signal[int] { return p.ed.parts.palSel }

// Command is the command of Items at i, and Name its name as the palette
// lists it, as "Next diagnostic" for nextDiagnostic.
func (p *PaletteBar) Command(i int) Command { return p.ed.palette.matches[i] }

func (p *PaletteBar) Name(i int) string { return commandTitle(p.Command(i)) }

// Shortcut is the key that runs the command, as menus show it, or "" for
// none. The app's bindings come before the editor's own.
func (p *PaletteBar) Shortcut(i int) string {
	cmd := p.Command(i)
	for _, list := range [][]Binding{p.ed.o.bindings, defaultCodeBindings()} {
		for _, b := range list {
			if b.Command != cmd {
				continue
			}
			text := ui.ShortcutText(b.Mods, b.Key)
			if b.ThenKey != 0 {
				text += " " + ui.ShortcutText(b.ThenMods, b.ThenKey)
			}
			return text
		}
	}
	return ""
}

// Item makes the row of the command i of Items: checked while chosen,
// scrolled into view as the arrows choose it, and running it when
// clicked. Style it and build its content as the row of a list.
func (p *PaletteBar) Item(i int) ui.Element {
	return listRow(p.Name(i), i, p.Selected(), func() { p.Choose(i) })
}

// Choose runs the command i of Items and closes the bar; Close closes it
// without running one.
func (p *PaletteBar) Choose(i int) {
	ed := p.ed
	if i < 0 || i >= len(ed.palette.matches) {
		return
	}
	cmd := ed.palette.matches[i]
	ed.palette.close(ed)
	ed.retry(func() bool { return ed.run(cmd) })
	ed.update()
}

func (p *PaletteBar) Close() {
	p.ed.palette.close(p.ed)
	p.ed.update()
}

// Font is the editor's font, LineHeight the height of its lines, and
// Theme its colors, to show the commands as the completions show theirs.
func (p *PaletteBar) Font() Font          { return p.ed.view.font }
func (p *PaletteBar) LineHeight() float32 { return p.ed.view.lineHeight }
func (p *PaletteBar) Theme() *Theme       { return p.ed.theme }

// commandTitle writes a command's name as the palette lists it, as
// "Next diagnostic" for nextDiagnostic.
func commandTitle(c Command) string {
	var b strings.Builder
	for i, r := range c.String() {
		if i > 0 && unicode.IsUpper(r) {
			b.WriteByte(' ')
		}
		if i == 0 {
			r = unicode.ToUpper(r)
		} else {
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

// maxListRows is how many rows of a list the default palette, go to
// symbol bar and code actions show.
const maxListRows = 200

// listRow is a row of a list of the editor's parts.
func listRow(label string, i int, sel *ui.Signal[int], choose func()) ui.Element {
	row := ui.Box().Role(ui.RoleListItem).Label(label).Checked(func() bool { return sel.Get() == i }).OnClick(choose)
	ui.Effect(func() {
		if sel.Get() == i {
			ui.Untrack(func() struct{} {
				row.ScrollIntoView(ui.ScrollIntoViewOptions{})
				return struct{}{}
			})
		}
	})
	return row
}

// listKey chooses with the arrows in a part's field, and closes it with
// Escape.
func (ed *editor) listKey(k ui.KeyEvent, step func(int), close func()) bool {
	if k.Mods != 0 {
		return false
	}
	switch k.Key {
	case ui.KeyDown:
		step(1)
	case ui.KeyUp:
		step(-1)
	case ui.KeyEscape:
		close()
		return true
	default:
		return false
	}
	ed.update()
	return true
}

// listRowStyle is the look of a row of the editor's own lists.
func listRowStyle(lineHeight float32) style.Attr {
	return style.Of(
		style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(8), style.Padding(1, 6), style.Radius(4),
		style.Height(lineHeight+2), style.Checked(style.Background(style.Palette.Selection)),
	)
}

// DefaultPalette fills bar with the editor's own command palette, as
// Zed's: the field matching commands as one types, and the list of them
// below it, nine rows high, each with the key that runs it.
func DefaultPalette(bar ui.Element, p *PaletteBar) {
	tx := p.ed.texts
	font, lh := p.Font(), p.LineHeight()
	bar.Style(partPanel, style.Width(320))
	p.Input(ui.TextInput(p.Text()).Placeholder(tx.CommandPalette())).Label(tx.CommandPalette()).Style(partField, style.Width(style.Fill))
	updates := p.Updates()
	ui.ScrollView().Style(style.MaxHeight(lh*9 + 18)).Children(func() {
		ui.Dynamic(func() {
			updates.Get()
			ui.Untrack(func() struct{} {
				for i := range min(len(p.ed.palette.matches), maxListRows) {
					name, key := p.Name(i), p.Shortcut(i)
					p.Item(i).Style(listRowStyle(lh)).Children(func() {
						ui.Text(name).Style(style.Font(font.Family), style.FontSize(font.Size), style.NoWrap(true))
						if key != "" {
							ui.Text(key).Style(style.FontSize(font.Size-1), style.TextColor(style.Palette.TextMuted), style.NoWrap(true), style.Grow(1), style.TextAlign(style.End))
						}
					})
				}
				return struct{}{}
			})
		})
	})
}
