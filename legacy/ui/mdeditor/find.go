package mdeditor

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/legacy/ui"
	"github.com/egoist/mygo/legacy/ui/richtext"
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
	open, replaceOpen           bool
	query, replace              string
	matchCase, wholeWord, regex bool
	focus                       bool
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
}

func (f *findState) compile() (*regexp.Regexp, error) {
	pattern := f.query
	if !f.regex {
		pattern = regexp.QuoteMeta(pattern)
	}
	if f.wholeWord {
		pattern = `\b(?:` + pattern + `)\b`
	}
	if !f.matchCase {
		pattern = `(?i)` + pattern
	}
	return regexp.Compile(pattern)
}

// find brings the matches up to the document, the query and the options.
func (f *findState) find(doc *Document) {
	key := findKey{f.query, f.matchCase, f.wholeWord, f.regex, doc.Rich().Version()}
	if f.computed && key == f.key {
		return
	}
	queryChanged := !f.computed || key.query != f.key.query || key.matchCase != f.key.matchCase ||
		key.wholeWord != f.key.wholeWord || key.regex != f.key.regex
	f.key, f.computed = key, true
	f.matches, f.byParagraph, f.capped, f.invalid, f.re = nil, nil, false, false, nil
	f.rev++
	if f.query == "" {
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
	f.rev++
	f.found, f.hasFound = m, true
	doc.SetSelection(m.start, m.end)
}

func (f *findState) openAt(doc *Document, replace bool) {
	f.open, f.focus = true, true
	f.replaceOpen = f.replaceOpen || replace
	a, z := doc.Selection()
	a, z = min(a, z), max(a, z)
	f.origin = a
	if z > a && z-a <= 200 {
		if s := doc.Text().Slice(a, z).String(); !strings.ContainsAny(s, "\n") {
			f.query = s
		}
	}
}

func (f *findState) close() {
	f.open = false
	f.computed = false
	f.matches, f.byParagraph, f.re = nil, nil, nil
	f.rev++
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
	if !f.regex || f.re == nil {
		return f.replace
	}
	return f.re.ReplaceAllString(matched, f.replace)
}

// highlightSpans splits the spans of a paragraph at its matches and gives them
// a background, the current one a stronger.
func highlightSpans(spans []ui.Span, ranges []findRange, current int, other, now ui.Color) []ui.Span {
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
		piece := func(from, to int, bg ui.Color) {
			part := s
			part.Text = s.Text[from-start : to-start]
			if bg.A > 0 {
				part.Background = bg
			}
			out = append(out, part)
		}
		for at := start; at < end; {
			for ri < len(ranges) && ranges[ri].to <= at {
				ri++
			}
			if ri == len(ranges) || ranges[ri].from >= end {
				piece(at, end, ui.Color{})
				break
			}
			r := ranges[ri]
			if r.from > at {
				piece(at, r.from, ui.Color{})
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
	other, now := ui.RGBA(255, 204, 0, 0.38), ui.RGBA(255, 140, 0, 0.62)
	return func(p int, _ richtext.ParagraphStyle, spans []ui.Span) []ui.Span {
		if !f.open {
			return spans
		}
		if ranges := f.byParagraph[p]; len(ranges) > 0 {
			return highlightSpans(spans, ranges, f.current, other, now)
		}
		return spans
	}
}

// buildFindBar shows the find bar under the toolbar.
func buildFindBar(c *ui.Context, doc *Document, state *editorState, readOnly bool) {
	f := &state.find
	if !f.open {
		return
	}
	m := state.m()
	t := c.Theme()
	icons := toolbarIcons()
	f.find(doc)
	toggle := func(on *bool, text, label string) {
		b := ui.Button(c, text).KeepFocus().Label(label).Tooltip(label).Padding(3, 6).MinWidth(26).
			Role(ui.RoleToggleButton).Checked(*on)
		if *on {
			b = b.Background(t.Accent.Alpha(0.18))
		}
		if b.Clicked() {
			*on = !*on
		}
	}
	ui.Column(c).FillWidth().MinWidth(0).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(4).Padding(5, 8).Children(func() {
			if !readOnly {
				if iconButton(c, icons.expand, m.ToggleReplace, false).Clicked() {
					f.replaceOpen = !f.replaceOpen
				}
			}
			input := ui.TextInput(c, &f.query).Placeholder(m.FindPlaceholder).Width(230).Label(m.Find)
			if f.focus {
				f.focus = false
				input.Focus(ui.FocusOptions{})
			}
			toggle(&f.matchCase, "Aa", m.MatchCase)
			toggle(&f.wholeWord, "ab", m.WholeWord)
			toggle(&f.regex, ".*", m.UseRegex)
			if input.Submitted() {
				if c.Shortcut(ui.Shift, ui.KeyEnter) {
					f.goTo(doc, f.current-1)
				} else {
					f.goTo(doc, f.current+1)
				}
			}
			status := m.NoMatches
			switch {
			case f.query == "":
				status = ""
			case f.invalid:
				status = m.InvalidRegex
			case len(f.matches) > 0 && f.capped:
				status = fmt.Sprintf(m.MatchCountMore, f.current+1, len(f.matches))
			case len(f.matches) > 0:
				status = fmt.Sprintf(m.MatchCount, f.current+1, len(f.matches))
			}
			if status != "" {
				ui.Text(c, status).FontSize(12).TextColor(t.TextMuted).SingleLine().MinWidth(70).Label(status)
			}
			if iconButton(c, icons.up, m.PreviousMatch, len(f.matches) == 0).Clicked() {
				f.goTo(doc, f.current-1)
			}
			if iconButton(c, icons.down, m.NextMatch, len(f.matches) == 0).Clicked() {
				f.goTo(doc, f.current+1)
			}
			ui.Spacer(c)
			if iconButton(c, icons.close, m.CloseFind, false).Clicked() {
				f.close()
			}
		})
		if f.replaceOpen && !readOnly {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(4).Padding(0, 8, 5, 8+28+4).Children(func() {
				ui.TextInput(c, &f.replace).Placeholder(m.ReplacePlaceholder).Width(230).Label(m.ReplacePlaceholder)
				if ui.Button(c, m.ReplaceOne).KeepFocus().Disabled(len(f.matches) == 0).Clicked() {
					f.replaceCurrent(doc)
				}
				if ui.Button(c, m.ReplaceAll).KeepFocus().Disabled(len(f.matches) == 0).Clicked() {
					f.replaceAll(doc)
				}
			})
		}
		ui.Box(c).Height(1).FillWidth().Background(t.Border)
	})
}

// findShortcuts handles the keys of finding while focus is in the editor or the
// bar: ⌘F opens it, ⌘⌥F (Ctrl+H) opens it with replacing, ⌘G and ⇧⌘G go to the
// next and the previous match, Escape closes it.
func findShortcuts(c *ui.Context, doc *Document, state *editorState, readOnly bool) {
	f := &state.find
	switch {
	case c.Shortcut(ui.Cmd, ui.KeyF):
		f.openAt(doc, false)
	case !readOnly && (c.Shortcut(ui.Cmd|ui.Alt, ui.KeyF) || c.Shortcut(ui.Ctrl, ui.KeyH)):
		f.openAt(doc, true)
	case f.open && c.Shortcut(ui.Cmd, ui.KeyG):
		f.goTo(doc, f.current+1)
	case f.open && c.Shortcut(ui.Cmd|ui.Shift, ui.KeyG):
		f.goTo(doc, f.current-1)
	case f.open && c.Shortcut(0, ui.KeyEscape):
		f.close()
	}
}
