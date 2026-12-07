package syntax

import "regexp"

// JSX uses JavaScript (or TypeScript) tokens, with tag names colored as in
// the markup lexer. Leave tags inside JS comments and strings untouched.
type jsxTokenizer struct{ Tokenizer }

var jsxTag = regexp.MustCompile(`</?([A-Za-z_$][\w$:.-]*)(?:[ \t/>]|$)`)

func withJSX(language *Language) *Language {
	copy := *language
	copy.Tokenizer = jsxTokenizer{language.Tokenizer}
	return &copy
}

func (j jsxTokenizer) Tokenize(line string, state uint64, tokens []Token) ([]Token, uint64) {
	matches := jsxTag.FindAllStringSubmatchIndex(line, -1)
	if len(matches) == 0 {
		return j.Tokenizer.Tokenize(line, state, tokens)
	}
	base, next := j.Tokenizer.Tokenize(line, state, nil)
	index := 0
	for _, match := range matches {
		open, start, end := match[0], match[2], match[3]
		for index < len(base) && base[index].End <= open {
			tokens = appendTok(tokens, base[index].End, base[index].Kind)
			index++
		}
		if index == len(base) {
			break
		}
		switch base[index].Kind {
		case TokenString, TokenEscape, TokenComment, TokenRegexp:
			continue
		}
		for index < len(base) && base[index].End <= start {
			tokens = appendTok(tokens, base[index].End, base[index].Kind)
			index++
		}
		if index < len(base) {
			tokens = appendTok(tokens, start, base[index].Kind)
		}
		tokens = appendTok(tokens, end, TokenTag)
		for index < len(base) && base[index].End <= end {
			index++
		}
	}
	for _, token := range base[index:] {
		tokens = appendTok(tokens, token.End, token.Kind)
	}
	return tokens, next
}
