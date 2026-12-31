package richtext

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// newEmoji returns the object of the emoji char, written as its shortcode.
func newEmoji(name, char string) *Attachment {
	return &Attachment{Kind: EmojiObject, Source: name, Name: char}
}

// nextEmoji returns where the first shortcode of s that find knows is, its
// name and its emoji: to is 0 for none. One right after a letter or a digit is
// none, as in 10:30:45.
func nextEmoji(s string, find func(string) string) (from, to int, name, char string) {
	for at := 0; ; {
		k := strings.IndexByte(s[at:], ':')
		if k < 0 {
			return 0, 0, "", ""
		}
		from = at + k
		n := from + 1
		for n < len(s) && (isASCIIAlnum(s[n]) || s[n] == '_' || s[n] == '+' || s[n] == '-') {
			n++
		}
		at = max(n, from+1)
		if n == from+1 || n >= len(s) || s[n] != ':' {
			continue
		}
		if r, _ := utf8.DecodeLastRuneInString(s[:from]); from > 0 && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			continue
		}
		if char = find(s[from+1 : n]); char != "" {
			return from, n + 1, s[from+1 : n], char
		}
	}
}

// ExpandEmoji returns s with the emoji its shortcodes name in their place, as
// MarkdownOptions.Emoji reads them.
func ExpandEmoji(s string, find func(name string) string) string {
	var b strings.Builder
	for {
		from, to, _, char := nextEmoji(s, find)
		if to == 0 {
			break
		}
		b.WriteString(s[:from] + char)
		s = s[to:]
	}
	if b.Len() == 0 {
		return s
	}
	return b.String() + s
}

// emojiOf returns the emoji of the shortcodes in runs, for what is written of
// them to be read back.
func emojiOf(runs []Run) func(string) string {
	var known map[string]string
	for _, r := range runs {
		if a := r.Attributes.Attachment; a != nil && a.Kind == EmojiObject {
			if known == nil {
				known = map[string]string{}
			}
			known[a.Source] = a.Name
		}
	}
	if known == nil {
		return nil
	}
	return func(name string) string { return known[name] }
}
