package mdeditor

import (
	"sort"
	"strings"
	"unicode"

	"github.com/egoist/mygo/legacy/ui"
	"github.com/egoist/mygo/legacy/ui/richtext"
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
		if line[i] != '/' {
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
// it, starts with it, 1 for a word of the keywords or the description, 2 for
// letters that appear in order, and -1 for no match.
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
		state.table = newTableDialog(doc.Text(), anchor, caret, nil)
		state.slashSuppressed = state.slashAnchor
	} else {
		applySlash(doc, state, item, anchor, caret)
	}
	closeSlash(state)
}

func applySlash(doc *Document, state *editorState, item SlashItem, anchor, caret int) {
	attrs := doc.Rich().Formatting().Attributes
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
			*p = richtext.ParagraphStyle{Rule: true, ID: p.ID}
		})
		e.ReplaceString(anchor, anchor, "\n", attrs)
		e.FormatParagraphs(anchor+1, anchor+1, func(p *richtext.ParagraphStyle) {
			*p = richtext.ParagraphStyle{ID: p.ID}
		})
		anchor++
	default:
		if anchor != caret {
			e.ReplaceString(anchor, caret, "", attrs)
		}
		e.FormatParagraphs(anchor, anchor, func(p *richtext.ParagraphStyle) {
			setSlashStyle(item, p)
		})
	}
	e.Select(anchor, anchor)
}

func setSlashStyle(item SlashItem, p *richtext.ParagraphStyle) {
	*p = richtext.ParagraphStyle{ID: p.ID}
	switch item.Kind {
	case SlashHeading:
		p.Heading = max(1, min(item.Level, 6))
	case SlashBullet:
		p.List = richtext.Bullets
	case SlashNumbered:
		p.List = richtext.Numbers
	case SlashTask:
		p.List = richtext.Tasks
	case SlashQuote:
		p.Quote = true
	case SlashCode:
		p.CodeBlock, p.CodeLanguage = true, item.Language
	case SlashCallout:
		p.Quote, p.Callout = true, item.Callout
	}
}

// SlashMenu builds the slash list inline for application-owned layouts. Use
// DefaultSlashItems unless items supplies another list (empty disables it).
func SlashMenu(c *ui.Context, doc *Document, items ...[]SlashItem) ui.Element {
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
	box := ui.Box(c)
	state := ui.Local(box, "mdeditor-slash", func() editorState {
		return editorState{slashSuppressed: -1, slashAnchor: -1}
	})
	updateSlash(doc, state, choices)
	box.Role(ui.RoleListBox).Label(state.m().InsertBlock).Children(func() {
		if state.slashOpen {
			buildSlashRows(c, doc, state, nil)
		}
		buildTableDialog(c, doc, state, ui.Element{})
	})
	return box
}

func buildSlashRows(c *ui.Context, doc *Document, state *editorState, active func(ui.Element)) {
	ui.Column(c).Gap(2).Children(func() {
		for i, item := range state.slashVisible {
			i, item := i, item
			row := ui.Button(c, item.Title+" — "+item.Description).KeepFocus().
				Role(ui.RoleOption).Checked(i == state.slashSelected).PositionInSet(i+1, len(state.slashVisible)).
				Label(item.Title).Tooltip(item.Description)
			if i == state.slashSelected {
				row = row.Background(c.Theme().Accent.Alpha(0.16))
				if active != nil {
					active(row)
				}
			}
			if row.Clicked() {
				state.slashSelected = i
				chooseSlash(doc, state, item)
			}
		}
	})
}

func buildSlashMenu(c *ui.Context, doc *Document, state *editorState, text ui.Element) {
	if !state.slashOpen {
		return
	}
	caret, ok := doc.CaretRect()
	if !ok {
		return
	}
	anchor := ui.Box(c).Absolute().Left(caret.X).Top(caret.Y+caret.H+4).Size(1, 1).PassThrough()
	ui.Overlay(c, func() {
		panel := ui.Box(c).AttachTo(anchor, ui.AnchorBottomLeft, ui.AnchorTopLeft).
			Role(ui.RoleListBox).Label(state.m().InsertBlock).KeepFocus().Background(c.Theme().Surface).
			Border(1, c.Theme().Border).Radius(c.Theme().Radius).Padding(4)
		panel.Children(func() {
			ui.Text(c, state.m().SlashStyle).Bold().Padding(3, 6)
			buildSlashRows(c, doc, state, func(row ui.Element) { text.ActiveDescendant(row) })
			filter := state.m().SlashFilterHint
			if state.slashQuery != "" {
				filter = "/" + state.slashQuery
			}
			ui.Text(c, filter).TextColor(c.Theme().TextMuted).Padding(3, 6).Label(state.m().SlashFilter)
		})
	})
}
