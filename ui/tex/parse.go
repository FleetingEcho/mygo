// Package tex lays out TeX math, a subset of it, for native UI: fractions,
// roots, scripts, sums and integrals with their limits, Greek letters and
// the usual symbols, delimiters that grow, accents, text, and matrices and
// cases. It measures and draws with the system's fonts on a ui.Painter, with
// no font of its own, so what the system's fonts lack shows as fallback
// glyphs.
package tex

import (
	"fmt"
	"strings"
	"unicode"
)

// node is a parsed piece of math.
type node struct {
	kind     nodeKind
	text     string    // symbol, number, command name, or the text of a text node
	kids     []*node   // group's items; script base in kids[0]; frac num, den; sqrt body, index
	sup, sub *node     // scripts
	rows     [][]*node // matrix cells
	left     string    // delimiters of a matrix or \left...\right
	right    string
	variant  variant // the font of a symbol or text
}

type nodeKind uint8

const (
	nGroup    nodeKind = iota
	nSymbol            // a letter, digit or sign, or a named command's glyph
	nOperator          // a named operator, as sin: upright
	nBigOp             // sum, prod, int
	nText
	nFrac
	nSqrt
	nScripts   // kids[0] is the base
	nAccent    // text is the accent; kids[0] the base
	nDelimited // left, right and kids[0] the group
	nMatrix
	nSpace  // text holds the width in em as a decimal
	nStyle  // \displaystyle, \textstyle: text names it
	nLimits // \overline, \underline: text names it
)

type variant uint8

const (
	vItalic variant = iota
	vRoman
	vBold
	vBlackboard
	vCalligraphic
	vSans
	vMono
)

// parseError is what a malformed source reports.
type parseError struct {
	pos int
	msg string
}

func (e *parseError) Error() string { return fmt.Sprintf("tex: %s at %d", e.msg, e.pos) }

type parser struct {
	src     []rune
	pos     int
	depth   int
	variant variant
}

const maxDepth = 60

// Parse reads TeX math.
func parse(src string) (n *node, err error) {
	p := &parser{src: []rune(src)}
	defer func() {
		if r := recover(); r != nil {
			if pe, ok := r.(*parseError); ok {
				n, err = nil, pe
				return
			}
			panic(r)
		}
	}()
	n = p.group(0)
	if p.pos < len(p.src) {
		p.fail("unexpected }")
	}
	return n, nil
}

func (p *parser) fail(msg string) { panic(&parseError{p.pos, msg}) }

func (p *parser) more() bool { return p.pos < len(p.src) }

func (p *parser) peek() rune {
	if p.pos < len(p.src) {
		return p.src[p.pos]
	}
	return 0
}

func (p *parser) skipSpace() {
	for p.more() && (p.src[p.pos] == ' ' || p.src[p.pos] == '\t' || p.src[p.pos] == '\n' || p.src[p.pos] == '\r') {
		p.pos++
	}
}

// group reads items until the end, a closing brace, \right, & or \\ at its level.
func (p *parser) group(depth int) *node {
	if depth > maxDepth {
		p.fail("nested too deep")
	}
	g := &node{kind: nGroup}
	for {
		p.skipSpace()
		if !p.more() {
			return g
		}
		switch c := p.peek(); {
		case c == '}':
			return g
		case c == '&':
			return g
		case c == '\\' && p.atCommand("right", "end"), c == '\\' && p.atBreak():
			return g
		}
		item := p.item(depth)
		if item == nil {
			continue
		}
		g.kids = append(g.kids, p.scripts(item, depth))
	}
}

// atCommand reports whether the source is at \name for any of the names.
func (p *parser) atCommand(names ...string) bool {
	if p.peek() != '\\' {
		return false
	}
	rest := string(p.src[p.pos+1:])
	for _, n := range names {
		if strings.HasPrefix(rest, n) {
			after := rest[len(n):]
			if after == "" || !unicode.IsLetter([]rune(after)[0]) {
				return true
			}
		}
	}
	return false
}

func (p *parser) atBreak() bool {
	return p.pos+1 < len(p.src) && p.src[p.pos+1] == '\\'
}

// scripts reads the ^ and _ after an item.
func (p *parser) scripts(base *node, depth int) *node {
	var sup, sub *node
	for {
		p.skipSpace()
		switch p.peek() {
		case '^':
			if sup != nil {
				p.fail("double superscript")
			}
			p.pos++
			sup = p.argument(depth)
		case '_':
			if sub != nil {
				p.fail("double subscript")
			}
			p.pos++
			sub = p.argument(depth)
		case '\'':
			// Primes are a superscript of their own.
			p.pos++
			prime := &node{kind: nSymbol, text: "′", variant: vRoman}
			if sup == nil {
				sup = &node{kind: nGroup, kids: []*node{prime}}
			} else {
				sup.kids = append(sup.kids, prime)
			}
		default:
			if sup == nil && sub == nil {
				return base
			}
			return &node{kind: nScripts, kids: []*node{base}, sup: sup, sub: sub}
		}
	}
}

// argument reads a braced group or a single item.
func (p *parser) argument(depth int) *node {
	p.skipSpace()
	if !p.more() {
		p.fail("missing argument")
	}
	if p.peek() == '{' {
		p.pos++
		g := p.group(depth + 1)
		if p.peek() != '}' {
			p.fail("missing }")
		}
		p.pos++
		return g
	}
	if p.peek() == '}' || p.peek() == '&' {
		p.fail("missing argument")
	}
	item := p.item(depth + 1)
	if item == nil {
		p.fail("missing argument")
	}
	return item
}

func (p *parser) item(depth int) *node {
	c := p.src[p.pos]
	switch {
	case c == '{':
		p.pos++
		g := p.group(depth + 1)
		if p.peek() != '}' {
			p.fail("missing }")
		}
		p.pos++
		return g
	case c == '\\':
		return p.command(depth)
	case c == '^' || c == '_':
		// A script with nothing before it scripts an empty base.
		return &node{kind: nGroup}
	case unicode.IsDigit(c) || c == '.' && p.pos+1 < len(p.src) && unicode.IsDigit(p.src[p.pos+1]):
		start := p.pos
		for p.more() && (unicode.IsDigit(p.src[p.pos]) || p.src[p.pos] == '.' && p.pos+1 < len(p.src) && unicode.IsDigit(p.src[p.pos+1])) {
			p.pos++
		}
		return &node{kind: nSymbol, text: string(p.src[start:p.pos]), variant: vRoman}
	case c == '~':
		p.pos++
		return &node{kind: nSpace, text: "0.3"}
	}
	p.pos++
	v := p.variant
	switch {
	case unicode.IsLetter(c):
		if v == vItalic && c > 127 {
			v = vRoman // ideographs and other scripts are not slanted
		}
	default:
		v = vRoman
	}
	return &node{kind: nSymbol, text: string(c), variant: v}
}
