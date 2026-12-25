package mdeditor

import (
	"sort"
	"strings"
	"unicode"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func slashKey(doc *Document, state *editorState) func(ui.Key, ui.Modifiers) bool {
	return func(key ui.Key, mods ui.Modifiers) bool {
		if !state.slashOpen || mods != 0 || len(state.slashVisible) == 0 {
			return false
		}
		switch key {
		case ui.KeyUp:
			state.slashSelected = max(0, state.slashSelected-1)
		case ui.KeyDown:
			state.slashSelected = min(len(state.slashVisible)-1, state.slashSelected+1)
		case ui.KeyEnter:
			chooseSlash(doc, state, state.slashVisible[state.slashSelected])
		case ui.KeyEscape:
			state.slashSuppressed = state.slashAnchor
			closeSlash(state)
		default:
			return false
		}
		state.invalidate()
		return true
	}
}

func closeSlash(state *editorState) {
	state.slashOpen = false
	state.slashAnchor = -1
	state.slashVisible = nil
	state.slashSelected = 0
}

func updateSlash(doc *Document, state *editorState, items []SlashItem) {
	state.slashVisible = nil
	state.slashOpen = false
	if len(items) == 0 {
		return
	}
	anchor, caret := doc.Selection()
	if anchor != caret {
		return
	}
	text := doc.Text()
	style := text.ParagraphStyleAt(caret)
	if style.CodeBlock || style.Row != richtext.NoRow {
		return
	}
	at, query := slashAt(text, caret)
	if at != state.slashSuppressed {
		state.slashSuppressed = -1
	}
	if at < 0 || at == state.slashSuppressed {
		return
	}
	state.slashAnchor = at
	state.slashQuery = query
	type ranked struct {
		item SlashItem
		rank int
	}
	var found []ranked
	for _, item := range items {
		if rank := slashRank(query, item); rank >= 0 {
			found = append(found, ranked{item, rank})
		}
	}
	// The best match is first, so Enter takes what was typed: "math" is Math,
	// not the heading whose letters it also spells. The list keeps its order
	// within a rank.
	sort.SliceStable(found, func(i, j int) bool { return found[i].rank < found[j].rank })
	for _, f := range found {
		state.slashVisible = append(state.slashVisible, f.item)
	}
	state.slashSelected = max(0, min(state.slashSelected, len(state.slashVisible)-1))
	state.slashOpen = len(state.slashVisible) > 0
}

// isSlash reports whether r opens the menu: a slash, or what its key types in
// a Chinese input method, "、" and "／".
func isSlash(r rune) bool { return r == '/' || r == '、' || r == '／' }

// slashAt returns an active slash's rune offset and its query. A slash is a
// trigger at a paragraph's start or after whitespace; whitespace in the query
// closes it.
func slashAt(text richtext.Text, caret int) (int, string) {
	start, end := text.ParagraphRange(caret)
	if caret < start || caret > end || start == end && caret != start {
		return -1, ""
	}
	line := []rune(text.Slice(start, caret).String())
	for i := len(line) - 1; i >= 0; i-- {
		if !isSlash(line[i]) {
			if unicode.IsSpace(line[i]) {
				return -1, ""
			}
			continue
		}
		if i > 0 && !unicode.IsSpace(line[i-1]) {
			return -1, ""
		}
		return start + i, string(line[i+1:])
	}
	return -1, ""
}

func fuzzySlash(query string, item SlashItem) bool { return slashRank(query, item) >= 0 }

// slashRank tells how well query matches item: 0 when the title, or a word of
// it, starts with it, 1 for one within the title or a word of the keywords or
// the description, 2 for letters that appear in order, and -1 for no match.
func slashRank(query string, item SlashItem) int {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return 0
	}
	for _, word := range strings.Fields(strings.ToLower(item.Title)) {
		if strings.HasPrefix(word, query) {
			return 0
		}
	}
	// Chinese and Japanese titles have no spaces between their words.
	if strings.Contains(strings.ToLower(item.Title), query) {
		return 1
	}
	haystack := strings.ToLower(item.Title + " " + item.Keywords + " " + item.Description)
	// Word-prefix matching keeps the common cases obvious; subsequence
	// matching handles abbreviations such as "h2" and "todo".
	for _, word := range strings.Fields(haystack) {
		if strings.HasPrefix(word, query) {
			return 1
		}
	}
	at := 0
	for _, r := range query {
		i := strings.IndexRune(haystack[at:], r)
		if i < 0 {
			return -1
		}
		at += i + 1
	}
	return 2
}

func chooseSlash(doc *Document, state *editorState, item SlashItem) {
	anchor, caret := doc.Selection()
	if anchor > caret {
		anchor, caret = caret, anchor
	}
	if state.slashAnchor >= 0 {
		anchor = state.slashAnchor
	}
	if item.Kind == SlashTable {
		state.table.show(doc.Text(), anchor, caret, nil)
		state.slashSuppressed = state.slashAnchor
	} else {
		applySlash(doc, state, item, anchor, caret)
	}
	closeSlash(state)
	state.invalidate()
}

func applySlash(doc *Document, state *editorState, item SlashItem, anchor, caret int) {
	attrs := doc.Rich().Formatting().Attributes
	if item.Action != nil {
		doc.Edit(func(e *richtext.Edit) {
			e.ReplaceString(anchor, caret, "", attrs)
			e.Select(anchor, anchor)
		})
		item.Action(doc)
		return
	}
	doc.Edit(func(e *richtext.Edit) { applySlashEdit(e, item, anchor, caret, attrs) })
	if item.Kind == SlashImage {
		startImagePicker(state)
	}
}

