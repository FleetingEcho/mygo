package mdeditor

import (
	"strings"
	"unicode"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/richtext"
)

// Completer offers what the app knows as it is named: the notes that "[["
// links to, the people that "@" mentions. The list opens under the caret once
// a trigger is typed, and follows what comes after it.
type Completer struct {
	// Triggers open the list, as "[[" and "【【", which a Chinese keyboard
	// types for it. One that ends in a bracket has its closing brackets
	// replaced too.
	Triggers []string
	// Label names the list for assistive technology.
	Label string
	// Find returns what matches query, the best first; the list shows the
	// first few. It runs on the UI thread at every key: search what is in
	// memory. A query of "[[" may have spaces in it, one of other triggers
	// ends at the first.
	Find func(query string) []Completion
}

// Completion is one row of a Completer's list, and what choosing it writes.
type Completion struct {
	Title, Subtitle string
	// Text replaces the trigger and the query. Empty is the title.
	Text string
	// Link makes the text a link: richtext.WikiLink(name) is written as
	// [[name]] in Markdown.
	Link string
}

const (
	// completionRows is how many matches the list shows.
	completionRows = 8
	// completionQuery bounds the characters of a query: what is longer is a
	// text after a bracket or an at sign.
	completionQuery = 64
)

type completionState struct {
	open       bool
	completer  *Completer
	anchor     int // where the trigger starts
	visible    []Completion
	selected   int
	suppressed int // the anchor of the list closed with Escape
}

func isBracketTrigger(trigger string) bool {
	return strings.HasSuffix(trigger, "[") || strings.HasSuffix(trigger, "【")
}

// completionAt returns the completer whose trigger is before the caret in line,
// the paragraph's text up to it, where the trigger starts and the query.
func completionAt(completers []Completer, line []rune) (found *Completer, at int, query string) {
	at = -1
	line = line[max(0, len(line)-completionQuery-8):]
	for i := range completers {
		for _, trigger := range completers[i].Triggers {
			mark := []rune(trigger)
			if len(mark) == 0 {
				continue
			}
			for k := len(line) - len(mark); k >= 0; k-- {
				if string(line[k:k+len(mark)]) != trigger {
					continue
				}
				q := line[k+len(mark):]
				bracket := isBracketTrigger(trigger)
				switch {
				case len(q) > completionQuery, k <= at:
				case bracket && strings.ContainsAny(string(q), "[]【】\u2028"):
				case !bracket && strings.ContainsFunc(string(q), unicode.IsSpace):
				// An address of mail is no mention; a mention right after
				// Chinese text is one.
				case !bracket && k > 0 && (line[k-1] < 128 && (unicode.IsLetter(line[k-1]) || unicode.IsDigit(line[k-1])) || line[k-1] == mark[0]):
				default:
					found, at, query = &completers[i], k, string(q)
				}
				break
			}
		}
	}
	return found, at, query
}

// updateCompletion opens, filters or closes the list of the app's completers.
func updateCompletion(doc *Document, state *editorState) {
	c := &state.completion
	selected := c.selected
	c.open, c.visible, c.selected = false, nil, 0
	anchor, caret := doc.Selection()
	if anchor != caret {
		return
	}
	text := doc.Text()
	if text.ParagraphStyleAt(caret).CodeBlock {
		return
	}
	start, _ := text.ParagraphRange(caret)
	from := max(start, caret-completionQuery-8)
	line := []rune(text.Slice(from, caret).String())
	completer, at, query := completionAt(state.opts.Completers, line)
	if at < 0 {
		c.suppressed = -1
		return
	}
	at += caret - len(line)
	if at != c.suppressed {
		c.suppressed = -1
	}
	if a := text.AttributesAt(at); at == c.suppressed || a.Code || a.Link != "" || completer.Find == nil {
		return
	}
	found := completer.Find(query)
	c.visible = found[:min(len(found), completionRows)]
	c.open = len(c.visible) > 0
	if at == c.anchor {
		c.selected = max(0, min(selected, len(c.visible)-1))
	}
	c.completer, c.anchor = completer, at
}

func closeCompletion(state *editorState) {
	c := &state.completion
	c.open, c.visible, c.selected, c.anchor = false, nil, 0, -1
}

func completionKey(doc *Document, state *editorState) func(ui.Key, ui.Modifiers) bool {
	return func(key ui.Key, mods ui.Modifiers) bool {
		c := &state.completion
		if !c.open || mods != 0 {
			return false
		}
		switch key {
		case ui.KeyUp:
			c.selected = max(0, c.selected-1)
		case ui.KeyDown:
			c.selected = min(len(c.visible)-1, c.selected+1)
		case ui.KeyEnter, ui.KeyTab:
			chooseCompletion(doc, state, c.visible[c.selected])
		case ui.KeyEscape:
			c.suppressed = c.anchor
			closeCompletion(state)
		default:
			return false
		}
		state.invalidate()
		return true
	}
}

func chooseCompletion(doc *Document, state *editorState, item Completion) {
	from := state.completion.anchor
	_, caret := doc.Selection()
	text := doc.Text()
	_, end := text.ParagraphRange(caret)
	// The closing brackets the editor added as the opening ones were typed.
	typed := []rune(text.Slice(from, min(caret, from+2)).String())
	for _, r := range []rune(text.Slice(caret, min(end, caret+2)).String()) {
		if len(typed) == 0 || typed[0] == '[' && r != ']' || typed[0] == '【' && r != '】' || typed[0] != '[' && typed[0] != '【' {
			break
		}
		caret++
	}
	with := item.Text
	if with == "" {
		with = item.Title
	}
	doc.Rich().ReplaceWithLink(from, caret, with, item.Link)
	closeCompletion(state)
	state.invalidate()
}

// buildCompletionMenu shows the completions under the caret.
func buildCompletionMenu(doc *Document, state *editorState) {
	c := &state.completion
	g := &state.geometry
	text := state.text
	anchor := anchorAt(func() ui.Rect { g.follow(); return g.caret })
	shown := ui.NewMemo(func() bool {
		g.follow()
		state.follow()
		return c.open && g.caret.H > 0 && !state.dialogOpen()
	})
	ui.Show(shown, func() {
		ui.AttachTo(anchor, ui.Placement{Offset: 4}, func(panel ui.Element) {
			panel.Role(ui.RoleListBox).Label(c.completer.Label).KeepFocus().Style(popupLook, style.Align(style.Stretch))
			ui.Dynamic(func() {
				state.follow()
				ui.Column().Style(style.Gap(2), style.Align(style.Stretch)).Children(func() {
					for i, item := range c.visible {
						label := item.Title
						if item.Subtitle != "" {
							label += " — " + item.Subtitle
						}
						row := listRow(label, item.Title, i == c.selected, i+1, len(c.visible), func() {
							chooseCompletion(doc, state, item)
						})
						if i == c.selected {
							text.ActiveDescendant(row)
						}
					}
				})
			})
		})
	})
}

// openPage reports whether link goes to a page by its name, which only the
// app can find; [[#Heading]] is of this one.
func openPage(doc *Document, state *editorState, link string) bool {
	name, ok := richtext.WikiTarget(link)
	if heading, here := strings.CutPrefix(name, "#"); ok && here {
		followAnchor(doc, state, "#"+markdown.Slug(heading))
	} else if ok && state.opts.OpenWikiLink != nil {
		state.opts.OpenWikiLink(name)
	}
	return ok
}
