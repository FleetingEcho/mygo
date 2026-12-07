package mdeditor

import (
	"sort"
	"strings"
	"sync"
	"unicode"

	"github.com/egoist/mygo/legacy/ui"
	"github.com/egoist/mygo/legacy/ui/richtext"
)

type emojiEntry struct{ name, char string }

var (
	emojiOnce    sync.Once
	emojiEntries []emojiEntry
	emojiByName  map[string]string
)

func emojiList() []emojiEntry {
	emojiOnce.Do(func() {
		emojiByName = map[string]string{}
		for _, line := range strings.Split(emojiTable, "\n") {
			name, char, ok := strings.Cut(line, " ")
			if !ok || name == "" {
				continue
			}
			emojiEntries = append(emojiEntries, emojiEntry{name, char})
			emojiByName[name] = char
		}
	})
	return emojiEntries
}

// emojiMinQuery is how many characters after the colon open the list.
const emojiMinQuery = 2

// emojiMaxRows is how many matches the list shows.
const emojiMaxRows = 8

// emojiAt returns where the colon of the emoji being typed is and what follows
// it up to the caret. A colon starts one at the start of a paragraph or after
// anything but a letter or digit, so "10:30" and "http://" start none; a space
// ends it.
func emojiAt(text richtext.Text, caret int) (int, string) {
	start, end := text.ParagraphRange(caret)
	if caret < start || caret > end {
		return -1, ""
	}
	line := []rune(text.Slice(start, caret).String())
	for i := len(line) - 1; i >= 0; i-- {
		r := line[i]
		if r == ':' {
			if i > 0 && (unicode.IsLetter(line[i-1]) || unicode.IsDigit(line[i-1]) || line[i-1] == ':') {
				return -1, ""
			}
			return start + i, string(line[i+1:])
		}
		if !(r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '+' || r == '-')) {
			return -1, ""
		}
	}
	return -1, ""
}

// emojiMatches returns the emoji whose names start with query, then those that
// hold it, up to emojiMaxRows.
func emojiMatches(query string) []emojiEntry {
	query = strings.ToLower(query)
	if len(query) < emojiMinQuery {
		return nil
	}
	var prefix, inside []emojiEntry
	for _, e := range emojiList() {
		switch {
		case strings.HasPrefix(e.name, query):
			prefix = append(prefix, e)
		case strings.Contains(e.name, query):
			inside = append(inside, e)
		}
	}
	sort.SliceStable(prefix, func(i, j int) bool { return len(prefix[i].name) < len(prefix[j].name) })
	return append(prefix, inside...)[:min(emojiMaxRows, len(prefix)+len(inside))]
}

type emojiState struct {
	open       bool
	anchor     int
	query      string
	visible    []emojiEntry
	selected   int
	suppressed int
}

func emojiKey(doc *Document, state *editorState) func(ui.Key, ui.Modifiers) bool {
	return func(key ui.Key, mods ui.Modifiers) bool {
		e := &state.emoji
		if !e.open || mods != 0 || len(e.visible) == 0 {
			return false
		}
		switch key {
		case ui.KeyUp:
			e.selected = max(0, e.selected-1)
		case ui.KeyDown:
			e.selected = min(len(e.visible)-1, e.selected+1)
		case ui.KeyEnter, ui.KeyTab:
			chooseEmoji(doc, state, e.visible[e.selected])
		case ui.KeyEscape:
			e.suppressed = e.anchor
			closeEmoji(state)
		default:
			return false
		}
		return true
	}
}

func closeEmoji(state *editorState) {
	e := &state.emoji
	e.open, e.visible, e.selected, e.anchor = false, nil, 0, -1
}

// updateEmoji opens the list of emoji for a colon and what follows it at the
// caret, and replaces a whole :name: typed.
func updateEmoji(doc *Document, state *editorState) {
	e := &state.emoji
	e.open, e.visible = false, nil
	anchor, caret := doc.Selection()
	if anchor != caret {
		return
	}
	text := doc.Text()
	style := text.ParagraphStyleAt(caret)
	if style.CodeBlock || style.Row != richtext.NoRow {
		return
	}
	// ":smile:" typed whole, whose closing colon is the caret's last character.
	if caret > 0 {
		if at, query := emojiAt(text, caret-1); at >= 0 && text.Slice(caret-1, caret).String() == ":" {
			if char, ok := emojiByNameLookup(query); ok && at != e.suppressed {
				replaceWithEmoji(doc, at, caret, char)
				return
			}
		}
	}
	at, query := emojiAt(text, caret)
	if at != e.suppressed {
		e.suppressed = -1
	}
	if at < 0 || at == e.suppressed {
		return
	}
	e.anchor, e.query = at, query
	e.visible = emojiMatches(query)
	e.selected = max(0, min(e.selected, len(e.visible)-1))
	e.open = len(e.visible) > 0
}

func emojiByNameLookup(name string) (string, bool) {
	emojiList()
	char, ok := emojiByName[strings.ToLower(name)]
	return char, ok
}

func chooseEmoji(doc *Document, state *editorState, entry emojiEntry) {
	_, caret := doc.Selection()
	replaceWithEmoji(doc, state.emoji.anchor, caret, entry.char)
	closeEmoji(state)
}

func replaceWithEmoji(doc *Document, from, to int, char string) {
	attrs := doc.Rich().Formatting().Attributes
	doc.Edit(func(e *richtext.Edit) {
		e.ReplaceString(from, to, char, attrs)
		end := from + len([]rune(char))
		e.Select(end, end)
	})
}

// buildEmojiMenu shows the matching emoji under the caret.
func buildEmojiMenu(c *ui.Context, doc *Document, state *editorState, text ui.Element) {
	e := &state.emoji
	if !e.open {
		return
	}
	caret, ok := doc.CaretRect()
	if !ok {
		return
	}
	anchor := ui.Box(c).Absolute().Left(caret.X).Top(caret.Y+caret.H+4).Size(1, 1).PassThrough()
	ui.Overlay(c, func() {
		panel := ui.Box(c).AttachTo(anchor, ui.AnchorBottomLeft, ui.AnchorTopLeft).
			Role(ui.RoleListBox).Label(state.m().EmojiList).KeepFocus().Background(c.Theme().Surface).
			Border(1, c.Theme().Border).Radius(c.Theme().Radius).Padding(4)
		panel.Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				for i, entry := range e.visible {
					i, entry := i, entry
					row := ui.Button(c, entry.char+"  "+entry.name).KeepFocus().
						Role(ui.RoleOption).Checked(i == e.selected).PositionInSet(i+1, len(e.visible)).
						Label(entry.name)
					if i == e.selected {
						row = row.Background(c.Theme().Accent.Alpha(0.16))
						text.ActiveDescendant(row)
					}
					if row.Clicked() {
						chooseEmoji(doc, state, entry)
					}
				}
			})
		})
	})
}
