package tex

import (
	"strings"
	"unicode"
)

// symbols are the commands that are a glyph.
var symbols = map[string]string{
	// Greek
	"alpha": "α", "beta": "β", "gamma": "γ", "delta": "δ", "epsilon": "ϵ", "varepsilon": "ε", "zeta": "ζ", "eta": "η",
	"theta": "θ", "vartheta": "ϑ", "iota": "ι", "kappa": "κ", "lambda": "λ", "mu": "μ", "nu": "ν", "xi": "ξ",
	"pi": "π", "varpi": "ϖ", "rho": "ρ", "varrho": "ϱ", "sigma": "σ", "varsigma": "ς", "tau": "τ", "upsilon": "υ",
	"phi": "ϕ", "varphi": "φ", "chi": "χ", "psi": "ψ", "omega": "ω",
	"Gamma": "Γ", "Delta": "Δ", "Theta": "Θ", "Lambda": "Λ", "Xi": "Ξ", "Pi": "Π", "Sigma": "Σ", "Upsilon": "Υ",
	"Phi": "Φ", "Psi": "Ψ", "Omega": "Ω",
	// Operators and relations
	"pm": "±", "mp": "∓", "times": "×", "div": "÷", "cdot": "⋅", "ast": "∗", "star": "⋆", "circ": "∘", "bullet": "∙",
	"oplus": "⊕", "ominus": "⊖", "otimes": "⊗", "odot": "⊙", "dagger": "†", "ddagger": "‡",
	"leq": "≤", "le": "≤", "geq": "≥", "ge": "≥", "neq": "≠", "ne": "≠", "approx": "≈", "equiv": "≡", "sim": "∼",
	"simeq": "≃", "cong": "≅", "propto": "∝", "ll": "≪", "gg": "≫", "prec": "≺", "succ": "≻", "doteq": "≐",
	"subset": "⊂", "supset": "⊃", "subseteq": "⊆", "supseteq": "⊇", "in": "∈", "notin": "∉", "ni": "∋",
	"cup": "∪", "cap": "∩", "setminus": "∖", "emptyset": "∅", "varnothing": "∅", "uplus": "⊎",
	"forall": "∀", "exists": "∃", "nexists": "∄", "neg": "¬", "lnot": "¬", "land": "∧", "wedge": "∧", "lor": "∨", "vee": "∨",
	"therefore": "∴", "because": "∵", "mid": "∣", "parallel": "∥", "perp": "⊥", "angle": "∠", "triangle": "△",
	// Arrows
	"to": "→", "rightarrow": "→", "leftarrow": "←", "gets": "←", "Rightarrow": "⇒", "Leftarrow": "⇐",
	"leftrightarrow": "↔", "Leftrightarrow": "⇔", "iff": "⇔", "implies": "⟹", "impliedby": "⟸", "mapsto": "↦",
	"uparrow": "↑", "downarrow": "↓", "Uparrow": "⇑", "Downarrow": "⇓", "longrightarrow": "⟶", "longleftarrow": "⟵",
	"nearrow": "↗", "searrow": "↘", "hookrightarrow": "↪", "rightharpoonup": "⇀",
	// Others
	"infty": "∞", "partial": "∂", "nabla": "∇", "hbar": "ℏ", "ell": "ℓ", "Re": "ℜ", "Im": "ℑ", "aleph": "ℵ",
	"prime": "′", "degree": "°", "ldots": "…", "dots": "…", "cdots": "⋯", "vdots": "⋮", "ddots": "⋱",
	"langle": "⟨", "rangle": "⟩", "lfloor": "⌊", "rfloor": "⌋", "lceil": "⌈", "rceil": "⌉",
	"lbrace": "{", "rbrace": "}", "vert": "|", "Vert": "‖", "backslash": "\\", "colon": ":",
	"%": "%", "$": "$", "#": "#", "&": "&", "_": "_", "{": "{", "}": "}", "|": "‖", "\\": "\\",
	"checkmark": "✓", "imath": "ı", "jmath": "ȷ", "wp": "℘", "S": "§", "P": "¶", "copyright": "©",
}

// operators are named operators, set upright.
var operators = map[string]bool{
	"sin": true, "cos": true, "tan": true, "cot": true, "sec": true, "csc": true, "arcsin": true, "arccos": true,
	"arctan": true, "sinh": true, "cosh": true, "tanh": true, "coth": true, "log": true, "ln": true, "lg": true,
	"exp": true, "min": true, "max": true, "sup": true, "inf": true, "lim": true, "limsup": true, "liminf": true,
	"det": true, "gcd": true, "dim": true, "ker": true, "deg": true, "arg": true, "hom": true, "Pr": true,
	"mod": true, "bmod": true,
}

// limitOperators put their scripts above and below in display style.
var limitOperators = map[string]bool{
	"lim": true, "limsup": true, "liminf": true, "min": true, "max": true, "sup": true, "inf": true,
	"det": true, "gcd": true, "Pr": true,
}

