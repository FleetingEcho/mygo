package mdeditor

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// maxFindMatches is how many matches are kept: a search of a huge document for
// "e" stops there, and the count says so.
const maxFindMatches = 10000

type findMatch struct{ start, end int } // runes of the document

// findRange is a match within one paragraph, in bytes of its text, with the
// text it matched, which the paragraph's spans are checked against.
type findRange struct {
	from, to, index int
	text            string
}

type findKey struct {
	query                       string
	matchCase, wholeWord, regex bool
	version                     uint64
}

type findState struct {
	open, replaceOpen           *ui.Signal[bool]
	query, replace              *ui.Signal[string]
	matchCase, wholeWord, regex *ui.Signal[bool]
	input                       ui.Element
	key                         findKey
	computed                    bool
	re                          *regexp.Regexp
	matches                     []findMatch
	capped                      bool
	byParagraph                 map[int][]findRange
	current                     int
	// found is the selection the search last made, which is no selection of
	// the user's: no floating toolbar opens for it.
	found    findMatch
	hasFound bool
	origin   int // where the next search starts, in runes
	invalid  bool
	rev      int // changes with the highlights, for the paragraphs to be drawn again
	// changed hears that the matches or the current one changed.
	changed func()
}

func (f *findState) init() {
	f.open = ui.NewSignal(false).OwnedWrite()
	f.replaceOpen = ui.NewSignal(false).OwnedWrite()
	f.query = ui.NewSignal("").OwnedWrite()
	f.replace = ui.NewSignal("").OwnedWrite()
	f.matchCase = ui.NewSignal(false).OwnedWrite()
	f.wholeWord = ui.NewSignal(false).OwnedWrite()
	f.regex = ui.NewSignal(false).OwnedWrite()
}

// redraw has the highlights drawn again.
func (f *findState) redraw() {
	f.rev++
	if f.changed != nil {
		f.changed()
	}
}

func (f *findState) compile() (*regexp.Regexp, error) {
	pattern := f.query.Peek()
	if !f.regex.Peek() {
		pattern = regexp.QuoteMeta(pattern)
	}
	if f.wholeWord.Peek() {
		pattern = `\b(?:` + pattern + `)\b`
	}
	if !f.matchCase.Peek() {
		pattern = `(?i)` + pattern
	}
	return regexp.Compile(pattern)
}

// find brings the matches up to the document, the query and the options.
func (f *findState) find(doc *Document) {
	key := findKey{f.query.Peek(), f.matchCase.Peek(), f.wholeWord.Peek(), f.regex.Peek(), ui.Untrack(doc.Rich().Version)}
	if f.computed && key == f.key {
		return
	}
	queryChanged := !f.computed || key.query != f.key.query || key.matchCase != f.key.matchCase ||
		key.wholeWord != f.key.wholeWord || key.regex != f.key.regex
	f.key, f.computed = key, true
	f.matches, f.byParagraph, f.capped, f.invalid, f.re = nil, nil, false, false, nil
	defer f.redraw()
	if key.query == "" {
		f.current = 0
		return
	}
	re, err := f.compile()
	if err != nil {
		f.invalid = true
		return
	}
	f.re = re
	f.byParagraph = map[int][]findRange{}
	text := doc.Text().String()
	runes, paragraph := 0, 0
scan:
	for pos := 0; pos <= len(text); paragraph++ {
		end := len(text)
		if i := strings.IndexByte(text[pos:], '\n'); i >= 0 {
			end = pos + i
		}
		line := text[pos:end]
		before := 0 // runes of the line counted so far
		counted := 0
		for _, loc := range re.FindAllStringIndex(line, -1) {
			if loc[1] == loc[0] {
				continue
			}
			before += utf8.RuneCountInString(line[counted:loc[0]])
			counted = loc[0]
			size := utf8.RuneCountInString(line[loc[0]:loc[1]])
			f.byParagraph[paragraph] = append(f.byParagraph[paragraph], findRange{loc[0], loc[1], len(f.matches), line[loc[0]:loc[1]]})
			f.matches = append(f.matches, findMatch{runes + before, runes + before + size})
			if len(f.matches) >= maxFindMatches {
				f.capped = true
				break scan
			}
		}
		runes += utf8.RuneCountInString(line) + 1
		if end == len(text) {
			break
		}
		pos = end + 1
	}
	if queryChanged {
		f.current = f.firstFrom(f.origin)
	} else {
		f.current = max(0, min(f.current, len(f.matches)-1))
	}
}

// firstFrom returns the index of the first match that starts at or after
// offset, the first match when there is none after it.
func (f *findState) firstFrom(offset int) int {
	for i, m := range f.matches {
		if m.start >= offset {
			return i
		}
	}
	return 0
}

// goTo makes the match i the current one, selects it and scrolls to it.
func (f *findState) goTo(doc *Document, i int) {
	if len(f.matches) == 0 {
		return
	}
	f.current = (i%len(f.matches) + len(f.matches)) % len(f.matches)
	m := f.matches[f.current]
	f.origin = m.start
	f.found, f.hasFound = m, true
	doc.SetSelection(m.start, m.end)
	f.redraw()
}

