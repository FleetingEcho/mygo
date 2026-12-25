package mermaid

import (
	"encoding/xml"
	"io"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSVG(t *testing.T) {
	theme := ThemeOf(ui.LightTheme())
	for _, source := range []string{
		"graph LR\n A[\"<script>alert(1)</script> & x\"] -.->|x onload=y| B{b}\n B --> C([c])\n C --o D((d))\n D --> E[(e)]\n E --x F[[f]]",
		"sequenceDiagram\n A->>B: hi\n Note over A: n",
		"stateDiagram-v2\n [*] --> A\n A --> [*]",
		"classDiagram\n Animal <|-- Duck\n Duck *-- Wing",
		"erDiagram\n A ||--o{ B : has",
		"pie\n \"a\" : 1\n \"b\" : 2",
		"pie\n \"all\" : 1",
		"gantt\n section S\n one :a, 2026-01-02, 2d",
		"mindmap\n root((R))\n  a",
	} {
		d, err := Compile(source, 14)
		if err != nil {
			t.Errorf("%q: %v", source, err)
			continue
		}
		svg := d.SVG(theme)
		var said strings.Builder
		for r := xml.NewDecoder(strings.NewReader(svg)); ; {
			token, err := r.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("%q: %v in %s", source, err, svg)
			}
			switch token := token.(type) {
			case xml.StartElement:
				switch token.Name.Local {
				case "svg", "path", "rect", "text":
				default:
					t.Errorf("%q wrote <%s>", source, token.Name.Local)
				}
				for _, a := range token.Attr {
					if strings.HasPrefix(a.Name.Local, "on") || strings.Contains(a.Value, "NaN") || strings.Contains(a.Value, "Inf") {
						t.Errorf("%q wrote %s=%q", source, a.Name.Local, a.Value)
					}
				}
			case xml.CharData:
				said.Write(token)
			}
		}
		for _, label := range d.Labels() {
			for line := range strings.SplitSeq(label, "\n") {
				if !strings.Contains(said.String(), strings.TrimSpace(line)) {
					t.Errorf("%q does not say %q: %s", source, line, said.String())
				}
			}
		}
	}
}
