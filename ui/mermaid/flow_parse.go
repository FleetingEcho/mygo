package mermaid

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type flowNode struct {
	id, label string
	shape     shapeKind
	shaped    bool // a statement gave it its shape and label
	group     *flowGroup
	// table is the compartments of a class or an entity, nil for a node of
	// one label.
	table *nodeTable
}

type flowEdge struct {
	from, to         int
	label            string
	dashed, thick    bool
	hidden           bool
	headFrom, headTo headKind
	// length is how many ranks the edge spans at least: one, and one for
	// each extra character of its arrow.
	length int
	// fromText and toText are written beside the ends, as cardinalities.
	fromText, toText string
	// fromGroup and toGroup are the subgraphs the edge joins, its from and
	// to then a member of each.
	fromGroup, toGroup *flowGroup
}

type flowGroup struct {
	id, title string
	parent    *flowGroup
	order     int
}

type flowGraph struct {
	direction string // TB, BT, LR or RL
	nodes     []*flowNode
	ids       map[string]int
	edges     []flowEdge
	groups    []*flowGroup
}

func parseFlow(lines []statement) (*flowGraph, error) {
	g := &flowGraph{direction: "TB", ids: map[string]int{}}
	if head := strings.Fields(lines[0].text); len(head) > 1 {
		switch head[1] {
		case "TB", "TD":
		case "BT", "LR", "RL":
			g.direction = head[1]
		default:
			return nil, lines[0].errorf("unknown direction %q", head[1])
		}
	}
	var open []*flowGroup
	edgeIDs := map[string]bool{}
	for _, s := range lines[1:] {
		// e1@{ animate: true } styles the edge named e1.
		if id, _, ok := strings.Cut(s.text, "@{"); ok && edgeIDs[id] {
			continue
		}
		if id := edgeID.FindStringSubmatch(s.text); id != nil {
			edgeIDs[id[1]] = true
			s.text = strings.Replace(s.text, id[1]+"@", "", 1)
		}
		word, rest, _ := strings.Cut(s.text, " ")
		switch word {
		case "style", "classDef", "class", "linkStyle", "click", "accTitle:", "accDescr:":
			continue
		case "direction":
			// A subgraph's own direction is not followed.
			continue
		case "subgraph":
			group := &flowGroup{order: len(g.groups) + 1}
			rest = strings.TrimSpace(rest)
			if id, title, ok := strings.Cut(rest, "["); ok && strings.HasSuffix(title, "]") {
				group.id, group.title = strings.TrimSpace(id), labelText(strings.TrimSuffix(title, "]"))
			} else {
				group.id, group.title = rest, labelText(rest)
			}
			if len(open) > 0 {
				group.parent = open[len(open)-1]
			}
			g.groups = append(g.groups, group)
			open = append(open, group)
			continue
		case "end":
			if rest == "" {
				if len(open) == 0 {
					return nil, s.errorf("end without subgraph")
				}
				open = open[:len(open)-1]
				continue
			}
		}
		var group *flowGroup
		if len(open) > 0 {
			group = open[len(open)-1]
		}
		if err := g.chain(s, group); err != nil {
			return nil, err
		}
		if len(g.nodes)+len(g.edges) > maxElements {
			return nil, errTooLarge
		}
	}
	if len(open) > 0 {
		return nil, lines[len(lines)-1].errorf("subgraph without end")
	}
	if err := g.joinGroups(); err != nil {
		return nil, lines[0].errorf("%s", err)
	}
	if len(g.nodes) == 0 {
		return nil, lines[0].errorf("no nodes")
	}
	return g, nil
}

// chain reads a statement: nodes, joined by links.
func (g *flowGraph) chain(s statement, group *flowGroup) error {
	rest := s.text
	from, rest, err := g.nodesAt(s, rest, group)
	if err != nil {
		return err
	}
	for strings.TrimSpace(rest) != "" {
		var e flowEdge
		e, rest, err = linkAt(s, strings.TrimSpace(rest))
		if err != nil {
			return err
		}
		var to []int
		to, rest, err = g.nodesAt(s, rest, group)
		if err != nil {
			return err
		}
		for _, a := range from {
			for _, b := range to {
				if len(g.edges) > maxElements {
					return errTooLarge
				}
				edge := e
				edge.from, edge.to = a, b
				g.edges = append(g.edges, edge)
			}
		}
		from = to
	}
	return nil
}

// nodesAt reads the nodes at the start of s, joined by "&".
func (g *flowGraph) nodesAt(st statement, s string, group *flowGroup) ([]int, string, error) {
	var out []int
	for {
		n, rest, err := g.nodeAt(st, strings.TrimSpace(s), group)
		if err != nil {
			return nil, "", err
		}
		out = append(out, n)
		s = strings.TrimSpace(rest)
		if !strings.HasPrefix(s, "&") {
			return out, s, nil
		}
		s = s[1:]
	}
}

