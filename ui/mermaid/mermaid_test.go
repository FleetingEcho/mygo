package mermaid

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// nodes returns the boxes of a diagram's shapes that are filled as nodes are.
func nodes(d *Diagram) (out []ui.Rect) {
	for _, it := range d.items {
		if it.kind == itemShape && it.fill == colorFill {
			out = append(out, it.r)
		}
	}
	return out
}

func overlap(a, b ui.Rect) bool {
	return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}

// Each diagram compiles, keeps its nodes apart and within its size.
func TestCompile(t *testing.T) {
	for name, source := range map[string]string{
		"chain":     "graph TD\n  A --> B --> C",
		"shapes":    "flowchart LR\n  a[Rect] --- b(Round) --> c([Stadium]) --> d[[Sub]] --> e[(DB)] --> f((Circle))\n  g{Diamond} -.-> h{{Hex}} ==> i>Flag] --> j[/Slant/] --> k[\\Back\\] --o l[/Trap\\] --x m[\\Inv/]",
		"labels":    "graph TD\n  A{OK?} -->|yes| B[Ship it]\n  A -- no --> C[\"Fix (again)\"]\n  C -.not yet.-> A\n  B == done ==> D",
		"cycle":     "graph LR\n  A --> B\n  B --> C\n  C --> A\n  C --> C",
		"fan":       "graph TD\n  A & B --> C & D\n  A <--> D",
		"subgraphs": "graph TD\n  subgraph one [The first]\n    a1 --> a2\n  end\n  subgraph two\n    b1 --> b2\n  end\n  a2 --> b1\n  style a1 fill:#f00\n  classDef x fill:#000;",
		"chinese":   "flowchart BT\n  开始[开始<br/>处理] --> 结束((结束))",
		"sequence":  "sequenceDiagram\n  autonumber\n  participant A as Alice\n  actor B as Bob\n  A->>+B: Hello\n  Note over A,B: greeting\n  B-->>-A: Hi\n  alt ok\n    A->>A: think\n  else no\n    A-xB: stop\n  end\n  loop every day\n    B-)A: ping\n  end\n  Note right of B: tired\n  title: Talk",
	} {
		t.Run(name, func(t *testing.T) {
			d, err := Compile(source, 14)
			if err != nil {
				t.Fatal(err)
			}
			w, h := d.Size()
			if w <= 0 || h <= 0 || w > 4000 || h > 4000 {
				t.Fatalf("size %v x %v", w, h)
			}
			for _, it := range d.items {
				if it.kind == itemShape && (it.r.X < 0 || it.r.Y < 0 || it.r.X+it.r.W > w+0.5 || it.r.Y+it.r.H > h+0.5) {
					t.Errorf("shape %v outside %v x %v", it.r, w, h)
				}
			}
			if name != "sequence" {
				list := nodes(d)
				for i := range list {
					for j := i + 1; j < len(list); j++ {
						if overlap(list[i], list[j]) {
							t.Errorf("nodes %v and %v overlap", list[i], list[j])
						}
					}
				}
			}
		})
	}
}

// The direction says which way the ranks go.
func TestDirections(t *testing.T) {
	for direction, after := range map[string]func(a, b ui.Rect) bool{
		"TD": func(a, b ui.Rect) bool { return b.Y > a.Y },
		"BT": func(a, b ui.Rect) bool { return b.Y < a.Y },
		"LR": func(a, b ui.Rect) bool { return b.X > a.X },
		"RL": func(a, b ui.Rect) bool { return b.X < a.X },
	} {
		d, err := Compile("graph "+direction+"\n A --> B", 14)
		if err != nil {
			t.Fatal(err)
		}
		if n := nodes(d); len(n) != 2 || !after(n[0], n[1]) {
			t.Errorf("%s: %v", direction, n)
		}
	}
}

// What is not understood is an error, never a partial picture.
func TestRejects(t *testing.T) {
	for _, source := range []string{
		"", "sankey-beta\n a,b,1", "graph XY\n a", "graph TD\n a[open", "graph TD\n a --", "graph TD\n a b",
		"graph TD\n subgraph s\n a", "graph TD\n end", "sequenceDiagram\n else x", "sequenceDiagram\n A->>: x",
		"sequenceDiagram\n loop x\n A->>B: y", "sequenceDiagram\n what is this",
		"graph TD\n" + strings.Repeat(" a --> b\n", maxElements+1),
	} {
		if _, err := Compile(source, 14); err == nil {
			t.Errorf("compiled %q", source)
		}
	}
}