func (f *findState) openAt(doc *Document, replace bool) {
	f.open.Set(true)
	f.replaceOpen.Set(f.replaceOpen.Peek() || replace)
	a, z := doc.Selection()
	a, z = min(a, z), max(a, z)
	f.origin = a
	if z > a && z-a <= 200 {
		if s := doc.Text().Slice(a, z).String(); !strings.ContainsAny(s, "\n") {
			f.query.Set(s)
		}
	}
}

func (f *findState) close() {
	f.open.Set(false)
	f.computed = false
	f.matches, f.byParagraph, f.re = nil, nil, nil
	f.redraw()
}

// selected reports whether the selection is one the search made, which lasts,
// the bar closed too, until the user selects something else.
func (f *findState) selected(doc *Document) bool {
	if !f.hasFound {
		return false
	}
	anchor, caret := doc.Selection()
	f.hasFound = anchor == f.found.start && caret == f.found.end
	return f.hasFound
}

// replaceCurrent replaces the current match and moves on to the next.
func (f *findState) replaceCurrent(doc *Document) {
	if len(f.matches) == 0 || f.current >= len(f.matches) {
		return
	}
	m := f.matches[f.current]
	text := doc.Text()
	replacement := f.replacement(text.Slice(m.start, m.end).String())
	attrs := text.AttributesAt(m.start)
	doc.Edit(func(e *richtext.Edit) {
		e.ReplaceString(m.start, m.end, replacement, attrs)
		end := m.start + utf8.RuneCountInString(replacement)
		e.Select(end, end)
	})
	f.origin = m.start + utf8.RuneCountInString(replacement)
	f.find(doc)
	f.current = f.firstFrom(f.origin)
	f.goTo(doc, f.current)
}

// replaceAll replaces every match, as one step of undo.
func (f *findState) replaceAll(doc *Document) {
	if len(f.matches) == 0 {
		return
	}
	text := doc.Text()
	matches := append([]findMatch(nil), f.matches...)
	doc.Edit(func(e *richtext.Edit) {
		for i := len(matches) - 1; i >= 0; i-- {
			m := matches[i]
			e.ReplaceString(m.start, m.end, f.replacement(text.Slice(m.start, m.end).String()), text.AttributesAt(m.start))
		}
	})
	f.origin = 0
	f.find(doc)
}

// replacement is what a match is replaced with: the text as typed, or in a
// regular expression one with $1 and ${name} filled in from the match.
func (f *findState) replacement(matched string) string {
	if !f.regex.Peek() || f.re == nil {
		return f.replace.Peek()
	}
	return f.re.ReplaceAllString(matched, f.replace.Peek())
}

// highlightSpans splits the spans of a paragraph at its matches and gives them
// a background, the current one a stronger.
func highlightSpans(spans []ui.Span, ranges []findRange, current int, other, now style.Color) []ui.Span {
	plain := spanText(spans)
	for _, r := range ranges {
		if r.to > len(plain) || plain[r.from:r.to] != r.text {
			return spans // the paragraph is not the text it was searched as
		}
	}
	out := make([]ui.Span, 0, len(spans)+2*len(ranges))
	pos, ri := 0, 0
	for _, s := range spans {
		start, end := pos, pos+len(s.Text)
		pos = end
		if start == end {
			out = append(out, s)
			continue
		}
		piece := func(from, to int, bg style.Color) {
			part := s
			part.Text = s.Text[from-start : to-start]
			if bg.A > 0 {
				part.Style = style.Of(part.Style, style.Background(bg))
			}
			out = append(out, part)
		}
		for at := start; at < end; {
			for ri < len(ranges) && ranges[ri].to <= at {
				ri++
			}
			if ri == len(ranges) || ranges[ri].from >= end {
				piece(at, end, style.Color{})
				break
			}
			r := ranges[ri]
			if r.from > at {
				piece(at, r.from, style.Color{})
				at = r.from
			}
			stop := min(end, r.to)
			bg := other
			if r.index == current {
				bg = now
			}
			piece(at, stop, bg)
			at = stop
		}
	}
	return out
}

// findSpans is the Spans hook that shows the matches.
func findSpans(state *editorState) func(int, richtext.ParagraphStyle, []ui.Span) []ui.Span {
	f := &state.find
	other, now := style.RGBA(255, 204, 0, 0.38), style.RGBA(255, 140, 0, 0.62)
	return func(p int, _ richtext.ParagraphStyle, spans []ui.Span) []ui.Span {
		if f.open == nil || !ui.Untrack(f.open.Get) {
			return spans
		}
		if ranges := f.byParagraph[p]; len(ranges) > 0 {
			return highlightSpans(spans, ranges, f.current, other, now)
		}
		return spans
	}
}

