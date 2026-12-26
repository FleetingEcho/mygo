package editor

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// A drag held past the top or the bottom keeps scrolling in wrapped text
// while the app shows a note, cut to the room left, at the end of the caret's
// line: the note going from line to line leaves their rows as they were.
func TestDragScrollsPastANoteOnTheCaretsLine(t *testing.T) {
	var b strings.Builder
	for i := range 120 {
		if i%4 == 0 {
			b.WriteString("<tr>\n")
			continue
		}
		fmt.Fprintf(&b, "  line %d %s\n", i, strings.Repeat("of words that wrap ", 3+i%11))
	}
	for _, width := range []float32{250, 600} {
		for _, down := range []bool{false, true} {
			t.Run(fmt.Sprintf("%v/down=%v", width, down), func(t *testing.T) {
				st := &State{Buffer: NewBuffer(b.String()), SoftWrap: true}
				tt := newTester(func() {
					ui.Watch(func() int { return st.CursorPos().Line }, func(line, _ int) {
						st.SetInlays([]Inlay{{
							Offset: st.Buffer.Snapshot().LineEnd(line), Trailing: true, Ellipsis: "…",
							Text: "  someone, 20 hours ago • docs(readme): show the latest features and a new demo",
						}})
					})
					focus(View(st).Style(fillStyle))
				}, width, 400)
				tt.Frame()
				st.ed.setScroll(st.ed.rowTop(60))
				tt.Frame()
				tt.Press(150, 200)
				y := float32(-12)
				if down {
					y = 412
				}
				tt.Move(150, y)
				last := st.ed.scrollY
				for i := range 1500 {
					tt.Advance(16 * time.Millisecond)
					now := st.ed.scrollY
					if down && now < last-1 || !down && now > last+1 {
						t.Fatalf("step %d scrolled back, from %v to %v", i, last, now)
					}
					last = now
					for line, r := range st.ed.rows {
						next, l := st.ed.rows[line+1], st.ed.view.lines.m[line]
						if next == nil || l == nil {
							continue
						}
						if h := next.el.Bounds().Y - r.el.Bounds().Y; h < float32(len(l.rows))*l.rowHeight-1 {
							t.Fatalf("step %d: line %d of %d rows is %v high", i, line, len(l.rows), h)
						}
					}
				}
				if end := st.ed.scrollMax(); down && last < end-1 || !down && last > 0 {
					t.Fatalf("the drag stopped at %v of %v", last, end)
				}
			})
		}
	}
}
