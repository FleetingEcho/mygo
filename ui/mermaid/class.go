package mermaid

import (
	"regexp"
	"strings"
)

// relation is a relation of two classes: A "1" <|-- "*" B : label.
var relation = regexp.MustCompile(`^([^\s"<>*]+?)\s*(?:"([^"]*)"\s*)?(<\||\|>|<|>|\*|o)?(--|\.\.)(<\||\|>|<|>|\*|o)?\s*(?:"([^"]*)"\s*)?([^\s":<>*|]+)\s*(?::\s*(.*))?$`)

var classHeads = map[string]headKind{
	"": headNone, "<|": headTriangle, "|>": headTriangle, "<": headOpen, ">": headOpen, "*": headDiamond, "o": headDiamondOpen,
}

// className reads a class's name: List~int~["A list"] is the class List,
// shown as List<int>, or as its label.
func className(s string) (id, title string) {
	s, _, _ = strings.Cut(strings.TrimSpace(s), ":::")
	if name, label, ok := strings.Cut(s, "["); ok && strings.HasSuffix(label, "]") {
		id, _ = className(name)
		return id, labelText(strings.TrimSuffix(label, "]"))
	}
	s = strings.Trim(s, "`")
	id, _, _ = strings.Cut(s, "~")
	return id, generics(s)
}

// generics writes List~int~ as List<int>.
func generics(s string) string {
	for {
		i := strings.IndexByte(s, '~')
		j := strings.LastIndexByte(s, '~')
		if i < 0 || j <= i {
			return s
		}
		s = s[:i] + "<" + generics(s[i+1:j]) + ">" + s[j+1:]
	}
}

func (d *Diagram) class(lines []statement) error {
	g := newGraph()
	var space *flowGroup
	class := func(name string) *flowNode {
		id, title := className(name)
		_, n := g.node(id, space)
		if n.table == nil {
			n.table = &nodeTable{title: title, sections: make([][][]string, 2)}
			n.shape = shapeRect
		} else if title != id {
			n.table.title = title
		}
		return n
	}
	member := func(n *flowNode, s string) {
		s = strings.TrimSpace(s)
		if kind, ok := strings.CutPrefix(s, "<<"); ok {
			n.table.stereotype = strings.TrimSuffix(kind, ">>")
			return
		}
		if s == "" {
			return
		}
		// Methods have parentheses; $ and * mark static and abstract ones.
		i := 0
		if strings.Contains(s, "(") {
			i = 1
			s = strings.NewReplacer(")*", ")", ")$", ")").Replace(s)
		}
		n.table.sections[i] = append(n.table.sections[i], []string{generics(strings.TrimRight(s, "$*"))})
	}
	var body *flowNode
	notes := 0
	for _, s := range lines {
		if body != nil {
			if s.text == "}" {
				body = nil
			} else {
				member(body, s.text)
			}
			continue
		}
		word, rest, _ := strings.Cut(s.text, " ")
		rest = strings.TrimSpace(rest)
		switch {
		case word == "direction":
			if err := g.direct(s, rest); err != nil {
				return err
			}
		case word == "classDef" || word == "cssClass" || word == "style" || word == "click" || word == "link" ||
			word == "callback" || word == "accTitle:" || word == "accDescr:":
		case word == "namespace":
			name, ok := strings.CutSuffix(rest, "{")
			if !ok || space != nil {
				return s.errorf("unknown namespace %q", rest)
			}
			name = strings.TrimSpace(name)
			space = &flowGroup{id: "namespace " + name, title: name, order: len(g.groups) + 1}
			g.groups = append(g.groups, space)
		case s.text == "}":
			if space == nil {
				return s.errorf("} without a block")
			}
			space = nil
		case word == "class":
			name, ok := strings.CutSuffix(rest, "{")
			name, closed := strings.CutSuffix(strings.TrimSpace(name), "{}")
			kind := ""
			if before, after, found := strings.Cut(name, "<<"); found {
				name, kind = before, strings.TrimSuffix(strings.TrimSpace(after), ">>")
			}
			n := class(name)
			if kind != "" {
				n.table.stereotype = kind
			}
			if ok && !closed {
				body = n
			}
		case strings.HasPrefix(word, "<<"):
			kind, name, ok := strings.Cut(s.text[2:], ">>")
			if !ok || strings.TrimSpace(name) == "" {
				return s.errorf("unknown statement %q", s.text)
			}
			class(name).table.stereotype = kind
		case word == "note":
			target := ""
			if after, ok := strings.CutPrefix(rest, "for "); ok {
				target, rest, _ = strings.Cut(after, " ")
			}
			notes++
			n, node := g.node("[note "+string(rune('0'+notes%10))+strings.Repeat("'", notes/10)+"]", space)
			node.label, node.shape = labelText(rest), shapeNote
			if target != "" {
				class(target)
				id, _ := className(target)
				g.edges = append(g.edges, flowEdge{from: g.ids[id], to: n, dashed: true, length: 1})
			}
		default:
			if m := relation.FindStringSubmatch(s.text); m != nil {
				class(m[1])
				class(m[7])
				a, _ := className(m[1])
				b, _ := className(m[7])
				g.edges = append(g.edges, flowEdge{from: g.ids[a], to: g.ids[b], headFrom: classHeads[m[3]], headTo: classHeads[m[5]],
					dashed: m[4] == "..", fromText: m[2], toText: m[6], label: labelText(m[8]), length: 1})
			} else if name, text, ok := strings.Cut(s.text, ":"); ok && !strings.ContainsAny(strings.TrimSpace(name), " \t") {
				member(class(name), text)
			} else {
				return s.errorf("unknown statement %q", s.text)
			}
		}
		if g.full() {
			return errTooLarge
		}
	}
	if body != nil || space != nil {
		return lines[len(lines)-1].errorf("a block without end")
	}
	if len(g.nodes) == 0 {
		return statement{line: 1}.errorf("no classes")
	}
	return d.layoutGraph(&g.flowGraph)
}