// bigOperators are the sums, products and integrals.
var bigOperators = map[string]string{
	"sum": "∑", "prod": "∏", "coprod": "∐", "int": "∫", "iint": "∬", "iiint": "∭", "oint": "∮",
	"bigcup": "⋃", "bigcap": "⋂", "bigoplus": "⨁", "bigotimes": "⨂", "bigvee": "⋁", "bigwedge": "⋀",
}

// accents are drawn over their base.
var accents = map[string]string{
	"hat": "^", "widehat": "^", "bar": "‾", "tilde": "~", "widetilde": "~", "vec": "→", "overrightarrow": "→",
	"dot": "˙", "ddot": "¨", "acute": "´", "grave": "`", "check": "ˇ", "breve": "˘", "mathring": "˚",
}

// spaces are the widths of the spacing commands, in em.
var spaces = map[string]string{
	",": "0.17", ":": "0.22", ";": "0.28", "!": "-0.17", " ": "0.3", "quad": "1", "qquad": "2",
	"thinspace": "0.17", "enspace": "0.5", "negthinspace": "-0.17",
}

var blackboard = map[rune]rune{'C': 'ℂ', 'H': 'ℍ', 'N': 'ℕ', 'P': 'ℙ', 'Q': 'ℚ', 'R': 'ℝ', 'Z': 'ℤ'}

// blackboardRune maps a letter to its double-struck form.
func blackboardRune(r rune) rune {
	if b, ok := blackboard[r]; ok {
		return b
	}
	switch {
	case r >= 'A' && r <= 'Z':
		return 0x1D538 + (r - 'A')
	case r >= 'a' && r <= 'z':
		return 0x1D552 + (r - 'a')
	case r >= '0' && r <= '9':
		return 0x1D7D8 + (r - '0')
	}
	return r
}

var calligraphic = map[rune]rune{'B': 'ℬ', 'E': 'ℰ', 'F': 'ℱ', 'H': 'ℋ', 'I': 'ℐ', 'L': 'ℒ', 'M': 'ℳ', 'R': 'ℛ'}

func calligraphicRune(r rune) rune {
	if b, ok := calligraphic[r]; ok {
		return b
	}
	if r >= 'A' && r <= 'Z' {
		return 0x1D49C + (r - 'A')
	}
	return r
}

// command reads \name and what it takes.
func (p *parser) command(depth int) *node {
	p.pos++ // the backslash
	if !p.more() {
		p.fail("a backslash at the end")
	}
	start := p.pos
	if !unicode.IsLetter(p.src[p.pos]) {
		p.pos++
	} else {
		for p.more() && unicode.IsLetter(p.src[p.pos]) {
			p.pos++
		}
	}
	name := string(p.src[start:p.pos])
	if w, ok := spaces[name]; ok {
		return &node{kind: nSpace, text: w}
	}
	if s, ok := symbols[name]; ok {
		return &node{kind: nSymbol, text: s, variant: vRoman}
	}
	if s, ok := bigOperators[name]; ok {
		return &node{kind: nBigOp, text: s, variant: vRoman}
	}
	if operators[name] {
		return &node{kind: nOperator, text: name}
	}
	if a, ok := accents[name]; ok {
		return &node{kind: nAccent, text: a, kids: []*node{p.argument(depth)}}
	}
	switch name {
	case "frac", "dfrac", "tfrac", "cfrac":
		n := &node{kind: nFrac, kids: []*node{p.argument(depth), p.argument(depth)}}
		switch name {
		case "dfrac", "cfrac":
			n.text = "display"
		case "tfrac":
			n.text = "text"
		}
		return n
	case "binom", "dbinom", "tbinom":
		return &node{kind: nFrac, text: "binom", kids: []*node{p.argument(depth), p.argument(depth)}, left: "(", right: ")"}
	case "sqrt":
		var index *node
		p.skipSpace()
		if p.peek() == '[' {
			p.pos++
			start := p.pos
			for p.more() && p.src[p.pos] != ']' {
				p.pos++
			}
			if !p.more() {
				p.fail("missing ]")
			}
			inner := &parser{src: p.src[start:p.pos], variant: p.variant}
			index = inner.group(depth + 1)
			p.pos++
		}
		n := &node{kind: nSqrt, kids: []*node{p.argument(depth)}}
		if index != nil {
			n.kids = append(n.kids, index)
		}
		return n
	case "overline", "underline", "overbrace", "underbrace":
		return &node{kind: nLimits, text: name, kids: []*node{p.argument(depth)}}
	case "text", "textrm", "mbox", "textnormal", "textbf", "textit", "textsf", "texttt":
		v := vRoman
		switch name {
		case "textbf":
			v = vBold
		case "textit":
			v = vItalic
		case "textsf":
			v = vSans
		case "texttt":
			v = vMono
		}
		return &node{kind: nText, text: p.rawArgument(), variant: v}
	case "operatorname":
		return &node{kind: nOperator, text: p.rawArgument()}
	case "mathrm", "mathbf", "mathbb", "mathcal", "mathscr", "mathsf", "mathtt", "mathit", "boldsymbol", "bm", "mathbfit":
		saved := p.variant
		switch name {
		case "mathrm":
			p.variant = vRoman
		case "mathbf", "boldsymbol", "bm", "mathbfit":
			p.variant = vBold
		case "mathbb":
			p.variant = vBlackboard
		case "mathcal", "mathscr":
			p.variant = vCalligraphic
		case "mathsf":
			p.variant = vSans
		case "mathtt":
			p.variant = vMono
		case "mathit":
			p.variant = vItalic
		}
		arg := p.argument(depth)
		p.variant = saved
		return arg
	case "displaystyle", "textstyle", "scriptstyle", "scriptscriptstyle":
		return &node{kind: nStyle, text: name}
	case "limits", "nolimits", "relax", "protect", "big", "Big", "bigg", "Bigg":
		return nil
	case "left":
		left := p.delimiter()
		inner := p.group(depth + 1)
		if !p.atCommand("right") {
			p.fail("\\left without \\right")
		}
		p.pos += len("\\right")
		right := p.delimiter()
		return &node{kind: nDelimited, left: left, right: right, kids: []*node{inner}}
	case "right":
		p.fail("\\right without \\left")
	case "begin":
		return p.environment(depth)
	case "end":
		p.fail("\\end without \\begin")
	case "tag", "label", "nonumber", "notag":
		if name == "tag" || name == "label" {
			p.rawArgument()
		}
		return nil
	}
	p.fail("unknown command \\" + name)
	return nil
}

