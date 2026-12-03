package main

import (
	"bytes"
	"fmt"
	"log"
	"math/rand"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
	"github.com/egoist/mygo/ui/richtext"
)

// The source and the visual pane are two spellings of one document. These
// tests drive random user input into one pane and check, after every step,
// that the other still reads back as the same document and that no
// synchronization failed. Seeds are fixed: a failure names the seed and the
// steps that reach it.

// fuzzSeeds is how many seeds each preset runs: a few for every test run, more
// for a deep search, as MYGO_FUZZ_SEEDS=300 go test -run TestRandom.
func fuzzSeeds() int64 {
	if n, err := strconv.Atoi(os.Getenv("MYGO_FUZZ_SEEDS")); err == nil && n > 0 {
		return int64(n)
	}
	return 14
}

func normalized(s string) string { return strings.Join(strings.Fields(s), " ") }

type step struct {
	name string
	run  func(tt *ui.Tester)
}

func visualSteps() []step {
	key := func(mods ui.Modifiers, k ui.Key) func(*ui.Tester) {
		return func(tt *ui.Tester) { tt.Key(mods, k) }
	}
	typed := func(k ui.Key, text string) func(*ui.Tester) {
		return func(tt *ui.Tester) { tt.TypeKey(0, k, text) }
	}
	paste := func(text string) func(*ui.Tester) {
		return func(tt *ui.Tester) {
			tt.SetClipboard(text)
			tt.Key(ui.Cmd, ui.KeyV)
		}
	}
	selectBack := func(n int, then ui.Key, mods ui.Modifiers) func(*ui.Tester) {
		return func(tt *ui.Tester) {
			for range n {
				tt.Key(ui.Shift, ui.KeyLeft)
			}
			tt.Key(mods, then)
		}
	}
	return []step{
		{"1", typed(ui.Key1, "1")}, {"a", typed(ui.KeyA, "a")}, {"d", typed(ui.KeyD, "d")},
		{"space", typed(ui.KeySpace, " ")}, {"space", typed(ui.KeySpace, " ")},
		{"enter", key(0, ui.KeyEnter)}, {"enter", key(0, ui.KeyEnter)}, {"enter", key(0, ui.KeyEnter)},
		{"backspace", key(0, ui.KeyBackspace)}, {"delete", key(0, ui.KeyDelete)},
		{"up", key(0, ui.KeyUp)}, {"down", key(0, ui.KeyDown)}, {"left", key(0, ui.KeyLeft)}, {"right", key(0, ui.KeyRight)},
		{"home", key(0, ui.KeyHome)}, {"end", key(0, ui.KeyEnd)},
		{"undo", key(ui.Cmd, ui.KeyZ)}, {"redo", key(ui.Cmd|ui.Shift, ui.KeyZ)},
		{"paste word", paste("pasted words")}, {"paste trailing space", paste("word ")},
		{"paste paragraphs", paste("one\n\ntwo\n\nthree")},
		{"cut selection", selectBack(4, ui.KeyX, ui.Cmd)}, {"delete selection", selectBack(5, ui.KeyBackspace, 0)},
		{"replace selection", selectBack(3, ui.KeyA, 0)},
	}
}

// caretInEmptyParagraph reports the one state in which the source rightly
// waits: the caret is in a paragraph that is still empty.
func caretInEmptyParagraph(doc *mdeditor.Document) bool {
	anchor, caret := doc.Selection()
	text := doc.Text()
	if anchor != caret || text.ParagraphCount() < 2 {
		return false
	}
	from, to := text.ParagraphRange(caret)
	return from == to
}

func captureLog(t *testing.T) *bytes.Buffer {
	var out bytes.Buffer
	log.SetOutput(&out)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &out
}

