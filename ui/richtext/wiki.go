package richtext

import (
	"strings"

	"github.com/egoist/mygo/ui/markdown/parser"
)

// WikiLink returns the address (Attributes.Link) of a link to the page called
// name, which Markdown writes as [[name]], or [[name|text]] when the link's
// text is another. Documents read with MarkdownOptions.Extensions have them.
func WikiLink(name string) string { return parser.WikiScheme + name }

// WikiTarget returns the name of the page that link, an address of WikiLink,
// goes to, and false for any other address. For a picture written
// ![[picture.png|300]] it is all that is between the brackets.
func WikiTarget(link string) (name string, ok bool) {
	return strings.CutPrefix(link, parser.WikiScheme)
}

// wikiName reports whether s can be written between double brackets.
func wikiName(s string) bool {
	return strings.TrimSpace(s) != "" && !strings.ContainsAny(s, "[]\r\n"+string(CellLineBreak))
}

// wikiMarkdown returns r, the whole of a link to a page, between its brackets,
// or "" when they cannot hold it and it is written as another link.
func wikiMarkdown(r Run) string {
	name, ok := WikiTarget(r.Attributes.Link)
	if !ok || r.Attributes.Code || r.Attributes.Attachment != nil || !wikiName(name) || !wikiName(r.Text) || strings.Contains(name, "|") {
		return ""
	}
	text := strings.TrimSpace(r.Text)
	if text == strings.TrimSpace(name) {
		return "[[" + name + "]]"
	}
	return "[[" + name + "|" + text + "]]"
}

// wikiShortcut turns [[name]], typed up to its last bracket, into the link.
func (ed *editor) wikiShortcut(ps int, before []rune) bool {
	n := len(before)
	if n < 5 || before[n-2] != ']' {
		return false
	}
	open := n - 3
	for open > 0 && before[open] != '[' && before[open] != ']' {
		open--
	}
	if open < 1 || before[open] != '[' || before[open-1] != '[' || open > 1 && strings.ContainsRune("!\\", before[open-2]) || !ed.plainRunes(ps+open-1, ps+n) {
		return false
	}
	name, text, aliased := strings.Cut(string(before[open+1:n-2]), "|")
	if !aliased {
		text = name
	}
	if !wikiName(name) || !wikiName(text) {
		return false
	}
	var plain Attributes
	ed.edit(func(e *Edit) { plain = replaceWithLink(e, ps+open-1, ps+n, text, WikiLink(name)) })
	ed.doc.typeAs(plain)
	return true
}

// ReplaceWithLink replaces the runes from start to end with text that links to
// link, in one step of undo, and puts the caret after it, where what is typed
// is no part of the link.
func (d *Document) ReplaceWithLink(start, end int, text, link string) {
	var plain Attributes
	d.Edit(func(e *Edit) { plain = replaceWithLink(e, start, end, text, link) })
	d.typeAs(plain)
}

// replaceWithLink returns the attributes of what is typed after the link.
func replaceWithLink(e *Edit, start, end int, text, link string) Attributes {
	plain := e.Text().AttributesAt(start).extending()
	plain.Link, plain.Code, plain.Attachment = "", false, nil
	linked := plain
	linked.Link = link
	e.ReplaceString(start, end, text, linked)
	after := start + len([]rune(text))
	e.Select(after, after)
	return plain
}

// typeAs has what is typed at the caret look like a.
func (d *Document) typeAs(a Attributes) {
	d.lock()
	d.typing = &a
	d.unlock()
}