// rawArgument reads a braced argument as text, or one character.
func (p *parser) rawArgument() string {
	p.skipSpace()
	if !p.more() {
		p.fail("missing argument")
	}
	if p.peek() != '{' {
		c := p.src[p.pos]
		p.pos++
		return string(c)
	}
	p.pos++
	depth, start := 1, p.pos
	for p.more() {
		switch p.src[p.pos] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				s := string(p.src[start:p.pos])
				p.pos++
				return s
			}
		}
		p.pos++
	}
	p.fail("missing }")
	return ""
}

// delimiter reads the character after \left or \right.
func (p *parser) delimiter() string {
	p.skipSpace()
	if !p.more() {
		p.fail("missing delimiter")
	}
	c := p.src[p.pos]
	p.pos++
	if c == '\\' {
		start := p.pos
		if p.more() && unicode.IsLetter(p.src[p.pos]) {
			for p.more() && unicode.IsLetter(p.src[p.pos]) {
				p.pos++
			}
		} else if p.more() {
			p.pos++
		}
		name := string(p.src[start:p.pos])
		if s, ok := symbols[name]; ok {
			return s
		}
		p.fail("unknown delimiter \\" + name)
	}
	if c == '.' {
		return ""
	}
	return string(c)
}

// environment reads \begin{name} ... \end{name}: matrices and cases.
func (p *parser) environment(depth int) *node {
	name := strings.TrimSpace(p.rawArgument())
	left, right := "", ""
	switch name {
	case "matrix", "array", "aligned", "align", "align*", "gathered", "split", "eqnarray":
	case "pmatrix":
		left, right = "(", ")"
	case "bmatrix":
		left, right = "[", "]"
	case "Bmatrix":
		left, right = "{", "}"
	case "vmatrix":
		left, right = "|", "|"
	case "Vmatrix":
		left, right = "‖", "‖"
	case "cases":
		left = "{"
	default:
		p.fail("unknown environment " + name)
	}
	if name == "array" {
		p.skipSpace()
		if p.peek() == '{' {
			p.rawArgument() // the column spec
		}
	}
	m := &node{kind: nMatrix, text: name, left: left, right: right}
	var row []*node
	for {
		cell := p.group(depth + 1)
		row = append(row, cell)
		p.skipSpace()
		switch {
		case p.peek() == '&':
			p.pos++
		case p.peek() == '\\' && p.atBreak():
			p.pos += 2
			m.rows = append(m.rows, row)
			row = nil
		case p.peek() == '\\' && p.atCommand("end"):
			p.pos += len("\\end")
			if got := strings.TrimSpace(p.rawArgument()); got != name {
				p.fail("\\end{" + got + "} closes \\begin{" + name + "}")
			}
			if len(row) > 1 || len(row[0].kids) > 0 {
				m.rows = append(m.rows, row)
			}
			if len(m.rows) == 0 {
				m.rows = [][]*node{{{kind: nGroup}}}
			}
			return m
		default:
			p.fail("missing \\end{" + name + "}")
		}
	}
}
