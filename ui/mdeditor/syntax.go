package mdeditor

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	codeeditor "github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/richtext"
)

type syntaxState struct {
	version uint64
	lines   map[int]codeLine
	theme   *codeeditor.Theme
}

type codeLine struct {
	text   string
	tokens []codeeditor.Token
}

func codeSpanHook(doc *Document, state *editorState) func(int, richtext.ParagraphStyle, []ui.Span) []ui.Span {
	if state.syntax == nil {
		state.syntax = &syntaxState{}
	}
	return func(p int, style richtext.ParagraphStyle, spans []ui.Span) []ui.Span {
		if !style.CodeBlock || style.CodeLanguage() == "" {
			return spans
		}
		language := codeeditor.LanguageNamed(style.CodeLanguage())
		if language == nil || language.Tokenizer == nil {
			return spans
		}
		if version := ui.Untrack(doc.Rich().Version); state.syntax.version != version || state.syntax.lines == nil {
			state.syntax.version = version
			state.syntax.lines = make(map[int]codeLine)
		}
		state.syntax.theme = codeeditor.DefaultTheme(ui.Untrack(state.c.Theme))
		line, ok := highlightedLine(ui.Untrack(doc.Text), p, language, state.syntax)
		plain := spanText(spans)
		if !ok || plain != line.text || plain == "" {
			return spans
		}
		return colorCodeSpans(spans, line.tokens, state.syntax.theme)
	}
}

func highlightedLine(text richtext.Text, p int, language *codeeditor.Language, cache *syntaxState) (codeLine, bool) {
	if line, ok := cache.lines[p]; ok {
		return line, true
	}
	if p < 0 || p >= text.ParagraphCount() {
		return codeLine{}, false
	}
	target, index := -1, 0
	for start := range text.Paragraphs() {
		if index == p {
			target = start
			break
		}
		index++
	}
	if target < 0 {
		return codeLine{}, false
	}
	languageName := text.ParagraphStyleAt(target).CodeLanguage()
	first := target
	for first > 0 {
		previous, _ := text.ParagraphRange(first - 1)
		style := text.ParagraphStyleAt(previous)
		if !style.CodeBlock || style.CodeLanguage() != languageName {
			break
		}
		first = previous
	}
	var tokenState uint64
	for start := first; ; {
		_, end := text.ParagraphRange(start)
		lineText := text.Slice(start, end).String()
		tokens, next := language.Tokenizer.Tokenize(lineText, tokenState, nil)
		tokenState = next
		if start == target {
			line := codeLine{text: lineText, tokens: tokens}
			cache.lines[p] = line
			return line, true
		}
		if end >= target || end >= text.Len() {
			return codeLine{}, false
		}
		start = end + 1
	}
}

func spanText(spans []ui.Span) string {
	var b strings.Builder
	for _, s := range spans {
		b.WriteString(s.Text)
	}
	return b.String()
}

func colorCodeSpans(spans []ui.Span, tokens []codeeditor.Token, theme *codeeditor.Theme) []ui.Span {
	plain := spanText(spans)
	// Tokens arrive in source order. Build runs from each token directly so
	// adjacent token styles and trailing plain text do not get lost.
	var out []ui.Span
	appendPart := func(from, to int, look codeeditor.TokenStyle) {
		for from < to {
			n := nextSpanAt(spans, from)
			if n < 0 {
				return
			}
			part := spans[n]
			start := spanStart(spans, n)
			end := min(to, start+len(part.Text))
			part.Text = plain[from:end]
			if look.Color.A > 0 {
				part.Style = style.Of(part.Style, style.TextColor(look.Color))
			}
			if look.Bold {
				part.Style = style.Of(part.Style, style.FontWeight(style.Weight(600)))
			}
			if look.Italic {
				part.Style = style.Of(part.Style, style.Italic(true))
			}
			out = append(out, part)
			from = end
		}
	}
	at := 0
	for _, token := range tokens {
		start, end := at, min(token.End, len(plain))
		if start > at {
			appendPart(at, min(start, len(plain)), codeeditor.TokenStyle{Color: theme.Text})
		}
		if end > start {
			style := theme.Tokens[token.Kind]
			if style.Color.A == 0 {
				style.Color = theme.TokenColor(token.Kind)
			}
			appendPart(max(start, at), end, style)
			at = max(at, end)
		}
	}
	if at < len(plain) {
		appendPart(at, len(plain), codeeditor.TokenStyle{Color: theme.Text})
	}
	return out
}

func spanStart(spans []ui.Span, index int) int {
	start := 0
	for i := 0; i < index; i++ {
		start += len(spans[i].Text)
	}
	return start
}

func nextSpanAt(spans []ui.Span, at int) int {
	start := 0
	for i, s := range spans {
		if at < start+len(s.Text) {
			return i
		}
		start += len(s.Text)
	}
	return -1
}