// The visual pane is edited with the source closed, which then shows what
// those edits made: the source is built from the rich text, or caught up with
// it, and reads back as the same document.
func TestRandomVisualEditsAreInTheSourceWhenItOpens(t *testing.T) {
	steps := visualSteps()
	for _, preset := range []mdeditor.Preset{mdeditor.Simple, mdeditor.Notion} {
		for seed := int64(0); seed < fuzzSeeds(); seed++ {
			t.Run(fmt.Sprintf("preset %d seed %d", preset, seed), func(t *testing.T) {
				logged := captureLog(t)
				r := rand.New(rand.NewSource(seed))
				a := newApp()
				a.preset = int(preset)
				doc, binding := a.docs[preset], a.bindings[preset]
				tt := ui.NewTester(a.view, 1000, 620)
				focus := func() {
					visual, _ := tt.Find("Markdown document")
					tt.ClickAt(visual.X+200, visual.Y+150)
				}
				focus()
				var done []string
				for i := 1; i <= 60; i++ {
					s := steps[r.Intn(len(steps))]
					s.run(tt)
					done = append(done, s.name)
					if i%10 != 0 {
						continue
					}
					a.split = true
					tt.Frame()
					tt.Frame()
					if logged.Len() > 0 {
						t.Fatalf("a synchronization failed after %v: %s", done, logged.String())
					}
					got, want := richtext.ParseMarkdownWith(binding.Buffer().String(), richtext.MarkdownOptions{Extensions: true, PreserveSoftBreaks: true}), doc.Text()
					if !caretInEmptyParagraph(doc) && (normalized(got.String()) != normalized(want.String()) || got.ParagraphCount() != want.ParagraphCount()) {
						t.Fatalf("the source that opened reads differently after %v\n%s", done, firstDifference(normalized(got.String()), normalized(want.String())))
					}
					a.split = false
					tt.Frame()
					focus()
				}
			})
		}
	}
}

func TestRandomSourceEditsKeepVisualInStep(t *testing.T) {
	steps := []step{
		{"1", func(tt *ui.Tester) { tt.TypeKey(0, ui.Key1, "1") }}, {"a", func(tt *ui.Tester) { tt.TypeKey(0, ui.KeyA, "a") }},
		{"space", func(tt *ui.Tester) { tt.TypeKey(0, ui.KeySpace, " ") }},
		{"enter", func(tt *ui.Tester) { tt.Key(0, ui.KeyEnter) }}, {"enter", func(tt *ui.Tester) { tt.Key(0, ui.KeyEnter) }},
		{"backspace", func(tt *ui.Tester) { tt.Key(0, ui.KeyBackspace) }}, {"delete", func(tt *ui.Tester) { tt.Key(0, ui.KeyDelete) }},
		{"up", func(tt *ui.Tester) { tt.Key(0, ui.KeyUp) }}, {"down", func(tt *ui.Tester) { tt.Key(0, ui.KeyDown) }},
		{"home", func(tt *ui.Tester) { tt.Key(0, ui.KeyHome) }}, {"end", func(tt *ui.Tester) { tt.Key(0, ui.KeyEnd) }},
		{"undo", func(tt *ui.Tester) { tt.Key(ui.Cmd, ui.KeyZ) }},
		{"paste", func(tt *ui.Tester) { tt.SetClipboard("## pasted\n\n- item **bold**"); tt.Key(ui.Cmd, ui.KeyV) }},
		{"hash", func(tt *ui.Tester) { tt.TypeKey(ui.Shift, ui.Key3, "#") }},
		{"star", func(tt *ui.Tester) { tt.TypeKey(ui.Shift, ui.Key8, "*") }},
	}
	for _, preset := range []mdeditor.Preset{mdeditor.Simple, mdeditor.Notion} {
		for seed := int64(0); seed < fuzzSeeds(); seed++ {
			t.Run(fmt.Sprintf("preset %d seed %d", preset, seed), func(t *testing.T) {
				logged := captureLog(t)
				r := rand.New(rand.NewSource(seed))
				a := newApp()
				a.preset, a.split = int(preset), true
				doc, binding := a.docs[preset], a.bindings[preset]
				tt := ui.NewTester(a.view, 1000, 620)
				raw, _ := tt.Find("Raw Markdown")
				tt.ClickAt(raw.X+60, raw.Y+200)
				var done []string
				for i := 0; i < 60; i++ {
					s := steps[r.Intn(len(steps))]
					s.run(tt)
					done = append(done, s.name)
					if logged.Len() > 0 {
						t.Fatalf("a synchronization failed after %v: %s", done, logged.String())
					}
					got, want := richtext.ParseMarkdownWith(binding.Buffer().String(), richtext.MarkdownOptions{Extensions: true, PreserveSoftBreaks: true}), doc.Text()
					if normalized(got.String()) != normalized(want.String()) {
						t.Fatalf("the visual pane reads differently after %v\nsource: %q\nvisual: %q", done, normalized(got.String()), normalized(want.String()))
					}
				}
			})
		}
	}
}