func FuzzCompile(f *testing.F) {
	f.Add("graph TD\n a[x] -->|y| b{z} & c\n subgraph s\n d\n end")
	f.Add("sequenceDiagram\n A->>+B: x\n Note left of A: y\n loop l\n B-->>-A: z\n end")
	f.Add("stateDiagram-v2\n [*] --> a\n state b {\n c --> [*]\n }\n note left of a : n")
	f.Add("classDiagram\n class A~T~ {\n +f()\n }\n A <|-- B : x")
	f.Add("erDiagram\n A ||--o{ B : has\n A {\n int id PK\n }")
	f.Add("pie title t\n \"a\" : 2")
	f.Add("gantt\n excludes weekends\n a :x, 2026-01-02, 3d\n b :after x, 1w")
	f.Add("mindmap\n r((a))\n  b\n   c")
	f.Add("flowchart\n subgraph s\n a\n end\n s --> s\n b@{ shape: diam } e@--> s")
	f.Fuzz(func(t *testing.T, source string) {
		if len(source) < 600 {
			Compile(source, 14)
		}
	})
}

// A participant's type does not become part of its name.
func TestTypedParticipant(t *testing.T) {
	d, err := Compile("sequenceDiagram\n participant A@{ \"type\": \"database\" } as Store\n A->>B: hi", 14)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(d.Labels(), "|"); got != "Store|B|hi" {
		t.Fatalf("labels %q", got)
	}
}

// Each kind of diagram draws the text of its source.
func TestKinds(t *testing.T) {
	for _, c := range []struct{ source, labels string }{
		{"stateDiagram-v2\n [*] --> A\n A --> B : go\n state B {\n  [*] --> C\n }\n note right of A : hi", "A B C hi go"},
		{"classDiagram\n class Animal {\n  <<abstract>>\n  +name String\n  +eat()* void\n }\n Animal <|-- Duck : is", "«abstract» Animal +name String +eat() void Duck is"},
		{"classDiagram\n class List~int~\n List~int~ \"1\" o-- \"*\" Item", "List<int> Item 1 *"},
		{"erDiagram\n A ||--o{ B : has\n A {\n  int id PK\n }", "A int id PK B has"},
		{"pie showData title T\n \"x\" : 1\n \"y\" : 3", "T x  25.0% (1) y  75.0% (3)"},
		{"gantt\n dateFormat YYYY-MM-DD\n section S\n one :a, 2026-01-02, 2d\n two :after a, 1w", "one two S"},
		{"mindmap\n root((R))\n  a\n   b\n  [c]", "R a b c"},
		{"flowchart LR\n subgraph S\n  A\n end\n B --> S\n S --> C@{ shape: cyl, label: \"D\" }", "A B D S"},
	} {
		d, err := Compile(c.source, 14)
		if err != nil {
			t.Errorf("%q: %v", c.source, err)
			continue
		}
		got := " " + strings.Join(d.Labels(), " ") + " "
		for want := range strings.FieldsSeq(c.labels) {
			if !strings.Contains(got, want) {
				t.Errorf("%q: no %q in %q", c.source, want, got)
			}
		}
		if w, h := d.Size(); w <= 0 || h <= 0 || w > 4000 || h > 4000 {
			t.Errorf("%q: size %v×%v", c.source, w, h)
		}
	}
}

// Days without work push a task out.
func TestGanttExcludesWeekends(t *testing.T) {
	bar := func(excludes string) float32 {
		d, err := Compile("gantt\n dateFormat YYYY-MM-DD\n"+excludes+" a :2026-01-02, 2d\n b :2026-01-02, 10d", 14)
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range d.items {
			if it.kind == itemSeries {
				return it.r.W
			}
		}
		t.Fatal("no bar")
		return 0
	}
	// 2 January 2026 is a Friday: two days of work end on the Tuesday.
	if plain, worked := bar(""), bar(" excludes weekends\n"); worked <= plain {
		t.Errorf("%v, not longer than %v", worked, plain)
	}
}

// Times of day alone follow one another as dates do.
func TestGanttTimesAfter(t *testing.T) {
	if _, err := Compile("gantt\n dateFormat HH:mm\n a :a1, 19:40, 20m\n b :a2, after a1, 30m\n c :after a1 a2, 10m", 14); err != nil {
		t.Fatal(err)
	}
}