func applySlashEdit(e *richtext.Edit, item SlashItem, anchor, caret int, attrs richtext.Attributes) {
	switch item.Kind {
	case SlashMath, SlashFootnote, SlashContents:
		if anchor != caret {
			e.ReplaceString(anchor, caret, "", attrs)
		}
		attrs.Attachment = nil
		insertObjectEdit(e, item.Kind, anchor, attrs)
		return
	case SlashRule:
		if anchor != caret {
			e.ReplaceString(anchor, caret, "", attrs)
		}
		e.FormatParagraphs(anchor, anchor, func(p *richtext.ParagraphStyle) {
			id := p.ID
			*p = contextOf(*p)
			p.Rule, p.ID = true, id
		})
		e.ReplaceString(anchor, anchor, "\n", attrs)
		e.FormatParagraphs(anchor+1, anchor+1, func(p *richtext.ParagraphStyle) {
			id := p.ID
			*p = contextOf(*p)
			p.ID = id
		})
		anchor++
	default:
		if anchor != caret {
			e.ReplaceString(anchor, caret, "", attrs)
		}
		p := e.Text().ParagraphAt(anchor)
		turnInto(e, p, p+1, item)
	}
	e.Select(anchor, anchor)
}

// setSlashStyle makes p of item's kind, under the same item and in the same
// quotation as it was.
func setSlashStyle(item SlashItem, p *richtext.ParagraphStyle) {
	old := *p
	*p = contextOf(old)
	p.ID = old.ID
	switch item.Kind {
	case SlashHeading:
		p.Heading = max(1, min(item.Level, 6))
	case SlashBullet:
		p.List = richtext.Bullets
	case SlashNumbered:
		p.List = richtext.Numbers
	case SlashTask:
		p.List, p.Checked = richtext.Tasks, old.Checked
	case SlashQuote:
		p.Quote, p.QuoteDepth, p.Callout = true, old.QuoteDepth, ""
	case SlashCode:
		p.CodeBlock, p.CodeInfo = true, item.Language
	case SlashCallout:
		// GitHub has alerts at the top level alone.
		*p = richtext.ParagraphStyle{ID: old.ID, Quote: true, Callout: item.Callout}
	}
}

// SlashMenu builds the slash list inline for application-owned layouts. Use
// DefaultSlashItems unless items supplies another list (empty disables it).
func SlashMenu(doc *Document, items ...[]SlashItem) ui.Element {
	if doc == nil {
		panic("mdeditor: SlashMenu requires a non-nil Document")
	}
	if len(items) > 1 {
		panic("mdeditor: SlashMenu takes at most one item list")
	}
	choices := englishMessages.Blocks
	if len(items) == 1 {
		choices = items[0]
	}
	box := ui.Column().Role(ui.RoleListBox)
	box.Children(func() {
		state := newState(doc, Options{})
		box.Label(state.m().InsertBlock)
		ui.Watch(func() [3]uint64 {
			a, c := doc.Selection()
			return [3]uint64{doc.Rich().Version(), uint64(a), uint64(c)}
		}, func([3]uint64, [3]uint64) {
			updateSlash(doc, state, choices)
			state.invalidate()
		})
		ui.Dynamic(func() {
			state.follow()
			if state.slashOpen {
				buildSlashRows(doc, state, nil)
			}
		})
		buildTableDialog(doc, state)
	})
	return box
}

// listRow is a row of a list of completions.
func listRow(text, label string, selected bool, at, of int, choose func()) ui.Element {
	row := ui.Button(text).KeepFocus().Role(ui.RoleOption).Checked(selected).PositionInSet(at, of).Label(label).OnClick(choose)
	if selected {
		row.Style(style.Background(style.Palette.Accent.Alpha(0.16)))
	}
	return row
}

func buildSlashRows(doc *Document, state *editorState, active func(ui.Element)) {
	ui.Column().Style(style.Gap(2), style.Align(style.Stretch)).Children(func() {
		for i, item := range state.slashVisible {
			row := listRow(item.Title+" — "+item.Description, item.Title, i == state.slashSelected, i+1, len(state.slashVisible), func() {
				state.slashSelected = i
				chooseSlash(doc, state, item)
			}).Tooltip(item.Description)
			if i == state.slashSelected && active != nil {
				active(row)
			}
		}
	})
}

func buildSlashMenu(doc *Document, state *editorState) {
	g := &state.geometry
	text := state.text
	anchor := anchorAt(func() ui.Rect { g.follow(); return g.caret })
	shown := ui.NewMemo(func() bool {
		g.follow()
		state.follow()
		// What floats over the text would float over a dialog too.
		return state.slashOpen && g.caret.H > 0 && !state.dialogOpen()
	})
	ui.Show(shown, func() {
		ui.AttachTo(anchor, ui.Placement{Offset: 4}, func(panel ui.Element) {
			panel.Role(ui.RoleListBox).Label(state.m().InsertBlock).KeepFocus().
				Style(popupLook, style.Align(style.Stretch), style.Overflow(style.Scroll))
			ui.Text(state.m().SlashStyle).Style(style.FontWeight(style.Bold), style.Padding(3, 6))
			ui.Dynamic(func() {
				state.follow()
				buildSlashRows(doc, state, func(row ui.Element) { text.ActiveDescendant(row) })
			})
			ui.Text(func() string {
				state.follow()
				if state.slashQuery != "" {
					return "/" + state.slashQuery
				}
				return state.m().SlashFilterHint
			}).Style(style.TextColor(style.Palette.TextMuted), style.Padding(3, 6)).Label(state.m().SlashFilter)
		})
	})
}