// Both panes edited in turn, at random places of the whole document: lists,
// tables, code blocks and quotes included, the pane scrolled first. A failing
// run is replayed with steps left out until none can be, so that the message
// names the shortest sequence that still fails.
func TestRandomEditsInBothPanesKeepEachOtherInStep(t *testing.T) {
	steps := visualSteps()
	for _, preset := range []mdeditor.Preset{mdeditor.Simple, mdeditor.Notion} {
		panes := paneRects(preset)
		for seed := int64(0); seed < fuzzSeeds(); seed++ {
			t.Run(fmt.Sprintf("preset %d seed %d", preset, seed), func(t *testing.T) {
				r := rand.New(rand.NewSource(seed))
				var plan []step
				for i := 0; i < 40; i++ {
					label := "Markdown document"
					if r.Intn(2) == 0 {
						label = "Raw Markdown"
					}
					pane := panes[label]
					scroll := float32(r.Intn(900) - 300)
					x, y := pane.X+20+r.Float32()*(pane.W-60), pane.Y+20+r.Float32()*(pane.H-60)
					plan = append(plan, step{fmt.Sprintf("click %s (%.0f,%.0f) after scrolling %.0f", label, x, y, scroll), func(tt *ui.Tester) {
						tt.Scroll(pane.X+80, pane.Y+100, 0, scroll)
						tt.ClickAt(x, y)
					}})
					for range 1 + r.Intn(4) {
						if s := steps[r.Intn(len(steps))]; label != "Raw Markdown" || !strings.HasPrefix(s.name, "paste") {
							plan = append(plan, s)
						}
					}
				}
				if failure := replay(t, preset, plan); failure != "" {
					for shrunk := true; shrunk; {
						shrunk = false
						for size := len(plan) / 2; size >= 1; size /= 2 {
							for from := 0; from+size <= len(plan); from += size {
								candidate := append(append([]step{}, plan[:from]...), plan[from+size:]...)
								if f := replay(t, preset, candidate); f != "" {
									plan, failure, shrunk = candidate, f, true
									from -= size
								}
							}
						}
					}
					t.Fatal(failure)
				}
			})
		}
	}
}

func paneRects(preset mdeditor.Preset) map[string]ui.Rect {
	a := newApp()
	a.preset, a.split = int(preset), true
	tt := ui.NewTester(a.view, 1000, 620)
	panes := map[string]ui.Rect{}
	for _, label := range []string{"Markdown document", "Raw Markdown"} {
		panes[label], _ = tt.Find(label)
	}
	return panes
}

// replay runs plan on a new app and returns a description of the first step
// after which the panes differ, or "".
func replay(t *testing.T, preset mdeditor.Preset, plan []step) (failure string) {
	var done []string
	defer func() {
		if p := recover(); p != nil {
			failure = fmt.Sprintf("panic after %q: %v\n%s", done, p, debug.Stack())
		}
	}()
	var out bytes.Buffer
	log.SetOutput(&out)
	defer log.SetOutput(os.Stderr)
	a := newApp()
	a.preset, a.split = int(preset), true
	doc, binding := a.docs[preset], a.bindings[preset]
	tt := ui.NewTester(a.view, 1000, 620)
	for _, s := range plan {
		s.run(tt)
		done = append(done, s.name)
		if out.Len() > 0 {
			return fmt.Sprintf("a synchronization failed after %q: %s", done, out.String())
		}
		// The source rightly waits while the caret is in a paragraph that is still
		// empty.
		if caretInEmptyParagraph(doc) {
			continue
		}
		got, want := richtext.ParseMarkdownWith(binding.Buffer().String(), richtext.MarkdownOptions{Extensions: true, PreserveSoftBreaks: true}), doc.Text()
		if normalized(got.String()) != normalized(want.String()) {
			return fmt.Sprintf("the panes differ after %q\n%s", done, firstDifference(normalized(got.String()), normalized(want.String())))
		}
	}
	return ""
}

// firstDifference shows where two texts first differ, with their paragraph
// counts left out: the text around that place in each.
func firstDifference(source, visual string) string {
	a, b := []rune(source), []rune(visual)
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	window := func(r []rune) string {
		from, to := max(0, i-80), min(len(r), i+80)
		return string(r[from:to])
	}
	return fmt.Sprintf("first difference at %d of %d and %d\nsource: ...%q\nvisual: ...%q", i, len(a), len(b), window(a), window(b))
}