// brackets are what stands around the label of each shape, the longer first.
var brackets = []struct {
	open, close string
	shape       shapeKind
}{
	{"(((", ")))", shapeCircle},
	{"([", "])", shapeStadium},
	{"[[", "]]", shapeSubroutine},
	{"[(", ")]", shapeCylinder},
	{"((", "))", shapeCircle},
	{"{{", "}}", shapeHexagon},
	{"[/", "/]", shapeSlant},
	{`[\`, `\]`, shapeBackSlant},
	{"[/", `\]`, shapeTrapezoid},
	{`[\`, "/]", shapeInverted},
	{"(", ")", shapeRound},
	{"[", "]", shapeRect},
	{"{", "}", shapeDiamond},
	{">", "]", shapeFlag},
}

func (g *flowGraph) nodeAt(st statement, s string, group *flowGroup) (int, string, error) {
	i := 0
	for i < len(s) {
		r, size := utf8.DecodeRuneInString(s[i:])
		// A dash or a dot is of an id only between its letters: a-b.
		if r == '-' || r == '.' {
			next, _ := utf8.DecodeRuneInString(s[i+size:])
			if i == 0 || !idRune(next) {
				break
			}
		} else if !idRune(r) {
			break
		}
		i += size
	}
	if i == 0 {
		return 0, "", st.errorf("expected a node at %q", s)
	}
	id, rest := s[:i], s[i:]
	n, ok := g.ids[id]
	if !ok {
		n = len(g.nodes)
		g.ids[id] = n
		g.nodes = append(g.nodes, &flowNode{id: id, label: id})
	}
	node := g.nodes[n]
	if group != nil && node.group == nil {
		node.group = group
	}
	if strings.HasPrefix(rest, "@{") {
		end := closing(rest[2:], "}")
		if end < 0 {
			return 0, "", st.errorf("unclosed attributes at %q", rest)
		}
		node.attributes(rest[2 : 2+end])
		rest = rest[end+3:]
	}
	for _, b := range brackets {
		if !strings.HasPrefix(rest, b.open) {
			continue
		}
		body := rest[len(b.open):]
		end := closing(body, b.close)
		if end < 0 {
			continue
		}
		node.shape, node.shaped, node.label = b.shape, true, labelText(body[:end])
		rest = body[end+len(b.close):]
		break
	}
	if r := strings.TrimSpace(rest); r != "" && (r[0] == '[' || r[0] == '(' || r[0] == '{') {
		return 0, "", st.errorf("unclosed label at %q", r)
	}
	// A class named after the node, A:::important, is styling.
	if strings.HasPrefix(rest, ":::") {
		rest = strings.TrimLeftFunc(rest[3:], func(r rune) bool { return idRune(r) || r == '-' })
	}
	return n, rest, nil
}

var edgeID = regexp.MustCompile(`(?:^|\s)([A-Za-z_]\w*)@[-=.<ox~]`)

// shapeNames are the shapes @{ shape: … } names that draw as their own; the
// others draw as rectangles.
var shapeNames = map[string]shapeKind{
	"rounded": shapeRound, "event": shapeRound, "stadium": shapeStadium, "terminal": shapeStadium, "pill": shapeStadium,
	"subproc": shapeSubroutine, "subprocess": shapeSubroutine, "subroutine": shapeSubroutine, "fr-rect": shapeSubroutine,
	"cyl": shapeCylinder, "cylinder": shapeCylinder, "database": shapeCylinder, "db": shapeCylinder,
	"circle": shapeCircle, "circ": shapeCircle, "dbl-circ": shapeCircle, "diam": shapeDiamond, "diamond": shapeDiamond,
	"decision": shapeDiamond, "question": shapeDiamond, "hex": shapeHexagon, "hexagon": shapeHexagon,
	"odd": shapeFlag, "lean-r": shapeSlant, "lean-right": shapeSlant, "lean-l": shapeBackSlant, "lean-left": shapeBackSlant,
	"trap-b": shapeTrapezoid, "trapezoid": shapeTrapezoid, "trap-t": shapeInverted, "inv-trapezoid": shapeInverted,
}

// attributes reads what stands in @{ }: the shape and the label.
func (n *flowNode) attributes(s string) {
	for _, pair := range splitOutside(s, ',') {
		key, value, _ := strings.Cut(pair, ":")
		value = strings.TrimSpace(value)
		switch strings.TrimSpace(key) {
		case "shape":
			n.shape, n.shaped = shapeNames[strings.Trim(value, `"`)], true
		case "label":
			n.label = labelText(value)
		}
	}
}

