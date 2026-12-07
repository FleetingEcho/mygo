package editor

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestMinimapRunsPreserveIndentAndSemanticKinds(t *testing.T) {
	line := "  func main()"
	tokens := []Token{{End: 2, Kind: TokenText}, {End: 6, Kind: TokenKeyword}, {End: 7, Kind: TokenText}, {End: 11, Kind: TokenFunction}}
	semantic := []SemanticToken{{Start: 7, End: 11, Kind: TokenProperty}}
	got := minimapRuns(line, tokens, semantic, 0)
	want := []minimapRun{
		{text: "  ", kind: TokenText},
		{text: "func", kind: TokenKeyword},
		{text: " ", kind: TokenText},
		{text: "main", kind: TokenProperty},
		{text: "()", kind: TokenText},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Minimap runs = %#v, want %#v", got, want)
	}
}

// besideMinimap shows state's editor with a minimap at its right.
func besideMinimap(state *State) *tester {
	tt := newTester(func() {
		ui.Row().Style(fillStyle).Children(func() {
			View(state).Style(style.Grow(1), style.Height(style.Fill))
			Minimap(state).Style(style.Width(86), style.Height(style.Fill)).Label("minimap overview")
		})
	}, 400, 500)
	tt.Frame()
	return tt
}

func center(t *testing.T, tt *tester, label string) ui.Point {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("%q not found among %q", label, tt.Texts())
	}
	return r.Center()
}

func TestMinimapRowsNavigate(t *testing.T) {
	state := &State{Buffer: NewBuffer("x\nlong")}
	tt := newTester(func() {
		Minimap(state).Style(style.Width(86))
	}, 320, 240)
	tt.Frame()
	short, shortOK := tt.Find("Go to line 1")
	long, longOK := tt.Find("Go to line 2")
	if !shortOK || !longOK {
		t.Fatalf("Minimap rows are missing: %q", tt.Texts())
	}
	if short.X != long.X || long.Y != short.Y+minimapRowStep {
		t.Fatalf("Minimap rows are not stacked and left-aligned: %+v, %+v", short, long)
	}
	if err := tt.Click("Go to line 2"); err != nil {
		t.Fatal(err)
	}
	if state.ScrollY() <= 0 {
		t.Fatal("clicking the Minimap did not reveal its document line")
	}
}

