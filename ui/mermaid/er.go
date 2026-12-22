package mermaid

import (
	"regexp"
	"strings"
)

// relationship is one of two entities: A ||--o{ B : places.
var relationship = regexp.MustCompile(`^("[^"]*"|[^\s|}{"]+)\s*(\|o|\|\||\}o|\}\|)(--|\.\.)(o\||\|\||o\{|\|\{)\s*("[^"]*"|[^\s:"|{}]+)\s*(?::\s*(.*))?$`)

var cardinalities = map[string]headKind{
	"|o": headZeroOne, "||": headOne, "}o": headZeroMany, "}|": headOneMany,
	"o|": headZeroOne, "o{": headZeroMany, "|{": headOneMany,
}

var attribute = regexp.MustCompile(`^(\S+)\s+(\S+)\s*((?:PK|FK|UK)(?:\s*,\s*(?:PK|FK|UK))*)?\s*(?:"([^"]*)")?$`)

func (d *Diagram) entities(lines []statement) error {
	g := newGraph()
	entity := func(name string) (int, *flowNode) {
		name = strings.TrimSpace(name)
		id, title := name, strings.Trim(name, `"`)
		if before, after, ok := strings.Cut(name, "["); ok && strings.HasSuffix(after, "]") {
			id, title = before, labelText(strings.TrimSuffix(after, "]"))
		}
		id = strings.Trim(id, `"`)
		n, node := g.node(id, nil)
		if node.table == nil {
			node.table = &nodeTable{title: title}
			node.shape = shapeRect
		} else if title != id {
			node.table.title = title
		}
		return n, node
	}
	var body *flowNode
	for _, s := range lines {
		if body != nil {
			if s.text == "}" {
				body = nil
				continue
			}
			m := attribute.FindStringSubmatch(s.text)
			if m == nil {
				return s.errorf("unknown attribute %q", s.text)
			}
			if len(body.table.sections) == 0 {
				body.table.sections = make([][][]string, 1)
			}
			row := []string{m[1], m[2], m[3], m[4]}
			body.table.sections[0] = append(body.table.sections[0], row)
			continue
		}
		word, rest, _ := strings.Cut(s.text, " ")
		switch {
		case word == "direction":
			if err := g.direct(s, strings.TrimSpace(rest)); err != nil {
				return err
			}
		case word == "classDef" || word == "class" || word == "style" || word == "title" ||
			word == "accTitle:" || word == "accDescr:":
		default:
			if m := relationship.FindStringSubmatch(s.text); m != nil {
				a, _ := entity(m[1])
				b, _ := entity(m[5])
				g.edges = append(g.edges, flowEdge{from: a, to: b, headFrom: cardinalities[m[2]], headTo: cardinalities[m[4]],
					dashed: m[3] == "..", label: labelText(m[6]), length: 1})
			} else if name, ok := strings.CutSuffix(s.text, "{"); ok {
				_, body = entity(name)
			} else if name, ok := strings.CutSuffix(s.text, "{}"); ok {
				entity(name)
			} else if !strings.ContainsAny(s.text, " \t{}|") {
				entity(s.text)
			} else {
				return s.errorf("unknown statement %q", s.text)
			}
		}
		if g.full() {
			return errTooLarge
		}
	}
	if body != nil {
		return lines[len(lines)-1].errorf("an entity without end")
	}
	if len(g.nodes) == 0 {
		return statement{line: 1}.errorf("no entities")
	}
	return d.layoutGraph(&g.flowGraph)
}