// joinGroups turns the links to a subgraph's name into links to the
// subgraph: the nodes made for the name go, and each such edge joins a member
// of the group, one no edge within it leads to, or from.
func (g *flowGraph) joinGroups() error {
	groups := map[int]*flowGroup{}
	for _, group := range g.groups {
		if n, ok := g.ids[group.id]; ok {
			groups[n] = group
		}
	}
	if len(groups) == 0 {
		return nil
	}
	member := func(group *flowGroup, into bool) (int, bool) {
		first := -1
		for n, node := range g.nodes {
			if groups[n] != nil || !within(node.group, group) {
				continue
			}
			if first < 0 {
				first = n
			}
			led := slices.ContainsFunc(g.edges, func(e flowEdge) bool {
				a, b := e.from, e.to
				if !into {
					a, b = b, a
				}
				return b == n && a != n && groups[a] == nil && within(g.nodes[a].group, group)
			})
			if !led {
				return n, true
			}
		}
		return first, first >= 0
	}
	for i := range g.edges {
		e := &g.edges[i]
		if group := groups[e.from]; group != nil {
			n, ok := member(group, false)
			if !ok {
				return fmt.Errorf("the subgraph %q is empty", group.id)
			}
			e.from, e.fromGroup = n, group
		}
		if group := groups[e.to]; group != nil {
			n, ok := member(group, true)
			if !ok {
				return fmt.Errorf("the subgraph %q is empty", group.id)
			}
			e.to, e.toGroup = n, group
		}
	}
	// The nodes of the groups' names go.
	moved := make([]int, len(g.nodes))
	var kept []*flowNode
	for n, node := range g.nodes {
		moved[n] = len(kept)
		if groups[n] == nil {
			kept = append(kept, node)
		}
	}
	g.nodes = kept
	for i := range g.edges {
		g.edges[i].from, g.edges[i].to = moved[g.edges[i].from], moved[g.edges[i].to]
	}
	return nil
}

func idRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' }

// closing returns where close is in s, outside quotes, or -1.
func closing(s, close string) int {
	quoted := false
	for i := 0; i < len(s); i++ {
		if s[i] == '"' {
			quoted = !quoted
		} else if !quoted && strings.HasPrefix(s[i:], close) {
			return i
		}
	}
	return -1
}

// linkAt reads the link at the start of s: --> --- -.-> ==> --o <--> ~~~ and
// their longer forms, with a label as -->|text| or -- text -->.
func linkAt(st statement, s string) (flowEdge, string, error) {
	var e flowEdge
	bad := func() (flowEdge, string, error) { return e, "", st.errorf("expected a link at %q", s) }
	i := 0
	// The head at the start, as of <--> or o--o.
	if len(s) > 1 && (s[0] == '<' || s[0] == 'o' || s[0] == 'x') && (s[1] == '-' || s[1] == '=' || s[1] == '.') {
		e.headFrom = map[byte]headKind{'<': headArrow, 'o': headCircle, 'x': headCross}[s[0]]
		i = 1
	}
	body := func(from int) int {
		j := from
		for j < len(s) && strings.IndexByte("-=.~", s[j]) >= 0 {
			j++
		}
		return j
	}
	j := body(i)
	if j-i < 2 {
		return bad()
	}
	first := s[i:j]
	head := func(k int) (headKind, int) {
		if k < len(s) {
			switch s[k] {
			case '>':
				return headArrow, k + 1
			case 'o':
				return headCircle, k + 1
			case 'x':
				return headCross, k + 1
			}
		}
		return headNone, k
	}
	var k int
	e.headTo, k = head(j)
	stroke := first
	// "-- text -->": the first part opens a label when it has no head and is
	// only two long, and a matching part closes it.
	if e.headTo == headNone && (first == "--" || first == "==" || first == "-.") {
		closers := map[string]string{"--": "--", "==": "==", "-.": ".-"}
		at := closing(s[j:], closers[first])
		if at < 0 {
			return bad()
		}
		e.label = labelText(s[j : j+at])
		end := body(j + at)
		stroke = first + s[j+at:end]
		e.headTo, k = head(end)
	}
	if rest := strings.TrimSpace(s[k:]); strings.HasPrefix(rest, "|") {
		end := closing(rest[1:], "|")
		if end < 0 {
			return bad()
		}
		e.label = labelText(rest[1 : 1+end])
		s, k = rest[end+2:], 0
	}
	e.dashed = strings.Contains(stroke, ".")
	e.thick = strings.Contains(stroke, "=")
	e.hidden = strings.HasPrefix(stroke, "~")
	// --> and --- are one rank long; each further character adds one.
	length := len(first)
	switch {
	case e.dashed:
		length = strings.Count(stroke, ".")
	case e.headTo == headNone:
		length -= 2
	default:
		length--
	}
	e.length = min(max(length, 1), 8)
	return e, s[k:], nil
}