func TestMinimapDragScrollsEditorContinuously(t *testing.T) {
	state := &State{Buffer: NewBuffer(strings.Repeat("value\n", 200))}
	tt := besideMinimap(state)
	p := center(t, tt, "Go to line 1")
	down := ui.Point{X: p.X, Y: p.Y + 48}
	tt.Press(p.X, p.Y)
	tt.Move(down.X, down.Y)
	tt.Frame()
	if state.ScrollY() == 0 {
		t.Fatal("dragging inside the Minimap did not scroll the editor before release")
	}
	during := state.ScrollY()
	tt.Release(down.X, down.Y)
	tt.Frame()
	if math.Abs(state.ScrollY()-during) > 0.01 {
		t.Fatalf("releasing a Minimap drag changed the scroll: during=%v after=%v", during, state.ScrollY())
	}
	tt.Tester.Scroll(down, 0, 36)
	if state.ScrollY() <= during {
		t.Fatal("scrolling over the Minimap did not reach the editor")
	}
	if err := tt.Click("Go to line 1"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if state.ScrollY() != 0 {
		t.Fatalf("a click after a drag retained stale gesture state: scroll=%v", state.ScrollY())
	}
}

func TestMinimapCancelEndsDrag(t *testing.T) {
	state := &State{Buffer: NewBuffer(strings.Repeat("value\n", 200))}
	tt := besideMinimap(state)
	p := center(t, tt, "Go to line 1")
	tt.Press(p.X, p.Y)
	tt.Move(p.X, p.Y+36)
	tt.Frame()
	// The window losing the keyboard cancels the press.
	tt.SetFocused(false)
	tt.Frame()
	if state.minimapDrag.active {
		t.Fatal("canceled Minimap drag remained active")
	}
	tt.SetFocused(true)
	if err := tt.Click("Go to line 1"); err != nil {
		t.Fatal(err)
	}
	if state.ScrollY() != 0 {
		t.Fatalf("click after cancellation retained stale drag state: %v", state.ScrollY())
	}
}

// The rows light from what the view shows now, and the blank that the
// view scrolled into below the text's end lights its own block at the
// bottom of the minimap, as VS Code's.
func TestMinimapBandAtTheEndOfTheText(t *testing.T) {
	ct := newEditorTest(t, "", strings.Repeat("line\n", 100))
	ed := &ct.st.ed
	rows := 10
	ct.st.SetScrollY(0)
	ct.tt.Frame()
	first, last, blank := minimapBand(ed, rows, 100)
	if first != 0 || last >= rows || blank != 0 {
		t.Fatalf("at the top: rows %d..%d, blank %v", first, last, blank)
	}
	ct.st.SetScrollY(ed.scrollMax())
	ct.tt.Frame()
	_, last, blank = minimapBand(ed, rows, 100)
	if last != rows-1 {
		t.Fatalf("at the end the last row lit is %d", last)
	}
	if blank <= 0 {
		t.Fatal("the blank below the text's end lights nothing")
	}
}

// A drag from the blank block below the text keeps following the finger
// however far the text is above it: the block stays through its own
// gesture.
func TestMinimapDragFromBlankFollowsTheFinger(t *testing.T) {
	state := &State{Buffer: NewBuffer(strings.Repeat("value\n", 3000))}
	tt := besideMinimap(state)
	state.SetScrollY(state.ed.scrollMax())
	tt.Frame()
	tt.Frame()
	_, _, blankDIP := minimapBand(&state.ed, 76, state.Buffer.LineCount())
	if blankDIP <= 0 {
		t.Fatal("no blank block at the end of the text")
	}
	x, y := float32(357), float32(minimapPadY+76*minimapRowStep+2)
	tt.Press(x, y)
	was := state.ScrollY()
	for step := 1; step <= 4; step++ {
		tt.Move(x, y-float32(3*step))
		tt.Frame()
		now := state.ScrollY()
		if now >= was {
			t.Fatalf("the drag stopped following the finger at step %d: %v -> %v", step, was, now)
		}
		was = now
	}
	tt.Release(x, y-12)
}

// A click below the last row of the minimap, where no code is, takes the
// view to the end of the text and lights the rows that show it.
func TestMinimapClickBelowTheRowsGoesToTheEnd(t *testing.T) {
	state := &State{Buffer: NewBuffer(strings.Repeat("value\n", 300))}
	tt := besideMinimap(state)
	tt.ClickAt(357, 490)
	tt.Frame()
	want := max(0, state.ed.view.heights.total()-float64(state.ed.viewH))
	if state.ScrollY() != want {
		t.Fatalf("the click took the view to %v, want the end at %v", state.ScrollY(), want)
	}
	_, last, _ := minimapBand(&state.ed, 76, state.Buffer.LineCount())
	if last != 75 {
		t.Fatalf("the end lights the rows through %d, want the last", last)
	}
}

// The rows painted follow the editor as it scrolls.
func TestMinimapLightsTheRowsInView(t *testing.T) {
	state := &State{Buffer: NewBuffer(strings.Repeat("value\n", 76*4))}
	tt := besideMinimap(state)
	m := state.ed.minimaps[0]
	if !m.rows[0].lit || m.rows[60].lit {
		t.Fatalf("at the top, row 0 lit %v and row 60 lit %v", m.rows[0].lit, m.rows[60].lit)
	}
	tt.Tester.Scroll(ui.Point{X: 100, Y: 100}, 0, 3000)
	tt.Frame()
	if m.rows[0].lit {
		t.Fatal("scrolled away, the first row stays lit")
	}
}
