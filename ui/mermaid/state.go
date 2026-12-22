package mermaid

import (
	"fmt"
	"strings"
)

// graphBuilder gathers the nodes and links of a diagram drawn as a graph.
type graphBuilder struct{ flowGraph }

func newGraph() *graphBuilder {
	return &graphBuilder{flowGraph{direction: "TB", ids: map[string]int{}}}
}

// node returns the node named id, made in group when new.
func (g *graphBuilder) node(id string, group *flowGroup) (int, *flowNode) {
	n, ok := g.ids[id]
	if !ok {
		n = len(g.nodes)
		g.ids[id] = n
		g.nodes = append(g.nodes, &flowNode{id: id, label: id, shape: shapeRound, group: group})
	}
	return n, g.nodes[n]
}

func (g *graphBuilder) direct(s statement, direction string) error {
	switch direction {
	case "TB", "TD":
		g.direction = "TB"
	case "BT", "LR", "RL":
		g.direction = direction
	default:
		return s.errorf("unknown direction %q", direction)
	}
	return nil
}

func (g *graphBuilder) full() bool { return len(g.nodes)+len(g.edges) > maxElements }

func (d *Diagram) state(lines []statement) error {
	g := newGraph()
	var open []*flowGroup
	described := map[int]bool{}
	var note *flowNode
	notes := 0
	group := func() *flowGroup {
		if len(open) > 0 {
			return open[len(open)-1]
		}
		return nil
	}
	// state returns the state s names, [*] the start or the end of the
	// state around it.
	state := func(s string, from bool) int {
		s, _, _ = strings.Cut(strings.TrimSpace(s), ":::")
		if s != "[*]" {
			n, node := g.node(s, group())
			// A state named before the composite it is in moves into it.
			if node.group == nil {
				node.group = group()
			}
			return n
		}
		kind, shape := "start", shapeStart
		if !from {
			kind, shape = "end", shapeEnd
		}
		order := 0
		if o := group(); o != nil {
			order = o.order
		}
		n, node := g.node(fmt.Sprintf("[%s %d]", kind, order), group())
		node.label, node.shape = "", shape
		return n
	}
	describe := func(n int, text string) {
		node := g.nodes[n]
		if described[n] {
			node.label += "\n" + text
		} else {
			node.label, described[n] = text, true
		}
	}
	addNote := func(of string, text string) *flowNode {
		notes++
		target := state(of, true)
		n, node := g.node(fmt.Sprintf("[note %d]", notes), group())
		node.label, node.shape = text, shapeNote
		g.edges = append(g.edges, flowEdge{from: target, to: n, dashed: true, length: 1})
		return node
	}
	for _, s := range lines[1:] {
		if note != nil {
			if strings.EqualFold(s.text, "end note") {
				note = nil
			} else {
				note.label = strings.TrimPrefix(note.label+"\n"+labelText(s.text), "\n")
			}
			continue
		}
		word, rest, _ := strings.Cut(s.text, " ")
		rest = strings.TrimSpace(rest)
		switch {
		case word == "direction":
			if len(open) == 0 {
				if err := g.direct(s, rest); err != nil {
					return err
				}
			}
		case word == "classDef" || word == "class" || word == "style" || word == "scale" || word == "hide" ||
			word == "click" || word == "accTitle:" || word == "accDescr:" || s.text == "--":
		case s.text == "}":
			if len(open) == 0 {
				return s.errorf("} without a state")
			}
			open = open[:len(open)-1]
		case word == "note":
			side, tail, _ := strings.Cut(rest, " ")
			target, ok := strings.CutPrefix(tail, "of ")
			if side != "left" && side != "right" || !ok {
				return s.errorf("unknown note %q", s.text)
			}
			if of, text, ok := strings.Cut(target, ":"); ok {
				addNote(of, labelText(text))
			} else {
				note = addNote(target, "")
			}
		case word == "state":
			body, composite := strings.CutSuffix(rest, "{")
			body = strings.TrimSpace(body)
			name, title := body, ""
			if strings.HasPrefix(body, `"`) {
				quoted, after, ok := strings.Cut(body[1:], `"`)
				alias, as := strings.CutPrefix(strings.TrimSpace(after), "as ")
				if !ok || !as {
					return s.errorf("unknown state %q", body)
				}
				name, title = strings.TrimSpace(alias), labelText(quoted)
			}
			name, kind, _ := strings.Cut(name, "<<")
			name = strings.TrimSpace(name)
			if name == "" {
				return s.errorf("a state without a name")
			}
			if composite {
				if title == "" {
					title = name
				}
				gr := &flowGroup{id: name, title: title, order: len(g.groups) + 1, parent: group()}
				g.groups = append(g.groups, gr)
				open = append(open, gr)
				continue
			}
			n := state(name, true)
			switch strings.TrimSuffix(kind, ">>") {
			case "choice":
				g.nodes[n].shape, g.nodes[n].label = shapeDiamond, ""
			case "fork", "join":
				g.nodes[n].shape, g.nodes[n].label = shapeBar, ""
			case "":
				if title != "" {
					describe(n, title)
				}
			default:
				return s.errorf("unknown state kind %q", kind)
			}
		default:
			if from, tail, ok := strings.Cut(s.text, "-->"); ok {
				to, label, _ := strings.Cut(tail, ":")
				// A class after the state, A:::hot, is not a label.
				if styled, after, ok := strings.Cut(tail, ":::"); ok {
					_, label, _ = strings.Cut(after, ":")
					to = styled
				}
				if strings.TrimSpace(from) == "" || strings.TrimSpace(to) == "" {
					return s.errorf("a transition to nothing")
				}
				a := state(from, true)
				b := state(to, false)
				g.edges = append(g.edges, flowEdge{from: a, to: b, label: labelText(label), headTo: headArrow, length: 1})
			} else if name, text, ok := strings.Cut(s.text, ":"); ok && !strings.HasPrefix(text, "::") {
				describe(state(name, true), labelText(text))
			} else if !strings.ContainsAny(s.text, " \t") {
				state(s.text, true)
			} else {
				return s.errorf("unknown statement %q", s.text)
			}
		}
		if g.full() {
			return errTooLarge
		}
	}
	if len(open) > 0 || note != nil {
		return lines[len(lines)-1].errorf("a block without end")
	}
	if err := g.joinGroups(); err != nil {
		return lines[0].errorf("%s", err)
	}
	if len(g.nodes) == 0 {
		return lines[0].errorf("no states")
	}
	return d.layoutGraph(&g.flowGraph)
}
