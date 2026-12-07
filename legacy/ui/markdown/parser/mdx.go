package parser

import "strings"

// ExtMDX reads the blocks of MDX, which are source rather than text: the
// import and export statements at the top level, lines that are only tags
// of components (their names capitalized or dotted, and fragments), and
// expressions in braces on lines of their own, each an MDXBlock. What is
// between a component's tags is Markdown. As in MDX, no code is indented.

type mdxKind uint8

const (
	mdxNone mdxKind = iota
	mdxESM
	mdxTag
	mdxExpr
)

// mdxState is where an open MDXBlock's source is, after its lines so far.
type mdxState struct {
	kind    mdxKind
	braces  int32
	quote   byte
	comment bool
	tag     bool // within a tag, before its >
}

// scan reads a line of the block's source, and reports whether the line
// holds nothing but tags, expressions and what continues them.
func (s *mdxState) scan(ln string) (clean bool) {
	clean = true
	for i := 0; i < len(ln); i++ {
		c := ln[i]
		switch {
		case s.comment:
			if c == '*' && i+1 < len(ln) && ln[i+1] == '/' {
				s.comment = false
				i++
			}
		case s.quote != 0:
			if c == '\\' && s.braces > 0 {
				i++
			} else if c == s.quote {
				s.quote = 0
			}
		case s.braces > 0 || s.kind == mdxESM:
			switch c {
			case '{':
				s.braces++
			case '}':
				s.braces--
			case '"', '\'', '`':
				s.quote = c
			case '/':
				if i+1 < len(ln) && ln[i+1] == '*' {
					s.comment = true
					i++
				} else if i+1 < len(ln) && ln[i+1] == '/' {
					return clean
				}
			}
		case c == '{':
			s.braces++
		case s.tag:
			switch c {
			case '"', '\'':
				s.quote = c
			case '>':
				s.tag = false
			}
		case c == '<' && isComponentTag(ln[i:]):
			s.tag = true
		case !isSpaceOrTab(c):
			clean = false
		}
	}
	// Only a template literal goes on to the next line.
	if s.quote != '`' && !s.tag {
		s.quote = 0
	}
	return clean
}

// open reports whether the source so far is unfinished.
func (s *mdxState) open() bool { return s.braces > 0 || s.tag || s.comment || s.quote != 0 }

// isComponentTag reports whether s starts a tag of a component, or of a
// fragment, rather than of HTML, or an autolink.
func isComponentTag(s string) bool {
	if len(s) < 2 || s[0] != '<' {
		return false
	}
	i := 1
	if s[i] == '/' {
		i++
	}
	if i == len(s) {
		return false
	}
	if s[i] == '>' {
		return true
	}
	if !isASCIILetter(s[i]) {
		return false
	}
	k := i
	dotted := false
	for k < len(s) && (isASCIILetter(s[k]) || isASCIIDigit(s[k]) || s[k] == '.' || s[k] == '-' || s[k] == '_') {
		dotted = dotted || s[k] == '.'
		k++
	}
	if k < len(s) && !isSpaceOrTab(s[k]) && s[k] != '>' && s[k] != '/' {
		return false
	}
	return s[i] >= 'A' && s[i] <= 'Z' || dotted
}

// mdxStart returns the state of the MDXBlock the line starts, if it does:
// inParagraph tells that it would interrupt one.
func (p *blockParser) mdxStart(container int, inParagraph bool) (mdxState, bool) {
	rest := p.ln[p.firstNonspace:]
	var s mdxState
	switch {
	case rest == "":
		return s, false
	case p.topLevel(container) && p.indent == 0 && !inParagraph && isESM(rest):
		s.kind = mdxESM
	case rest[0] == '<' && isComponentTag(rest):
		s.kind = mdxTag
	case rest[0] == '{' && (!inParagraph || strings.HasPrefix(rest, "{/*")):
		s.kind = mdxExpr
	default:
		return s, false
	}
	next := s
	if clean := next.scan(rest); !clean && !next.open() && s.kind != mdxESM {
		// A paragraph that begins with a component or an expression.
		return s, false
	}
	return s, true
}

// topLevel reports whether a block starting in container is of the document
// itself: in the root, or after a block of it that the new one ends, as a
// list or a thematic break.
func (p *blockParser) topLevel(container int) bool {
	b := &p.d.blocks[container]
	return b.Kind == Root || b.Parent == 0 && b.Kind != Quote && b.Kind != Item && b.Kind != FootnoteDefinition
}

func isESM(s string) bool {
	for _, word := range [...]string{"import", "export"} {
		if rest, ok := strings.CutPrefix(s, word); ok && rest != "" && (isSpaceOrTab(rest[0]) || rest[0] == '{') {
			return true
		}
	}
	return false
}