// buildFindBar shows the find bar under the toolbar.
func buildFindBar(state *editorState, readOnly bool) {
	f := &state.find
	doc := state.doc
	f.changed = func() {
		state.respan()
		state.invalidate()
	}
	m := state.m()
	icons := toolbarIcons()
	search := func() { f.find(doc) }
	toggle := func(on *ui.Signal[bool], text, label string) {
		toggleButton(text, label, label, on.Get, func() {
			on.Set(!on.Peek())
			search()
		}).Style(style.Padding(3, 6), style.MinWidth(26))
	}
	ui.Show(func() bool { state.follow(); return f.open.Get() && state.mode() == modeText }, func() {
		ui.Untrack(func() struct{} { search(); return struct{}{} })
		// What the app or a key sets is searched for as what is typed is.
		type asked struct {
			query                       string
			matchCase, wholeWord, regex bool
		}
		ui.Watch(func() asked {
			return asked{f.query.Get(), f.matchCase.Get(), f.wholeWord.Get(), f.regex.Get()}
		}, func(_, _ asked) { search() })
		count := func() int { state.follow(); return len(f.matches) }
		ui.Column().Style(style.MinWidth(0), style.Align(style.Stretch), style.NoShrink(true)).Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(4), style.Padding(5, 8)).Children(func() {
				if !readOnly {
					iconButton(icons.expand, m.ToggleReplace).OnClick(func() { f.replaceOpen.Set(!f.replaceOpen.Peek()) })
				}
				input := ui.TextInput(f.query).Placeholder(m.FindPlaceholder).OnChange(search).
					OnSubmit(func() { f.goTo(doc, f.current+1) })
				f.input = input.Style(style.Width(230)).Label(m.Find).AutoFocus().
					OnShortcut(ui.Shift, ui.KeyEnter, func() { f.goTo(doc, f.current-1) })
				toggle(f.matchCase, "Aa", m.MatchCase)
				toggle(f.wholeWord, "ab", m.WholeWord)
				toggle(f.regex, ".*", m.UseRegex)
				status := func() string {
					state.follow()
					switch {
					case f.query.Get() == "":
						return ""
					case f.invalid:
						return m.InvalidRegex
					case len(f.matches) > 0 && f.capped:
						return fmt.Sprintf(m.MatchCountMore, f.current+1, len(f.matches))
					case len(f.matches) > 0:
						return fmt.Sprintf(m.MatchCount, f.current+1, len(f.matches))
					}
					return m.NoMatches
				}
				ui.Text(status).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.MinWidth(70))
				iconButton(icons.up, m.PreviousMatch).Disabled(func() bool { return count() == 0 }).OnClick(func() { f.goTo(doc, f.current-1) })
				iconButton(icons.down, m.NextMatch).Disabled(func() bool { return count() == 0 }).OnClick(func() { f.goTo(doc, f.current+1) })
				ui.Spacer()
				iconButton(icons.close, m.CloseFind).OnClick(func() { closeFind(state) })
			})
			if !readOnly {
				ui.Show(f.replaceOpen, func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(4), style.Padding(0, 8, 5, 8+28+4)).Children(func() {
						ui.TextInput(f.replace).Placeholder(m.ReplacePlaceholder).Style(style.Width(230)).Label(m.ReplacePlaceholder)
						ui.Button(m.ReplaceOne).KeepFocus().Disabled(func() bool { return count() == 0 }).OnClick(func() { f.replaceCurrent(doc) })
						ui.Button(m.ReplaceAll).KeepFocus().Disabled(func() bool { return count() == 0 }).OnClick(func() { f.replaceAll(doc) })
					})
				})
			}
			rule()
		})
	})
}

func closeFind(state *editorState) {
	state.find.close()
	state.focusText()
}

// findShortcuts handles the keys of finding while focus is in the editor or the
// bar: ⌘F opens it, ⌘⌥F (Ctrl+H) opens it with replacing, ⌘G and ⇧⌘G go to the
// next and the previous match, Escape closes it.
func findShortcuts(root ui.Element, state *editorState, readOnly bool) {
	root.OnKey(func(ev ui.KeyEvent) bool { return findCommand(state, ev.Key, ev.Mods, readOnly) })
}

// findCommand takes a key of finding.
func findCommand(state *editorState, key ui.Key, mods ui.Modifiers, readOnly bool) bool {
	f := &state.find
	doc := state.doc
	if state.opts.NoFind || state.mode() != modeText {
		return false
	}
	open := func(replace bool) {
		shown := f.open.Peek()
		f.openAt(doc, replace)
		f.find(doc)
		if shown && f.input.Valid() {
			f.input.Focus()
		}
	}
	switch {
	case key == ui.KeyF && mods == ui.Cmd:
		open(false)
	case !readOnly && (key == ui.KeyF && mods == ui.Cmd|ui.Alt || key == ui.KeyH && mods == ui.Ctrl):
		open(true)
	case !f.open.Peek():
		return false
	case key == ui.KeyG && mods == ui.Cmd:
		f.goTo(doc, f.current+1)
	case key == ui.KeyG && mods == ui.Cmd|ui.Shift:
		f.goTo(doc, f.current-1)
	case key == ui.KeyEscape && mods == 0:
		closeFind(state)
	default:
		return false
	}
	return true
}
